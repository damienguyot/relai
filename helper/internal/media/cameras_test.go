package media

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"

	"relai/helper/internal/protocol"
)

func TestCameraInputArgs(t *testing.T) {
	got := videoInputArgs(CaptureSource{Kind: "camera", Name: "Logitech HD Webcam"}, 30)
	want := []string{"-f", "dshow", "-i", `video="Logitech HD Webcam"`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args camera = %q, attendu %q", got, want)
	}
	fallback := videoInputArgs(CaptureSource{Kind: "camera", Title: "Camera USB"}, 30)
	if !reflect.DeepEqual(fallback, []string{"-f", "dshow", "-i", `video="Camera USB"`}) {
		t.Fatalf("args camera via Title = %q", fallback)
	}
	if videoInputArgs(CaptureSource{Kind: "camera"}, 30) != nil {
		t.Fatal("camera sans nom doit etre refusee")
	}
	plan := encoderPlan{Codec: "vp8", Encoder: "libvpx"}
	args := videoEncodeArgs(plan, CaptureSource{Kind: "camera", Name: "Cam"}, 1_000_000, 30, "720p")
	joined := strings.Join(args, " ")
	for _, wantPart := range []string{`-f dshow -i video="Cam"`, "-vf fps=30,scale=1280:720", "-fps_mode passthrough"} {
		if !strings.Contains(joined, wantPart) {
			t.Fatalf("args encode camera sans %q: %s", wantPart, joined)
		}
	}
	debugArgs := videoEncodeArgsWithDebug(plan, CaptureSource{Kind: "camera", Name: "Cam"}, 1_000_000, 30, "",
		captureBackendDShow, true)
	if !strings.Contains(strings.Join(debugArgs, " "), "-vf showinfo,fps=30") {
		t.Fatalf("args debug camera = %q", debugArgs)
	}
	h264 := videoEncodeArgs(encoderPlan{Codec: "h264", Encoder: "libx264"}, CaptureSource{Kind: "camera", Name: "Cam"},
		1_000_000, 30, "")
	if !strings.Contains(strings.Join(h264, " "), "-vf fps=30") {
		t.Fatalf("args h264 camera = %q", h264)
	}
}

func TestCameraBackendChain(t *testing.T) {
	got := captureBackendChainFor(func(string, string) bool { return true }, "ffmpeg",
		CaptureSource{Kind: "camera", Name: "Cam"})
	want := []captureBackend{captureBackendDShow}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("chaine camera = %v, attendu %v", got, want)
	}
	if captureBackendDShow.String() != "dshow" {
		t.Fatalf("nom backend dshow = %q", captureBackendDShow.String())
	}
}

func TestParseDShowDevices(t *testing.T) {
	newFormat := `[dshow @ 000001] DirectShow video devices (some may be both video and audio devices)
[dshow @ 000001]  "Logitech HD Webcam" (video)
[dshow @ 000001]     Alternative name "@device_pnp_\\?\usb#vid_046d"
[dshow @ 000001]  "OBS Virtual Camera" (video)
[dshow @ 000001] DirectShow audio devices
[dshow @ 000001]  "Microphone USB" (audio)
[dshow @ 000001]     Alternative name "@device_cm_\\?\usb#vid_1234"
`
	got := parseDShowDevices(newFormat)
	want := []string{"Logitech HD Webcam", "OBS Virtual Camera"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parse nouveau format = %q, attendu %q", got, want)
	}
	oldFormat := `[dshow @ 123] DirectShow video devices (some may be both video and audio devices)
[dshow @ 123]  "Integrated Camera"
[dshow @ 123]     Alternative name "@device_pnp_\\?\usb#vid_04f2"
[dshow @ 123]  "Integrated Camera"
[dshow @ 123] DirectShow audio devices
[dshow @ 123]  "Microphone Array"
[dshow @ 123]     Alternative name "@device_cm_\\?\usb#vid_04f2"
`
	got = parseDShowDevices(oldFormat)
	if !reflect.DeepEqual(got, []string{"Integrated Camera"}) {
		t.Fatalf("parse ancien format = %q", got)
	}
	if got := parseDShowDevices("[dshow @ 1] Could not enumerate video devices (or none found)."); len(got) != 0 {
		t.Fatalf("aucune camera attendue: %q", got)
	}
	if got := parseDShowDevices(""); len(got) != 0 {
		t.Fatalf("sortie vide attendue vide: %q", got)
	}
	combined := `[in#0 @ 1] "Camera Mixte" (video, audio)
[in#0 @ 1]   Alternative name "@device_sw_foo"
[in#0 @ 1] "OBS Virtual Camera" (none)
[in#0 @ 1] "Micro" (audio)
`
	if got := parseDShowDevices(combined); !reflect.DeepEqual(got, []string{"Camera Mixte"}) {
		t.Fatalf("parse types combines = %q", got)
	}
	var many strings.Builder
	for i := range 40 {
		many.WriteString("[dshow @ 1] DirectShow video devices\n")
		name := "Cam" + string(rune('A'+i%26)) + string(rune('0'+i/10))
		many.WriteString("[dshow @ 1] \"" + name + "\" (video)\n")
	}
	if got := parseDShowDevices(many.String()); len(got) != maxCameraDevices {
		t.Fatalf("nombre de cameras = %d, attendu %d", len(got), maxCameraDevices)
	}
}

