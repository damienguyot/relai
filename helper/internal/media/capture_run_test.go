package media

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"relai/helper/internal/protocol"
)

func TestStartPublishFallsBackFromDDAgrabToGdigrabAtStartup(t *testing.T) {
	exe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-chain-fallback")
	var logs syncLogBuffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	host := &testHost{publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
		return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
	}}
	m := New(Options{Logger: logger, NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, exe)
	m.StartPublish(PublishOptions{
		Source:     CaptureSource{Kind: "monitor", HMonitor: 4242, DXGIOutput: 0, DXGIOutputSet: true},
		VideoCodec: "vp8",
		FPS:        30,
	})
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		text := logs.String()
		return m.Snapshot().PublishActive && strings.Contains(text, "backend=ddagrab") &&
			strings.Contains(text, "backend=gdigrab") && !strings.Contains(text, "backend=gfxcapture") &&
			m.Snapshot().FramesOut > 0
	}, "chaine ddagrab -> gdigrab non parcourue")
	m.StopPublish()
}

func TestMonitorCaptureDoesNotSwitchAtRuntime(t *testing.T) {
	savedQuit := ffmpegQuitTimeout
	ffmpegQuitTimeout = 50 * time.Millisecond
	t.Cleanup(func() { ffmpegQuitTimeout = savedQuit })
	exe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-ddastall")
	var logs syncLogBuffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	host := &testHost{publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
		return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
	}}
	m := New(Options{Logger: logger, NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, exe)
	m.StartPublish(PublishOptions{
		Source:     CaptureSource{Kind: "monitor", HMonitor: 4242, DXGIOutput: 0, DXGIOutputSet: true},
		VideoCodec: "vp8",
		FPS:        30,
	})
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		return m.Snapshot().PublishActive && m.Snapshot().FramesOut >= 2
	}, "ddagrab simule n'a pas demarre")
	time.Sleep(150 * time.Millisecond)
	if got := m.Snapshot().FramesOut; got != 2 {
		t.Fatalf("trames apres blocage = %d, attendu 2 (bascule a chaud interdite)", got)
	}
	text := logs.String()
	if !strings.Contains(text, "backend=ddagrab") || strings.Contains(text, "backend=gdigrab") ||
		strings.Contains(text, "changement de backend") {
		t.Fatalf("bascule a chaud inattendue:\n%s", text)
	}
	m.StopPublish()
}

func TestStartPublishRestartStopsOldCaptureBeforeNew(t *testing.T) {
	exe := testHelperExe(t)
	eventFile := filepath.Join(t.TempDir(), "events.txt")
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-ordered-restart")
	t.Setenv("RELAI_TEST_EVENT_FILE", eventFile)
	var logs syncLogBuffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	host := &testHost{publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
		return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
	}}
	m := New(Options{Logger: logger, NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, exe)
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8", FPS: 30, Bitrate: 100})
	waitPublishLifecycle(t, 3*time.Second, func() bool { return m.Snapshot().PublishActive }, "publication non active")
	if err := m.UpdatePublish(PublishUpdate{Bitrate: 200}); err != nil {
		t.Fatalf("UpdatePublish: %v", err)
	}
	m.StopPublish()
	data, err := os.ReadFile(eventFile) //nolint:gosec // fichier d evenement temporaire du harnais de test
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	var got []string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		parts := strings.Fields(line)
		if len(parts) >= 2 {
			got = append(got, parts[0]+" "+parts[1])
		}
	}
	want := []string{"start 100", "stop 100", "start 200", "stop 200"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ordre des processus = %q, attendu %q\nlogs:\n%s", got, want, logs.String())
	}
	logText := logs.String()
	if !strings.Contains(logText, "msg=\"capture video arret\"") ||
		!strings.Contains(logText, "pid=") || !strings.Contains(logText, "duration_ms=") ||
		!strings.Contains(logText, "forced=false") {
		t.Fatalf("journal d'arret incomplet: %s", logText)
	}
}

func TestVideoEncoderStopGracefulUsesQuitCommand(t *testing.T) {
	ff := ffmpegForTest(t)
	plan := resolveEncoderPlan("vp8", false, ff)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	enc, err := startVideoEncodeBackendDebug(ctx, ff, plan, CaptureSource{Kind: "test"}, 800_000, 30, "360p", captureBackendGDIGrab, false)
	if err != nil {
		t.Fatalf("startVideoEncode: %v", err)
	}
	first := make(chan struct{}, 1)
	readDone := make(chan error, 1)
	go func() {
		n := 0
		readDone <- readVideoFrames(enc.stdout, "vp8", func([]byte) error {
			n++
			if n == 1 {
				select {
				case first <- struct{}{}:
				default:
				}
			}
			return nil
		})
	}()
	select {
	case <-first:
	case <-time.After(5 * time.Second):
		enc.stop()
		t.Fatal("aucune premiere trame")
	}
	res := enc.stopGraceful()
	if err := <-readDone; err != nil && !errors.Is(err, io.EOF) {
		t.Fatalf("lecture apres arret: %v", err)
	}
	if res.forced {
		t.Fatalf("arret force au lieu de q: %+v", res)
	}
	if res.duration <= 0 || res.duration > ffmpegQuitTimeout {
		t.Fatalf("duree d'arret = %s", res.duration)
	}
	if enc.pid() == 0 {
		t.Fatal("pid absent")
	}
}

func TestStopGracefulFallsBackToKillAfterTimeout(t *testing.T) {
	savedQuit := ffmpegQuitTimeout
	ffmpegQuitTimeout = 50 * time.Millisecond
	t.Cleanup(func() { ffmpegQuitTimeout = savedQuit })
	exe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-stall-fallback")
	cp, err := startChild(context.Background(), exe, []string{"gfxcapture=test"})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.Copy(io.Discard, cp.stdout) }()
	res := cp.stopGraceful()
	if !res.forced {
		t.Fatalf("arret non force apres timeout: %+v", res)
	}
	if res.duration < ffmpegQuitTimeout {
		t.Fatalf("arret trop rapide (%s) avant le timeout (%s)", res.duration, ffmpegQuitTimeout)
	}
}
