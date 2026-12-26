//go:build real

package media

import (
	"bytes"
	"context"
	"errors"
	"os"
	"runtime"
	"testing"
	"time"

	"relai/helper/internal/protocol"
)

func TestRealFFmpegCodecsRoundTrip(t *testing.T) {
	ff := requireRealFFmpeg(t)
	for _, codec := range []string{"vp8", "vp9", "av1", "h264"} {
		t.Run(codec, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			plan := resolveEncoderPlan(codec, false, ff)
			enc, err := startVideoEncode(ctx, ff, plan, CaptureSource{Kind: "test"}, 800_000, "360p")
			if err != nil {
				t.Fatalf("startVideoEncode: %v", err)
			}
			defer enc.stop()
			stop := errors.New("stop")
			var frames [][]byte
			err = readVideoFrames(enc.stdout, codec, func(f []byte) error {
				if len(f) == 0 {
					return errors.New("trame vide")
				}
				frames = append(frames, append([]byte(nil), f...))
				if len(frames) >= 6 {
					return stop
				}
				return nil
			})
			if err != nil && !errors.Is(err, stop) {
				t.Fatalf("lecture encodeur: %v (stderr=%s)", err, enc.stderrString())
			}
			if len(frames) < 6 {
				t.Fatalf("trames encodees = %d, attendu >= 6", len(frames))
			}
			enc.stop()
			var buf bytes.Buffer
			if codec == "h264" {
				for _, f := range frames {
					buf.Write(f)
				}
			} else {
				iw := newIVFWriter(&buf, videoCodecs[codec].FourCC)
				for _, f := range frames {
					if err := iw.WriteFrame(f); err != nil {
						t.Fatalf("ivf write: %v", err)
					}
				}
			}
			var dec *childProc
			if codec == "h264" {
				dec, err = startH264Decode(context.Background(), ff)
			} else {
				dec, err = startIVFDecode(context.Background(), ff)
			}
			if err != nil {
				t.Fatalf("deuxieme ffmpeg (decode): %v", err)
			}
			defer dec.stop()
			go func() {
				_, _ = dec.stdin.Write(buf.Bytes())
				_ = dec.stdin.Close()
			}()
			raw := requireBMP32Header(t, dec.stdout)
			fr, err := newBMPReader(raw).next()
			if err != nil {
				t.Fatalf("decode BMP: %v (stderr=%s)", err, dec.stderrString())
			}
			if fr.W != 640 || fr.H != 360 {
				t.Fatalf("dimensions decodees = %dx%d, attendu 640x360", fr.W, fr.H)
			}
			nonZero := false
			for _, b := range fr.Pix {
				if b != 0 {
					nonZero = true
					break
				}
			}
			if !nonZero {
				t.Fatal("image decodee entierement nulle")
			}
		})
	}
}

func TestRealPublishLifecycleAndSoak(t *testing.T) {
	ff := requireRealFFmpeg(t)
	t.Setenv("RELAI_TEST_NO_AUDIO", "1")
	soakSeconds := 1
	if v := os.Getenv("RELAI_REAL_SOAK_SECONDS"); v != "" {
		n, err := time.ParseDuration(v + "s")
		if err != nil {
			t.Fatalf("RELAI_REAL_SOAK_SECONDS invalide: %v", err)
		}
		soakSeconds = int(n.Seconds())
	}
	if soakSeconds < 1 {
		soakSeconds = 1
	}
	host := &testHost{
		publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
			return protocol.PublishData{Stream: protocol.Stream{ID: "st-real", Name: "soak"}}, nil
		},
		publishStopFn: func() error { return nil },
	}
	m := New(Options{Logger: discardLogger(), NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, ff)
	before := runtime.NumGoroutine()
	deadline := time.Now().Add(time.Duration(soakSeconds) * time.Second)
	cycles := 0
	for time.Now().Before(deadline) {
		cycles++
		m.StartPublish(PublishOptions{
			Name: "soak", Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8",
			FPS: 30, Resolution: "360p", Bitrate: 800_000, Debug: false,
		})
		waitPublishLifecycle(t, 8*time.Second, func() bool {
			s := m.Snapshot()
			return s.PublishActive && s.FramesOut >= 3
		}, "publication reelle inactive ou sans trames")
		if snap := m.Snapshot(); snap.PublishStatus != "En direct" {
			t.Fatalf("statut publication = %q", snap.PublishStatus)
		}
		m.StopPublish()
		waitPublishLifecycle(t, 8*time.Second, func() bool {
			s := m.Snapshot()
			return !s.PublishActive && s.PublishStatus == ""
		}, "arret publication non termine")
		if cycles >= 2 && time.Now().After(deadline) {
			break
		}
	}
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		return m.pub == nil && !m.pubActive
	}, "session publication encore attachee")
	time.Sleep(150 * time.Millisecond)
	runtime.GC()
	after := runtime.NumGoroutine()
	if after > before+12 {
		t.Fatalf("fuite de goroutines possible: avant=%d apres=%d cycles=%d", before, after, cycles)
	}
	t.Logf("soak reel: %d cycles en %ds, goroutines %d -> %d", cycles, soakSeconds, before, after)
}
