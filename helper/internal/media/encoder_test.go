package media

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/rtp/codecs"
)

func cleanupHardwareCaches(ffmpeg string) {
	hardwareCheckMu.Lock()
	for key := range hardwareCheckCache {
		if strings.HasPrefix(key, ffmpeg+"\x00") {
			delete(hardwareCheckCache, key)
		}
	}
	hardwareCheckMu.Unlock()
	hardwareSupportMu.Lock()
	delete(hardwareSupportCache, ffmpeg)
	hardwareSupportMu.Unlock()
}

func TestHardwareChecksSelectVerifiedEncoder(t *testing.T) {
	const key = "test://hardware-check-select"
	t.Cleanup(func() { cleanupHardwareCaches(key) })
	avail := map[string]bool{"h264_nvenc": true, "h264_qsv": true, "h264_amf": true, "vp9_qsv": true}
	var mu sync.Mutex
	var calls []string
	check := func(_, codec, encoder string) bool {
		mu.Lock()
		calls = append(calls, codec+":"+encoder)
		mu.Unlock()
		switch encoder {
		case "h264_qsv", "av1_nvenc":
			return true
		default:
			return false
		}
	}
	available := func(string) map[string]bool { return avail }

	plan := resolveEncoderPlanWithCheck("h264", true, key, available, check)
	if !plan.Hardware || plan.Encoder != "h264_qsv" {
		t.Fatalf("plan h264 = %+v, attendu h264_qsv materiel", plan)
	}
	if len(calls) != 2 || calls[0] != "h264:h264_nvenc" || calls[1] != "h264:h264_qsv" {
		t.Fatalf("sondes h264 = %v, attendu nvenc puis qsv", calls)
	}
	// Le resultat est en cache : aucun nouvel appel de sonde.
	if plan2 := resolveEncoderPlanWithCheck("h264", true, key, available, check); plan2 != plan || len(calls) != 2 {
		t.Fatalf("cache h264 inoperant: %+v calls=%v", plan2, calls)
	}

	// Tous les candidats echouent : repli logiciel.
	avail["av1_nvenc"] = true
	avail["av1_qsv"] = true
	fail := func(_, _, _ string) bool { return false }
	av1Soft := resolveEncoderPlanWithCheck("av1", true, key, available, fail)
	if av1Soft.Hardware || av1Soft.Encoder != "libaom-av1" {
		t.Fatalf("plan av1 sans materiel = %+v", av1Soft)
	}
	vp9Soft := resolveEncoderPlanWithCheck("vp9", true, key, available, fail)
	if vp9Soft.Hardware || vp9Soft.Encoder != "libvpx-vp9" {
		t.Fatalf("plan vp9 sans materiel = %+v", vp9Soft)
	}
	vp8 := resolveEncoderPlanWithCheck("vp8", true, key, available, fail)
	if vp8.Hardware || vp8.Encoder != "libvpx" {
		t.Fatalf("plan vp8 = %+v", vp8)
	}
	// Sans option materielle, le plan reste logiciel sans sonde.
	soft := resolveEncoderPlanWithCheck("h264", false, key, available, fail)
	if soft.Hardware || soft.Encoder != "libx264" {
		t.Fatalf("plan h264 logiciel = %+v", soft)
	}
}

func TestHardwareCheckCacheSingleFlight(t *testing.T) {
	const key = "test://hardware-check-singleflight"
	t.Cleanup(func() { cleanupHardwareCaches(key) })
	var calls atomic.Int32
	check := func(_, _, _ string) bool {
		calls.Add(1)
		time.Sleep(30 * time.Millisecond)
		return true
	}
	const callers = 8
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make(chan bool, callers)
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- checkHardwareEncoderCached(key, "h264", "h264_nvenc", check)
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	if got := calls.Load(); got != 1 {
		t.Fatalf("sondes executees = %d, attendu 1", got)
	}
	for ok := range results {
		if !ok {
			t.Fatal("resultat de sonde faux")
		}
	}
	if !checkHardwareEncoderCached(key, "h264", "h264_nvenc", check) || calls.Load() != 1 {
		t.Fatalf("cache non utilise: calls=%d", calls.Load())
	}
}

