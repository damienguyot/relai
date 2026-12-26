package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"relai/helper/internal/streamspec"
)

// encoderPlan est le choix concret d'encodeur ffmpeg pour un codec RTP.
type encoderPlan struct {
	Codec    string
	Encoder  string
	Hardware bool
}

// hardwareEncoders liste les encodeurs materiels par codec, par ordre de
// preference. VP8 n'a pas d'encodeur materiel courant sous Windows.
var hardwareEncoders = map[string][]string{
	"h264": {"h264_nvenc", "h264_qsv", "h264_amf"},
	"av1":  {"av1_nvenc", "av1_qsv", "av1_amf"},
	"vp9":  {"vp9_qsv"},
}

var (
	encoderProbeMu sync.Mutex
	encoderProbe   = map[string]map[string]bool{}
)

func availableEncoders(ffmpeg string) map[string]bool {
	return availableEncodersWithProbe(ffmpeg, func() ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-encoders").Output()
	})
}

// availableEncodersWithProbe serialise la sonde ffmpeg -encoders sous le verrou
// du cache : plusieurs sessions qui demandent un partage materiel au demarrage
// ne lancent qu'un seul processus ffmpeg (spawn ~325 ms) au lieu d'un par
// appelant. Le resultat est immuable et indexe par chemin ffmpeg.
func availableEncodersWithProbe(ffmpeg string, probe func() ([]byte, error)) map[string]bool {
	encoderProbeMu.Lock()
	defer encoderProbeMu.Unlock()
	if cached, ok := encoderProbe[ffmpeg]; ok {
		return cached
	}
	seen := map[string]bool{}
	out, err := probe()
	if err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && strings.HasPrefix(fields[0], "V") {
				seen[fields[1]] = true
			}
		}
	}
	encoderProbe[ffmpeg] = seen
	return seen
}

// hardwareCodecOrder stabilise l'ordre des codecs exposes a l'UI.
var hardwareCodecOrder = []string{"h264", "av1", "vp9", "vp8"}

var (
	hardwareCheckMu    sync.Mutex
	hardwareCheckCache = map[string]*hardwareCheckEntry{}

	hardwareSupportMu    sync.Mutex
	hardwareSupportCache = map[string]*hardwareSupportEntry{}
)

type hardwareCheckEntry struct {
	done chan struct{}
	ok   bool
}

type hardwareSupportEntry struct {
	ready  bool
	result map[string]string
}

func hardwareCheckKey(ffmpeg, codec, encoder string) string {
	return ffmpeg + "\x00" + streamspec.NormalizeVideoCodec(codec) + "\x00" + encoder
}

func emptyHardwareSupport() map[string]string {
	out := make(map[string]string, len(hardwareCodecOrder))
	for _, codec := range hardwareCodecOrder {
		out[codec] = ""
	}
	return out
}

var errHardwareProbeDone = errors.New("sonde materielle terminee")

// checkHardwareEncoder verifie que l'encodeur materiel demarre reellement et
// produit des images sur une source de test (au-dela de sa simple presence
// dans `ffmpeg -encoders`, qui inclut des encodeurs sans GPU/driver).
func checkHardwareEncoder(ffmpeg, codec, encoder string) bool {
	codec = streamspec.NormalizeVideoCodec(codec)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	plan := encoderPlan{Codec: codec, Encoder: encoder, Hardware: true}
	enc, err := startVideoEncode(ctx, ffmpeg, plan, CaptureSource{Kind: "test"}, 800_000, "360p")
	if err != nil {
		return false
	}
	defer enc.stop()
	frames := 0
	err = readVideoFrames(enc.stdout, codec, func(frame []byte) error {
		if len(frame) == 0 {
			return errors.New("sonde materielle: trame vide")
		}
		frames++
		if frames >= 2 {
			return errHardwareProbeDone
		}
		return nil
	})
	return frames >= 2 && (err == nil || errors.Is(err, errHardwareProbeDone))
}

// checkHardwareEncoderCached execute la verification une seule fois par
// (ffmpeg, codec, encodeur) et partage le resultat entre appelants concurrents.
func checkHardwareEncoderCached(ffmpeg, codec, encoder string, check func(string, string, string) bool) bool {
	codec = streamspec.NormalizeVideoCodec(codec)
	key := hardwareCheckKey(ffmpeg, codec, encoder)
	hardwareCheckMu.Lock()
	if entry, ok := hardwareCheckCache[key]; ok {
		hardwareCheckMu.Unlock()
		<-entry.done
		return entry.ok
	}
	entry := &hardwareCheckEntry{done: make(chan struct{})}
	hardwareCheckCache[key] = entry
	hardwareCheckMu.Unlock()
	entry.ok = check(ffmpeg, codec, encoder)
	close(entry.done)
	return entry.ok
}

