package media

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNativeVideoHelpersEdges(t *testing.T) {
	if boolToInt(true) != 1 || boolToInt(false) != 0 {
		t.Fatal("boolToInt incorrect")
	}
	var nilVideo *nativeVideo
	if nilVideo.lastError() != "" {
		t.Fatal("lastError sur nil doit etre vide")
	}
	if (&nativeVideo{}).lastError() != "" {
		t.Fatal("lastError sans handle doit etre vide")
	}

	if nativeVideoEligible(nil, PublishOptions{}) {
		t.Fatal("session nil ne doit pas etre eligible")
	}
	good := &pubSession{codec: "av1", encoder: encoderPlan{Encoder: "av1_nvenc"}}
	for name, opts := range map[string]PublishOptions{
		"codec":      {},
		"kind":       {Source: CaptureSource{Kind: "window"}},
		"outputSet":  {Source: CaptureSource{Kind: "monitor", DXGIOutputSet: false}},
		"outputNeg":  {Source: CaptureSource{Kind: "monitor", DXGIOutputSet: true, DXGIOutput: -1}},
		"outputZero": {Source: CaptureSource{Kind: "monitor", DXGIOutputSet: true, DXGIOutput: 0}},
	} {
		codec := good
		if name == "codec" {
			codec = &pubSession{codec: "vp8", encoder: encoderPlan{Encoder: "av1_nvenc"}}
		}
		if name == "encoder" {
			codec = &pubSession{codec: "av1", encoder: encoderPlan{Encoder: "libaom-av1"}}
		}
		if name == "outputZero" {
			continue
		}
		if nativeVideoEligible(codec, opts) {
			t.Fatalf("cas %s ne doit pas etre eligible", name)
		}
	}
	if nativeVideoEligible(&pubSession{codec: "av1", encoder: encoderPlan{Encoder: "libaom-av1"}},
		PublishOptions{Source: CaptureSource{Kind: "monitor", DXGIOutputSet: true, DXGIOutput: 0}}) {
		t.Fatal("encodeur non nvenc ne doit pas etre eligible")
	}

	dll := filepath.Join(t.TempDir(), "relai-video.dll")
	if err := os.WriteFile(dll, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RELAI_TOOL_RELAI-VIDEO.DLL", dll)
	for _, kind := range []string{"monitor", "screen"} {
		if !nativeVideoEligible(good, PublishOptions{Source: CaptureSource{Kind: kind, DXGIOutputSet: true, DXGIOutput: 0}}) {
			t.Fatalf("source %s doit etre eligible avec DLL", kind)
		}
	}
}

func TestWindowAliveHelpers(t *testing.T) {
	if !isWindowAlive(0) {
		t.Fatal("hwnd 0 doit rester vivant")
	}
	if isWindowAlive(0x7FFF0000) {
		t.Fatal("handle factice doit etre mort")
	}
	saved := windowWatchInterval.Swap(int64(3 * time.Second))
	defer windowWatchInterval.Store(saved)
	if windowWatchPeriod() != 3*time.Second {
		t.Fatalf("periode = %v", windowWatchPeriod())
	}
	windowWatchInterval.Store(0)
	if windowWatchPeriod() != 250*time.Millisecond {
		t.Fatalf("periode par defaut = %v", windowWatchPeriod())
	}
	hook := func(hwnd uint64) bool { return hwnd == 42 }
	windowAliveHook.Store(&hook)
	defer windowAliveHook.Store(nil)
	if !windowAliveCheck(42) || windowAliveCheck(0) {
		t.Fatal("hook windowAlive non respecte")
	}
}