func TestHardwareSupportSnapshot(t *testing.T) {
	const key = "test://hardware-support-snapshot"
	t.Cleanup(func() { cleanupHardwareCaches(key) })
	if _, pending := HardwareCodecSnapshot(key); !pending {
		t.Fatal("snapshot inconnu devrait etre pending")
	}
	release := make(chan struct{})
	check := func(_, _, encoder string) bool {
		<-release
		return encoder == "h264_nvenc" || encoder == "av1_nvenc"
	}
	avail := map[string]bool{"h264_nvenc": true, "av1_nvenc": true, "vp9_qsv": true}
	startHardwareCodecCheckWith(key, func(string) map[string]bool { return avail }, check)
	support, pending := HardwareCodecSnapshot(key)
	if !pending {
		t.Fatalf("snapshot devrait etre pending: %v", support)
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for {
		support, pending = HardwareCodecSnapshot(key)
		if !pending {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("verification materielle non terminee")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if support["h264"] != "h264_nvenc" || support["av1"] != "av1_nvenc" || support["vp9"] != "" || support["vp8"] != "" {
		t.Fatalf("support = %v", support)
	}
	// Copie defensive : modifier le snapshot ne corrompt pas le cache.
	support["h264"] = "x"
	again, pending := HardwareCodecSnapshot(key)
	if pending || again["h264"] != "h264_nvenc" {
		t.Fatalf("cache altere: %v pending=%v", again, pending)
	}
}

func TestResolveEncoderPlanFallback(t *testing.T) {
	// Un chemin ffmpeg invalide ne fournit aucun encodeur materiel : repli logiciel.
	plan := resolveEncoderPlan("h264", true, "Z:\\absent\\ffmpeg.exe")
	if plan.Codec != "h264" || plan.Encoder != "libx264" || plan.Hardware {
		t.Fatalf("plan = %+v", plan)
	}
	if p := resolveEncoderPlan("inconnu", false, ""); p.Codec != "vp8" || p.Encoder != "libvpx" {
		t.Fatalf("codec inconnu = %+v", p)
	}
}

func TestAvailableEncodersSingleFlight(t *testing.T) {
	const key = "test://available-encoders-singleflight"
	t.Cleanup(func() {
		encoderProbeMu.Lock()
		delete(encoderProbe, key)
		encoderProbeMu.Unlock()
	})
	var calls atomic.Int32
	probe := func() ([]byte, error) {
		calls.Add(1)
		time.Sleep(30 * time.Millisecond)
		return []byte(" V..... h264_nvenc NVENC H.264\n V..... av1_nvenc NVENC AV1\n A..... aac AAC\n"), nil
	}
	const callers = 8
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make(chan map[string]bool, callers)
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- availableEncodersWithProbe(key, probe)
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	if got := calls.Load(); got != 1 {
		t.Fatalf("sondes executees = %d, attendu 1", got)
	}
	for res := range results {
		if !res["h264_nvenc"] || !res["av1_nvenc"] || res["aac"] {
			t.Fatalf("resultat sonde inattendu: %v", res)
		}
	}
	// Le cache sert les appels suivants sans nouvelle sonde.
	if got := availableEncodersWithProbe(key, probe); !got["h264_nvenc"] || calls.Load() != 1 {
		t.Fatalf("cache non utilise: calls=%d res=%v", calls.Load(), got)
	}
}

func TestHardwareEncodeSmoke(t *testing.T) {
	t.Parallel()
	ff := ffmpegForTest(t)
	// Sonde les encodeurs une seule fois avant les sous-tests paralleles.
	_ = availableEncoders(ff)
	for _, codec := range []string{"h264", "av1"} {
		t.Run(codec, func(t *testing.T) {
			t.Parallel()
			plan := resolveEncoderPlan(codec, true, ff)
			if !plan.Hardware {
				t.Skip("aucun encodeur materiel detecte")
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			enc, err := startVideoEncode(ctx, ff, plan, CaptureSource{Kind: "test"}, 800_000, "360p")
			if err != nil {
				t.Skipf("encodeur materiel inutilisable: %v", err)
			}
			defer enc.stop()
			stop := errors.New("stop")
			got := 0
			err = readVideoFrames(enc.stdout, codec, func(f []byte) error {
				if len(f) == 0 {
					return errors.New("trame vide")
				}
				got++
				if got >= 3 {
					return stop
				}
				return nil
			})
			if err != nil && !errors.Is(err, stop) {
				t.Skipf("encodeur materiel %s inutilisable: %v (stderr=%s)", plan.Encoder, err, enc.stderrString())
			}
			if got < 3 {
				t.Skipf("encodeur materiel %s: %d trames", plan.Encoder, got)
			}
		})
	}
}

func TestVideoEncodeArgsH264(t *testing.T) {
	sw := videoEncodeArgs(encoderPlan{Codec: "h264", Encoder: "libx264"}, CaptureSource{Kind: "test"}, 800_000, 30, "360p")
	if !containsSeq(sw, []string{"-c:v", "libx264"}) || !containsSeq(sw, []string{"-profile:v", "high"}) {
		t.Fatalf("args libx264 = %q", sw)
	}
	if !containsSeq(sw, []string{"-bsf:v", "h264_metadata=aud=insert,dump_extra=freq=keyframe"}) {
		t.Fatalf("args libx264 sans bsf AUD: %q", sw)
	}
	if !containsSeq(sw, []string{"-f", "h264", "pipe:1"}) {
		t.Fatalf("args libx264 sans sortie h264: %q", sw)
	}
	if containsSeq(sw, []string{"-r", "30"}) || !containsSeq(sw, []string{"-fps_mode", "passthrough"}) {
		t.Fatalf("sortie VFR attendue sans -r: %q", sw)
	}
	if containsSeq(sw, []string{"-nostdin"}) {
		t.Fatalf("nostdin empeche l'arret propre par q: %q", sw)
	}
	nv := videoEncodeArgs(encoderPlan{Codec: "h264", Encoder: "h264_nvenc", Hardware: true}, CaptureSource{Kind: "test"}, 800_000, 30, "360p")
	if !containsSeq(nv, []string{"-c:v", "h264_nvenc"}) || !containsSeq(nv, []string{"-preset", "p1"}) {
		t.Fatalf("args h264_nvenc = %q", nv)
	}
	av1 := videoEncodeArgs(encoderPlan{Codec: "av1", Encoder: "av1_nvenc", Hardware: true}, CaptureSource{Kind: "test"}, 800_000, 30, "360p")
	if !containsSeq(av1, []string{"-c:v", "av1_nvenc"}) || !containsSeq(av1, []string{"-f", "ivf", "pipe:1"}) ||
		!containsSeq(av1, []string{"-pix_fmt", "yuv420p"}) {
		t.Fatalf("args av1_nvenc = %q", av1)
	}
	vp9 := videoEncodeArgs(encoderPlan{Codec: "vp9", Encoder: "libvpx-vp9"}, CaptureSource{Kind: "monitor", HMonitor: 7, DXGIOutputSet: true}, 800_000, 30, "720p")
	if !containsSeq(vp9, []string{"-pix_fmt", "yuv420p"}) || !containsSeq(vp9, []string{"-fps_mode", "passthrough"}) {
		t.Fatalf("args vp9 = %q", vp9)
	}
	gfx := videoEncodeArgsFor(encoderPlan{Codec: "h264", Encoder: "libx264"},
		CaptureSource{Kind: "monitor", HMonitor: 65537}, 800_000, 30, "1080p", captureBackendGfxCapture)
	if !containsSeq(gfx, []string{"-f", "lavfi", "-i",
		"gfxcapture=hmonitor=65537:max_framerate=30:capture_cursor=1:display_border=0:width=1920:height=1080:resize_mode=scale,hwdownload,format=bgra"}) {
		t.Fatalf("args gfxcapture = %q", gfx)
	}
	if !containsSeq(gfx, []string{"-vf", "scale=1920:1080"}) {
		t.Fatalf("filtre scale gfxcapture = %q", gfx)
	}
	if containsSeq(gfx, []string{"-fps_mode", "passthrough"}) == false || containsSeq(gfx, []string{"-r", "30"}) {
		t.Fatalf("sortie VFR gfxcapture = %q", gfx)
	}
	dda := videoEncodeArgsFor(encoderPlan{Codec: "h264", Encoder: "libx264"},
		CaptureSource{Kind: "monitor", HMonitor: 65537, DXGIOutput: 1, DXGIOutputSet: true},
		800_000, 30, "1080p", captureBackendDDAGrab)
	if !containsSeq(dda, []string{"-f", "lavfi", "-i",
		"ddagrab=output_idx=1:framerate=30:draw_mouse=1:dup_frames=1:cpu_output=1"}) {
		t.Fatalf("args ddagrab = %q", dda)
	}
	if !containsSeq(dda, []string{"-vf", "scale=1920:1080"}) || !containsSeq(dda, []string{"-fps_mode", "passthrough"}) {
		t.Fatalf("filtre/vfr ddagrab = %q", dda)
	}
	fallback := videoEncodeArgsFor(encoderPlan{Codec: "h264", Encoder: "libx264"},
		CaptureSource{Kind: "monitor", HMonitor: 65537}, 800_000, 30, "1080p", captureBackendGDIGrab)
	if containsSeq(fallback, []string{"-f", "lavfi"}) || !containsSeq(fallback, []string{"-f", "gdigrab"}) {
		t.Fatalf("repli gdigrab = %q", fallback)
	}
	if got := videoEncodeArgs(encoderPlan{Codec: "vp8", Encoder: "inconnu"}, CaptureSource{Kind: "test"}, 1, 30, ""); got != nil {
		t.Fatalf("encodeur inconnu = %q", got)
	}
	for res, want := range map[string]string{
		"1440p": "scale=2560:1440",
		"2160p": "scale=3840:2160",
	} {
		args := videoEncodeArgs(encoderPlan{Codec: "vp9", Encoder: "libvpx-vp9"}, CaptureSource{Kind: "test"}, 800_000, 60, res)
		if !containsSeq(args, []string{"-vf", want}) {
			t.Fatalf("filtre scale %s = %q (attendu %q)", res, args, want)
		}
	}
	gfxUhd := videoEncodeArgsFor(encoderPlan{Codec: "h264", Encoder: "libx264"},
		CaptureSource{Kind: "monitor", HMonitor: 65537}, 800_000, 30, "2160p", captureBackendGfxCapture)
	if !containsSeq(gfxUhd, []string{"-vf", "scale=3840:2160"}) ||
		!containsSeq(gfxUhd, []string{"-f", "lavfi", "-i",
			"gfxcapture=hmonitor=65537:max_framerate=30:capture_cursor=1:display_border=0:width=3840:height=2160:resize_mode=scale,hwdownload,format=bgra"}) {
		t.Fatalf("args gfxcapture 2160p = %q", gfxUhd)
	}
}

func TestVideoEncodeArgsNVENCCPUStaging(t *testing.T) {
	av1 := encoderPlan{Codec: "av1", Encoder: "av1_nvenc", Hardware: true}
	src := CaptureSource{Kind: "monitor", HMonitor: 65537, DXGIOutput: 1, DXGIOutputSet: true}
	args := videoEncodeArgsWithOptions(av1, src, 3_000_000, 60, "1080p", captureBackendDDAGrab, false)
	if !containsSeq(args, []string{"-f", "lavfi", "-i",
		"ddagrab=output_idx=1:framerate=60:draw_mouse=1:dup_frames=1:cpu_output=1"}) {
		t.Fatalf("entree ddagrab CPU = %q", args)
	}
	if !containsSeq(args, []string{"-vf", "scale=1920:1080"}) {
		t.Fatalf("scale CPU absent = %q", args)
	}
	if !containsSeq(args, []string{"-pix_fmt", "yuv420p"}) {
		t.Fatalf("pix_fmt logiciel absent = %q", args)
	}
	if strings.Contains(strings.Join(args, " "), "scale_d3d11") {
		t.Fatalf("chemin D3D11 zero-copy encore utilise: %q", args)
	}
	if !containsSeq(args, []string{"-c:v", "av1_nvenc"}) || !containsSeq(args, []string{"-fps_mode", "passthrough"}) {
		t.Fatalf("encodeur/fps_mode absents = %q", args)
	}

	debug := videoEncodeArgsWithOptions(av1, src, 3_000_000, 60, "1080p", captureBackendDDAGrab, true)
	if !containsSeq(debug, []string{"-f", "lavfi", "-i",
		"ddagrab=output_idx=1:framerate=60:draw_mouse=1:dup_frames=1:cpu_output=1,showinfo"}) {
		t.Fatalf("showinfo doit rester en fin de chaine ddagrab: %q", debug)
	}

	h264 := encoderPlan{Codec: "h264", Encoder: "h264_nvenc", Hardware: true}
	win := CaptureSource{Kind: "window", HWND: 74565}
	gfx := videoEncodeArgsWithOptions(h264, win, 800_000, 60, "720p", captureBackendGfxCapture, false)
	if !containsSeq(gfx, []string{"-f", "lavfi", "-i",
		"gfxcapture=hwnd=74565:max_framerate=60:capture_cursor=1:display_border=0:width=1280:height=720:resize_mode=scale,hwdownload,format=bgra"}) {
		t.Fatalf("entree gfxcapture CPU = %q", gfx)
	}
	if !containsSeq(gfx, []string{"-vf", "scale=1280:720"}) || !containsSeq(gfx, []string{"-pix_fmt", "yuv420p"}) {
		t.Fatalf("traitement CPU gfxcapture = %q", gfx)
	}
}

func containsSeq(all, want []string) bool {
	for i := 0; i+len(want) <= len(all); i++ {
		if reflect.DeepEqual(all[i:i+len(want)], want) {
			return true
		}
	}
	return false
}

func TestH264EncodeAccessUnitsRoundTrip(t *testing.T) {
	t.Parallel()
	ff := ffmpegForTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	enc, err := startVideoEncode(ctx, ff, resolveEncoderPlan("h264", false, ff), CaptureSource{Kind: "test"}, 800_000, "360p")
	if err != nil {
		t.Fatal(err)
	}
	defer enc.stop()
	stop := errors.New("stop")
	var aus [][]byte
	err = readVideoFrames(enc.stdout, "h264", func(au []byte) error {
		aus = append(aus, append([]byte(nil), au...))
		if len(aus) >= 6 {
			return stop
		}
		return nil
	})
	if err != nil && !errors.Is(err, stop) {
		t.Fatalf("readVideoFrames: %v (stderr=%s)", err, enc.stderrString())
	}
	if len(aus) < 6 {
		t.Fatalf("access units = %d", len(aus))
	}
	hasType := func(au []byte, typ byte) bool {
		return bytes.Contains(au, []byte{0, 0, 0, 1, typ | 0x60}) || bytes.Contains(au, []byte{0, 0, 0, 1, typ}) || bytes.Contains(au, []byte{0, 0, 1, typ}) || bytes.Contains(au, []byte{0, 0, 1, typ | 0x60})
	}
	if !hasType(aus[0], 7) || !hasType(aus[0], 8) || !hasType(aus[0], 5) {
		t.Fatalf("premier access unit sans SPS/PPS/IDR: %x", aus[0][:min(40, len(aus[0]))])
	}
	var payloader codecs.H264Payloader
	payloads := payloader.Payload(1200, aus[0])
	if len(payloads) < 2 || !strings.HasPrefix(string(payloads[0][:min(1, len(payloads[0]))]), "\x78") {
		t.Fatalf("payloader H264 inattendu: %d paquets", len(payloads))
	}

	var annexb bytes.Buffer
	for _, au := range aus {
		annexb.Write(au)
	}
	dec, err := startH264Decode(context.Background(), ff)
	if err != nil {
		t.Fatal(err)
	}
	defer dec.stop()
	go func() {
		_, _ = dec.stdin.Write(annexb.Bytes())
		_ = dec.stdin.Close()
	}()
	f, err := newBMPReader(dec.stdout).next()
	if err != nil {
		t.Fatalf("decodage H264: %v (stderr=%s)", err, dec.stderrString())
	}
	if f.W != 640 || f.H != 360 {
		t.Fatalf("dimensions = %dx%d", f.W, f.H)
	}
}