func verifiedHardwareEncoderWithCheck(ffmpeg, codec string, available map[string]bool, check func(string, string, string) bool) string {
	for _, enc := range hardwareEncoders[streamspec.NormalizeVideoCodec(codec)] {
		if !available[enc] {
			continue
		}
		if checkHardwareEncoderCached(ffmpeg, codec, enc, check) {
			return enc
		}
	}
	return ""
}

func resolveEncoderPlan(codec string, hardware bool, ffmpeg string) encoderPlan {
	return resolveEncoderPlanWithCheck(codec, hardware, ffmpeg, availableEncoders, checkHardwareEncoder)
}

func resolveEncoderPlanWithCheck(codec string, hardware bool, ffmpeg string, available func(string) map[string]bool, check func(string, string, string) bool) encoderPlan {
	info := videoCodecInfoFor(codec)
	plan := encoderPlan{Codec: info.Name, Encoder: info.SoftwareEncoder}
	if hardware && ffmpeg != "" {
		if enc := verifiedHardwareEncoderWithCheck(ffmpeg, info.Name, available(ffmpeg), check); enc != "" {
			plan.Encoder = enc
			plan.Hardware = true
		}
	}
	return plan
}

func buildHardwareSupport(ffmpeg string, available map[string]bool, check func(string, string, string) bool) map[string]string {
	results := make([]string, len(hardwareCodecOrder))
	var wg sync.WaitGroup
	for i, codec := range hardwareCodecOrder {
		if len(hardwareEncoders[codec]) == 0 {
			continue
		}
		wg.Add(1)
		go func(i int, codec string) {
			defer wg.Done()
			results[i] = verifiedHardwareEncoderWithCheck(ffmpeg, codec, available, check)
		}(i, codec)
	}
	wg.Wait()
	out := make(map[string]string, len(hardwareCodecOrder))
	for i, codec := range hardwareCodecOrder {
		out[codec] = results[i]
	}
	return out
}

func startHardwareCodecCheckWith(ffmpeg string, available func(string) map[string]bool, check func(string, string, string) bool) {
	hardwareSupportMu.Lock()
	if _, ok := hardwareSupportCache[ffmpeg]; ok {
		hardwareSupportMu.Unlock()
		return
	}
	entry := &hardwareSupportEntry{}
	hardwareSupportCache[ffmpeg] = entry
	hardwareSupportMu.Unlock()
	if ffmpeg == "" {
		hardwareSupportMu.Lock()
		entry.result = emptyHardwareSupport()
		entry.ready = true
		hardwareSupportMu.Unlock()
		return
	}
	go func() {
		avail := available(ffmpeg)
		res := buildHardwareSupport(ffmpeg, avail, check)
		hardwareSupportMu.Lock()
		entry.result = res
		entry.ready = true
		hardwareSupportMu.Unlock()
	}()
}

// StartHardwareCodecCheck lance en arriere-plan (une fois par chemin ffmpeg)
// la verification reelle des encodeurs materiels par codec.
func StartHardwareCodecCheck(ffmpeg string) {
	startHardwareCodecCheckWith(ffmpeg, availableEncoders, checkHardwareEncoder)
}

// HardwareCodecSnapshot retourne les encodeurs materiels verifies par codec
// ("" si aucun) et pending=true tant que la verification n'est pas terminee.
func HardwareCodecSnapshot(ffmpeg string) (map[string]string, bool) {
	hardwareSupportMu.Lock()
	defer hardwareSupportMu.Unlock()
	entry := hardwareSupportCache[ffmpeg]
	if entry == nil || !entry.ready {
		return emptyHardwareSupport(), true
	}
	out := make(map[string]string, len(entry.result))
	for k, v := range entry.result {
		out[k] = v
	}
	return out, false
}

// videoEncodeArgs construit la ligne ffmpeg complete en capture gdigrab
// (compatibilite et tests historiques).
func videoEncodeArgs(plan encoderPlan, src CaptureSource, bitrate, fps int, resolution string) []string {
	return videoEncodeArgsFor(plan, src, bitrate, fps, resolution, captureBackendGDIGrab)
}

