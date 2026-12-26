package media

import (
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"
)

func TestNativeVideoStructLayout(t *testing.T) {
	if got := unsafe.Sizeof(nativeVideoConfig{}); got != 28 {
		t.Fatalf("sizeof nativeVideoConfig = %d, attendu 28", got)
	}
	if got := unsafe.Sizeof(nativeVideoStats{}); got != 56 {
		t.Fatalf("sizeof nativeVideoStats = %d, attendu 56", got)
	}
}

func TestNativeVideoEligibleRequiresDLL(t *testing.T) {
	t.Setenv("RELAI_TOOL_RELAI-VIDEO.DLL", "")
	t.Setenv("TS3_SCREENSHARE_TOOL_RELAI-VIDEO.DLL", "")
	t.Setenv("TS6SHARE_TOOL_RELAI-VIDEO.DLL", "")
	t.Setenv("RELAI_TOOL_DIR", "")
	t.Setenv("TS3_SCREENSHARE_TOOL_DIR", "")
	t.Setenv("TS6SHARE_TOOL_DIR", "")
	if nativeVideoEligible(&pubSession{codec: "vp8", encoder: encoderPlan{Encoder: "libvpx"}}, PublishOptions{
		Source: CaptureSource{Kind: "monitor", DXGIOutput: 0, DXGIOutputSet: true},
	}) {
		t.Fatal("vp8 ne doit pas utiliser le pipeline natif")
	}
}

func TestNativeVideoEncodeSmoke(t *testing.T) {
	if findTool("relai-video.dll") == "" {
		candidate := filepath.Join("..", "..", "bin", "relai-video.dll")
		if _, err := os.Stat(candidate); err != nil {
			t.Skip("relai-video.dll absent")
		}
		abs, err := filepath.Abs(candidate)
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("RELAI_TOOL_RELAI-VIDEO.DLL", abs)
	}
	nv, err := newNativeVideo(nativeVideoConfig{
		OutputIdx:    0,
		FPS:          60,
		Bitrate:      3000000,
		TargetWidth:  1280,
		TargetHeight: 720,
		DrawMouse:    1,
	})
	if err != nil {
		t.Skipf("relai-video indisponible: %v", err)
	}
	defer nv.destroy()
	if err := nv.start(); err != nil {
		t.Skipf("capture native indisponible: %v", err)
	}
	defer nv.stop()
	deadline := time.Now().Add(2 * time.Second)
	frames := 0
	for time.Now().Before(deadline) && frames < 10 {
		frame, err := nv.readFrame(200)
		if err != nil {
			t.Fatalf("readFrame: %v", err)
		}
		if len(frame) > 0 {
			frames++
		}
	}
	if frames < 10 {
		t.Fatalf("seulement %d trames encodees", frames)
	}
	st := nv.stats()
	if st.Captured == 0 || st.Encoded == 0 || st.Width == 0 || st.Height == 0 {
		t.Fatalf("stats natives invalides: %+v", st)
	}
	w, h := nv.captureSize()
	if w <= 0 || h <= 0 {
		t.Fatalf("taille capture invalide: %dx%d", w, h)
	}
}
