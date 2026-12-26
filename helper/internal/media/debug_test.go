package media

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"relai/helper/internal/protocol"
)

type syncLogBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestVideoEncodeArgsDebugShowinfo(t *testing.T) {
	gfx := videoEncodeArgsWithDebug(encoderPlan{Codec: "h264", Encoder: "libx264"},
		CaptureSource{Kind: "monitor", HMonitor: 65537}, 800_000, 30, "1080p", captureBackendGfxCapture, true)
	if !containsSeq(gfx, []string{"-loglevel", "info"}) {
		t.Fatalf("debug doit passer loglevel info: %q", gfx)
	}
	if !containsSeq(gfx, []string{"-f", "lavfi", "-i",
		"gfxcapture=hmonitor=65537:max_framerate=30:capture_cursor=1:display_border=0:width=1920:height=1080:resize_mode=scale,hwdownload,format=bgra,showinfo"}) {
		t.Fatalf("showinfo doit etre dans la chaine gfxcapture: %q", gfx)
	}
	dda := videoEncodeArgsWithDebug(encoderPlan{Codec: "h264", Encoder: "libx264"},
		CaptureSource{Kind: "monitor", HMonitor: 65537, DXGIOutput: 0, DXGIOutputSet: true}, 800_000, 30, "1080p", captureBackendDDAGrab, true)
	if !containsSeq(dda, []string{"-f", "lavfi", "-i",
		"ddagrab=output_idx=0:framerate=30:draw_mouse=1:dup_frames=1:cpu_output=1,showinfo"}) {
		t.Fatalf("showinfo doit etre dans la chaine ddagrab: %q", dda)
	}
	if containsSeq(dda, []string{"-vf", "showinfo,scale=1920:1080"}) {
		t.Fatalf("showinfo en double pour ddagrab: %q", dda)
	}
	gdig := videoEncodeArgsWithDebug(encoderPlan{Codec: "h264", Encoder: "libx264"},
		CaptureSource{Kind: "monitor", HMonitor: 65537}, 800_000, 30, "1080p", captureBackendGDIGrab, true)
	if !containsSeq(gdig, []string{"-vf", "showinfo,scale=1920:1080"}) {
		t.Fatalf("showinfo gdigrab = %q", gdig)
	}
	if !containsSeq(gdig, []string{"-loglevel", "info"}) {
		t.Fatalf("loglevel debug gdigrab = %q", gdig)
	}
}

func TestDebugPublishLogsCountersAndToggles(t *testing.T) {
	savedInterval := publishDebugInterval
	if savedInterval != time.Second {
		t.Fatalf("intervalle stream debug = %v, attendu 1s", savedInterval)
	}
	publishDebugInterval = 20 * time.Millisecond
	t.Cleanup(func() { publishDebugInterval = savedInterval })
	exe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-ivf")
	var logs syncLogBuffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	host := &testHost{publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
		return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
	}}
	m := New(Options{Logger: logger, NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, exe)
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8", FPS: 30})
	waitPublishLifecycle(t, 2*time.Second, func() bool { return m.Snapshot().PublishActive }, "publication non active")
	debugOn := true
	if err := m.UpdatePublish(PublishUpdate{Debug: &debugOn}); err != nil {
		t.Fatalf("UpdatePublish debug: %v", err)
	}
	if !m.Snapshot().PublishDebug {
		t.Fatal("snapshot publishDebug doit etre vrai")
	}
	waitPublishLifecycle(t, 2*time.Second, func() bool {
		return strings.Contains(logs.String(), "msg=\"stream debug\"") &&
			strings.Contains(logs.String(), "encoded_1s=") &&
			strings.Contains(logs.String(), "sent_1s=")
	}, "journal stream debug absent")
	m.StopPublish()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if !m.Snapshot().PublishActive {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	debugOff := false
	m2 := New(Options{Logger: logger, NoNetwork: true, Host: host})
	t.Cleanup(m2.Close)
	setManagerFFmpeg(m2, exe)
	m2.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8", FPS: 30, Debug: true})
	waitPublishLifecycle(t, 2*time.Second, func() bool { return m2.Snapshot().PublishActive }, "publication debug non active")
	if err := m2.UpdatePublish(PublishUpdate{Debug: &debugOff}); err != nil {
		t.Fatalf("UpdatePublish debug off: %v", err)
	}
	if m2.Snapshot().PublishDebug {
		t.Fatal("snapshot publishDebug doit etre faux")
	}
	m2.StopPublish()
}

func TestDebugShowinfoCountsCapturedFrames(t *testing.T) {
	ff := ffmpegForTest(t)
	plan := resolveEncoderPlan("vp8", false, ff)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cp, err := startVideoEncodeBackendDebug(ctx, ff, plan, CaptureSource{Kind: "test"}, 800_000, 30, "360p", captureBackendGDIGrab, true)
	if err != nil {
		t.Fatalf("start debug: %v", err)
	}
	defer cp.stop()
	stop := errors.New("stop")
	got := 0
	if err := readVideoFrames(cp.stdout, "vp8", func([]byte) error {
		got++
		if got >= 3 {
			return stop
		}
		return nil
	}); err != nil && !errors.Is(err, stop) {
		t.Fatalf("lecture debug: %v (stderr=%s)", err, cp.stderrString())
	}
	deadline := time.Now().Add(time.Second)
	for cp.capturedFrames.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if cp.capturedFrames.Load() == 0 {
		t.Fatalf("showinfo n'a pas ete compte (stderr=%s)", cp.stderrString())
	}
}