// videoEncodeArgsFor construit la ligne ffmpeg complete (capture -> encodeur ->
// sortie IVF ou H264 Annex-B sur stdout) pour le backend de capture choisi.
func videoEncodeArgsFor(plan encoderPlan, src CaptureSource, bitrate, fps int, resolution string, backend captureBackend) []string {
	return videoEncodeArgsWithDebug(plan, src, bitrate, fps, resolution, backend, false)
}

func videoEncodeArgsWithDebug(plan encoderPlan, src CaptureSource, bitrate, fps int, resolution string, backend captureBackend, debug bool) []string {
	return videoEncodeArgsWithOptions(plan, src, bitrate, fps, resolution, backend, debug)
}

func videoEncodeArgsWithOptions(plan encoderPlan, src CaptureSource, bitrate, fps int, resolution string, backend captureBackend, debug bool) []string {
	info, ok := videoCodecs[plan.Codec]
	if !ok {
		return nil
	}
	bitrate = streamspec.NormalizeBitrate(bitrate)
	fps = streamspec.NormalizeFPSForCodec(fps, plan.Codec)
	targetW, targetH, hasTarget := streamspec.ResolutionDimensions(resolution)
	loglevel := "error"
	if debug {
		loglevel = "info"
	}
	args := []string{"-hide_banner", "-loglevel", loglevel}
	input := []string(nil)
	lavfiCapture := false
	switch backend {
	case captureBackendGfxCapture:
		input = gfxCaptureInputArgsDebug(src, fps, targetW, targetH, debug)
	case captureBackendDDAGrab:
		input = ddagrabInputArgsDebug(src, fps, debug)
	}
	if input != nil {
		lavfiCapture = true
	} else {
		input = videoInputArgs(src, fps)
	}
	args = append(args, input...)
	br := strconv.Itoa(bitrate)
	fpsStr := strconv.Itoa(fps)
	vf := make([]string, 0, 3)
	if debug && !lavfiCapture {
		vf = append(vf, "showinfo")
	}
	if src.Kind == "camera" {
		// La camera expose sa propre cadence (souvent 30 fps ou VFR) : le
		// filtre fps normalise la sortie sur la cadence declaree dans le SDP.
		vf = append(vf, "fps="+fpsStr)
	}
	if hasTarget {
		vf = append(vf, "scale="+strconv.Itoa(targetW)+":"+strconv.Itoa(targetH))
	}
	if len(vf) > 0 {
		args = append(args, "-vf", strings.Join(vf, ","))
	}
	// Sortie sans filtre fps ni -r : les trames sont cadencees par la source
	// (ddagrab/gfxcapture/gdigrab). La duree RTP reste fixe cote envoi WebRTC.
	args = append(args, "-an", "-fps_mode", "passthrough")
	switch plan.Encoder {
	case "libvpx":
		args = append(args,
			"-c:v", "libvpx",
			"-b:v", br, "-minrate", br, "-maxrate", br,
			"-deadline", "realtime",
			"-cpu-used", "8",
			"-lag-in-frames", "0",
			"-auto-alt-ref", "0",
			"-error-resilient", "1",
			"-g", fpsStr, "-keyint_min", fpsStr,
			"-pix_fmt", "yuv420p",
		)
	case "libvpx-vp9":
		args = append(args,
			"-c:v", "libvpx-vp9",
			"-b:v", br, "-minrate", br, "-maxrate", br,
			"-deadline", "realtime",
			"-cpu-used", "8",
			"-lag-in-frames", "0",
			"-auto-alt-ref", "0",
			"-error-resilient", "1",
			"-row-mt", "1",
			"-g", fpsStr, "-keyint_min", fpsStr,
			"-pix_fmt", "yuv420p",
		)
	case "libaom-av1":
		args = append(args,
			"-c:v", "libaom-av1",
			"-b:v", br, "-minrate", br, "-maxrate", br,
			"-cpu-used", "8",
			"-usage", "realtime",
			"-row-mt", "1",
			"-lag-in-frames", "0",
			"-error-resilient", "1",
			"-g", fpsStr, "-keyint_min", fpsStr,
			"-pix_fmt", "yuv420p",
		)
	case "libx264":
		args = append(args,
			"-c:v", "libx264",
			"-preset", "veryfast", "-tune", "zerolatency",
			"-profile:v", "high", "-level", "3.1",
			"-pix_fmt", "yuv420p",
			"-b:v", br, "-minrate", br, "-maxrate", br,
			"-g", fpsStr, "-keyint_min", fpsStr,
			"-x264-params", "repeat-headers=1",
		)
	case "h264_nvenc":
		args = append(args,
			"-c:v", "h264_nvenc",
			"-preset", "p1", "-tune", "ll", "-zerolatency", "1",
			"-rc", "cbr", "-b:v", br, "-minrate", br, "-maxrate", br,
			"-profile:v", "high",
			"-g", fpsStr, "-keyint_min", fpsStr,
			"-forced-idr", "1", "-bf", "0", "-delay", "0",
			"-pix_fmt", "yuv420p",
		)
	case "h264_qsv":
		args = append(args,
			"-c:v", "h264_qsv",
			"-preset", "veryfast", "-low_power", "1",
			"-b:v", br, "-maxrate", br,
			"-g", fpsStr, "-bf", "0",
			"-pix_fmt", "nv12",
		)
	case "h264_amf":
		args = append(args,
			"-c:v", "h264_amf",
			"-usage", "lowlatency", "-quality", "speed",
			"-rc", "cbr", "-b:v", br, "-maxrate", br,
			"-g", fpsStr, "-bf", "0",
			"-pix_fmt", "yuv420p",
		)
	case "av1_nvenc":
		args = append(args,
			"-c:v", "av1_nvenc",
			"-preset", "p1", "-tune", "ll", "-zerolatency", "1",
			"-rc", "cbr", "-b:v", br, "-minrate", br, "-maxrate", br,
			"-g", fpsStr, "-keyint_min", fpsStr,
			"-forced-idr", "1", "-bf", "0", "-delay", "0",
			"-pix_fmt", "yuv420p",
		)
	case "av1_qsv":
		args = append(args,
			"-c:v", "av1_qsv",
			"-preset", "veryfast", "-low_power", "1",
			"-b:v", br, "-maxrate", br,
			"-g", fpsStr, "-bf", "0",
			"-pix_fmt", "nv12",
		)
	case "av1_amf":
		args = append(args,
			"-c:v", "av1_amf",
			"-usage", "lowlatency", "-quality", "speed",
			"-rc", "cbr", "-b:v", br, "-maxrate", br,
			"-g", fpsStr, "-bf", "0",
			"-pix_fmt", "yuv420p",
		)
	case "vp9_qsv":
		args = append(args,
			"-c:v", "vp9_qsv",
			"-preset", "veryfast", "-low_power", "1",
			"-b:v", br, "-maxrate", br,
			"-g", fpsStr,
			"-pix_fmt", "nv12",
		)
	default:
		return nil
	}
	if info.AnnexB {
		args = append(args, "-bsf:v", "h264_metadata=aud=insert,dump_extra=freq=keyframe", "-f", "h264", "pipe:1")
	} else {
		args = append(args, "-flush_packets", "1", "-f", "ivf", "pipe:1")
	}
	return args
}

