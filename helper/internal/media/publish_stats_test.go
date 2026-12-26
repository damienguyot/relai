package media

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"relai/helper/internal/protocol"
)

func TestPublishStatsSamples(t *testing.T) {
	saved := publishStatsInterval
	publishStatsInterval = 20 * time.Millisecond
	t.Cleanup(func() { publishStatsInterval = saved })
	exe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-ivf")
	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelInfo}))
	host := &testHost{publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
		return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
	}}
	m := New(Options{Logger: logger, NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, exe)
	if st := m.PublishStats(); st.Active {
		t.Fatal("stats actives hors publication")
	}
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8", FPS: 30, Bitrate: 100})
	waitPublishLifecycle(t, 2*time.Second, func() bool { return m.Snapshot().PublishActive }, "publication non active")
	waitPublishLifecycle(t, 2*time.Second, func() bool {
		st := m.PublishStats()
		if len(st.Samples) < 2 {
			return false
		}
		last := st.Samples[len(st.Samples)-1]
		if last.EncodedTotal == 0 || last.SentTotal == 0 || last.SentBytesTotal == 0 {
			return false
		}
		for _, sample := range st.Samples {
			if sample.BitrateKbps > 0 {
				return true
			}
		}
		return false
	}, "echantillons de statistiques exploitables absents")
	st := m.PublishStats()
	if !st.Active || st.FPS != 30 || st.Codec != "vp8" || len(st.Samples) < 2 {
		t.Fatalf("stats invalides: %+v", st)
	}
	last := st.Samples[len(st.Samples)-1]
	if last.T <= st.Samples[0].T || last.EncodedTotal == 0 || last.SentTotal == 0 {
		t.Fatalf("dernier echantillon invalide: %+v", last)
	}
	if st.Bitrate <= 0 || last.SentBytesTotal == 0 {
		t.Fatalf("debit ou octets envoyes invalides: stats=%+v sample=%+v", st, last)
	}
	var sawBitrate bool
	for _, sample := range st.Samples {
		if sample.BitrateKbps > 0 {
			sawBitrate = true
		}
	}
	if !sawBitrate {
		t.Fatalf("aucun echantillon avec debit: %+v", st.Samples)
	}
	m.StopPublish()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && m.Snapshot().PublishActive {
		time.Sleep(5 * time.Millisecond)
	}
	if m.PublishStats().Active {
		t.Fatal("stats doivent etre inactives apres arret")
	}
}

func TestStatsRates(t *testing.T) {
	bitrate, frame := statsRates(750_000, time.Second, 1_000_000, 60)
	if bitrate < 5999.9 || bitrate > 6000.1 {
		t.Fatalf("bitrate = %v, attendu 6000 kb/s", bitrate)
	}
	if frame < 16.66 || frame > 16.67 {
		t.Fatalf("frame time = %v, attendu 16.67 ms", frame)
	}
	if b, f := statsRates(100, 0, 100, 0); b != 0 || f != 0 {
		t.Fatalf("statsRates sans duree ni trame = %v/%v", b, f)
	}
}
