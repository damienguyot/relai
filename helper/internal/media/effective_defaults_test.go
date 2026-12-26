package media

import (
	"strconv"
	"strings"
	"testing"

	"relai/helper/internal/streamspec"
)

func TestVideoEncodeArgsUsesCanonicalEffectiveDefaults(t *testing.T) {
	plan := encoderPlan{Codec: "vp8", Encoder: "libvpx"}
	cases := []struct {
		fps  int
		want int
	}{
		{0, streamspec.DefaultFPS},
		{-5, streamspec.DefaultFPS},
		{streamspec.MaxFPS + 1, streamspec.DefaultFPS},
		{60, 60},
	}
	for _, tc := range cases {
		args := videoEncodeArgsWithOptions(plan, CaptureSource{Kind: "test"}, 0, tc.fps, "", captureBackendGDIGrab, false)
		joined := strings.Join(args, " ")
		wantRate := "testsrc2=size=640x360:rate=" + strconv.Itoa(tc.want)
		if !strings.Contains(joined, wantRate) {
			t.Errorf("fps=%d: source %q absente de %q", tc.fps, wantRate, joined)
		}
		if !strings.Contains(joined, "-b:v "+strconv.Itoa(streamspec.DefaultEngineBitrateBps)) {
			t.Errorf("fps=%d: debit moteur par defaut absent de %q", tc.fps, joined)
		}
		if !strings.Contains(joined, "-g "+strconv.Itoa(tc.want)) {
			t.Errorf("fps=%d: GOP %d absent de %q", tc.fps, tc.want, joined)
		}
	}
}

func TestAudioInputArgsUseCanonicalDefaultFPS(t *testing.T) {
	for _, fps := range []int{0, -1, streamspec.MaxFPS + 1} {
		args := videoInputArgs(CaptureSource{Kind: "test"}, fps)
		joined := strings.Join(args, " ")
		want := "rate=" + strconv.Itoa(streamspec.DefaultFPS)
		if !strings.Contains(joined, want) {
			t.Errorf("fps=%d: %q absent de %q", fps, want, joined)
		}
	}
}