func startVideoEncode(ctx context.Context, ffmpeg string, plan encoderPlan, src CaptureSource, bitrate int, resolution string) (*childProc, error) {
	backend := captureBackendFor(ffmpeg, src)
	return startVideoEncodeWithBackend(ctx, ffmpeg, plan, src, bitrate, 30, resolution, backend)
}

func startVideoEncodeWithBackend(ctx context.Context, ffmpeg string, plan encoderPlan, src CaptureSource, bitrate, fps int, resolution string, backend captureBackend) (*childProc, error) {
	return startVideoEncodeBackendDebug(ctx, ffmpeg, plan, src, bitrate, fps, resolution, backend, false)
}

func startVideoEncodeBackendDebug(ctx context.Context, ffmpeg string, plan encoderPlan, src CaptureSource, bitrate, fps int, resolution string, backend captureBackend, debug bool) (*childProc, error) {
	args := videoEncodeArgsWithOptions(plan, src, bitrate, fps, resolution, backend, debug)
	if len(args) == 0 {
		return nil, fmt.Errorf("encodeur video inconnu: %s", plan.Encoder)
	}
	return startChild(ctx, ffmpeg, args, true)
}

// readVideoFrames lit les trames produites par ffmpeg pour le codec choisi.
func readVideoFrames(r io.Reader, codec string, emit func([]byte) error) error {
	if videoCodecs[streamspec.NormalizeVideoCodec(codec)].AnnexB {
		return readH264AccessUnits(r, emit)
	}
	return readIVFFrames(r, emit)
}