func TestListCamerasWithoutFFmpeg(t *testing.T) {
	if got := ListCameras(""); len(got) != 0 {
		t.Fatalf("ListCameras sans ffmpeg = %q", got)
	}
	if got := ListCameras("ffmpeg-inexistant-relai"); len(got) != 0 {
		t.Fatalf("ListCameras ffmpeg absent = %q", got)
	}
}

func TestCameraCaptureEOFStopsPublishAndClosesPeers(t *testing.T) {
	exe := testHelperExe(t)
	readyFile := filepath.Join(t.TempDir(), "ready")
	exitSignal := filepath.Join(t.TempDir(), "exit")
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-ivf-wait-exit")
	t.Setenv("RELAI_TEST_READY_FILE", readyFile)
	t.Setenv("RELAI_TEST_EXIT_SIGNAL", exitSignal)
	var stopCalls atomic.Int32
	host := &testHost{
		publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
			return protocol.PublishData{Stream: protocol.Stream{ID: "st-cam", Name: "Camera"}}, nil
		},
		publishStopFn: func() error {
			stopCalls.Add(1)
			return nil
		},
	}
	m := New(Options{Logger: discardLogger(), NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, exe)
	m.StartPublish(PublishOptions{
		Source:     CaptureSource{Kind: "camera", Name: "Logitech HD Webcam"},
		VideoCodec: "vp8", FPS: 30, Bitrate: 100,
	})
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		s := m.Snapshot()
		return s.PublishActive && s.FramesOut > 0
	}, "publication camera non active")
	if _, err := os.Stat(readyFile); err != nil {
		t.Fatalf("helper camera non pret: %v", err)
	}
	m.mu.Lock()
	p := m.pub
	m.mu.Unlock()
	pc := attachTestPublishPeer(t, m, p, "c7")
	if err := os.WriteFile(exitSignal, []byte("exit"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		return !m.Snapshot().PublishActive && stopCalls.Load() == 1
	}, "arret du partage apres fin camera absent")
	p.mu.Lock()
	peers := len(p.peers) + len(p.pending)
	p.mu.Unlock()
	if peers != 0 {
		t.Fatalf("pairs restants apres camera debranchee: %d", peers)
	}
	if st := pc.ConnectionState(); st != webrtc.PeerConnectionStateClosed {
		t.Fatalf("PeerConnection non fermee apres camera: %s", st)
	}
	if s := m.Snapshot(); s.PublishStatus != "" {
		t.Fatalf("statut residuel apres camera: %q", s.PublishStatus)
	}
}

func TestCameraPublishRequiresDeviceName(t *testing.T) {
	exe := testHelperExe(t)
	var startCalls atomic.Int32
	host := &testHost{publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
		startCalls.Add(1)
		return protocol.PublishData{Stream: protocol.Stream{ID: "st-cam"}}, nil
	}}
	m := New(Options{Logger: discardLogger(), NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, exe)
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "camera"}, VideoCodec: "vp8"})
	waitPublishLifecycle(t, 2*time.Second, func() bool {
		return !publishStarting(m) && m.Snapshot().PublishStatus != ""
	}, "echec camera sans nom non expose")
	if got := m.Snapshot().PublishStatus; got != "Echec : camera requise" {
		t.Fatalf("statut camera sans nom = %q", got)
	}
	if startCalls.Load() != 0 {
		t.Fatalf("PublishStart appele sans nom de camera: %d", startCalls.Load())
	}
}
