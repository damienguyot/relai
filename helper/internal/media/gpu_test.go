//go:build gpu

package media

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"
)

func percentile(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	idx := int(float64(len(d)-1) * p)
	return d[idx]
}

func TestRealGPUHardwareCodecsAndCadence(t *testing.T) {
	ff := requireRealFFmpeg(t)
	requireRealNativeVideo(t)
	for _, codec := range []string{"h264", "av1"} {
		t.Run(codec, func(t *testing.T) {
			plan := resolveEncoderPlan(codec, true, ff)
			if !plan.Hardware || (plan.Encoder != "h264_nvenc" && plan.Encoder != "av1_nvenc") {
				t.Fatalf("NVENC indisponible pour %s: plan=%+v (RELAI_REQUIRE_GPU)", codec, plan)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			src := CaptureSource{Kind: "test"}
			enc, err := startVideoEncodeWithBackend(ctx, ff, plan, src, 2_000_000, 30, "360p", captureBackendFor(ff, src))
			if err != nil {
				t.Fatalf("encodage NVENC %s: %v", codec, err)
			}
			defer enc.stop()
			stop := errors.New("stop")
			frames := 0
			var intervals []time.Duration
			last := time.Now()
			err = readVideoFrames(enc.stdout, codec, func(f []byte) error {
				if len(f) == 0 {
					return errors.New("trame vide")
				}
				now := time.Now()
				if frames > 0 {
					intervals = append(intervals, now.Sub(last))
				}
				last = now
				frames++
				if frames >= 12 {
					return stop
				}
				return nil
			})
			if err != nil && !errors.Is(err, stop) {
				t.Fatalf("lecture NVENC %s: %v (stderr=%s)", codec, err, enc.stderrString())
			}
			if frames < 12 {
				t.Fatalf("trames NVENC %s = %d, attendu >= 12", codec, frames)
			}
			p95 := percentile(intervals, 0.95)
			p99 := percentile(intervals, 0.99)
			t.Logf("NVENC %s: %d trames, p95=%v p99=%v", codec, frames, p95, p99)
			if p95 > 100*time.Millisecond {
				t.Fatalf("cadence NVENC %s degradee: p95=%v", codec, p95)
			}
		})
	}
}

func TestRealNativeVideoPipelineCadence(t *testing.T) {
	requireRealNativeVideo(t)
	nv, err := newNativeVideo(nativeVideoConfig{
		OutputIdx: 0, FPS: 60, Bitrate: 3_000_000,
		TargetWidth: 1280, TargetHeight: 720, DrawMouse: 1,
	})
	if err != nil {
		t.Fatalf("pipeline natif requis: %v", err)
	}
	defer nv.destroy()
	if err := nv.start(); err != nil {
		t.Fatalf("capture native requise: %v", err)
	}
	defer nv.stop()
	var intervals []time.Duration
	frames := 0
	start := time.Now()
	for time.Since(start) < 3*time.Second && frames < 60 {
		t0 := time.Now()
		buf, err := nv.readFrame(500)
		if err != nil {
			t.Fatalf("readFrame natif: %v", err)
		}
		if len(buf) == 0 {
			continue
		}
		if frames > 0 {
			intervals = append(intervals, time.Since(t0))
		}
		frames++
	}
	if frames < 20 {
		t.Fatalf("pipeline natif: %d trames en 3s", frames)
	}
	st := nv.stats()
	if st.Captured == 0 || st.Encoded == 0 || st.Width <= 0 || st.Height <= 0 {
		t.Fatalf("stats natives invalides: %+v", st)
	}
	p95 := percentile(intervals, 0.95)
	p99 := percentile(intervals, 0.99)
	t.Logf("natif: %d trames, %dx%d, p95=%v p99=%v, drops=%d bnw=%d", frames, st.Width, st.Height, p95, p99, st.Dropped, st.BufferNotWritable)
	if p95 > 100*time.Millisecond {
		t.Fatalf("latence de lecture native p95=%v", p95)
	}
}
