package media

import (
	"context"
	"sync"
	"time"

	"relai/helper/internal/streamspec"
)

var publishStatsInterval = 1 * time.Second

const maxPublishStatsSamples = 120

// PublishStatsSample est un echantillon par seconde du partage actif.
type PublishStatsSample struct {
	T              int64   `json:"t"`
	Captured       uint64  `json:"captured"`
	Encoded        uint64  `json:"encoded"`
	Sent           uint64  `json:"sent"`
	Paused         uint64  `json:"paused"`
	Dropped        uint64  `json:"dropped"`
	Bnw            uint64  `json:"bnw"`
	Skipped        uint64  `json:"skipped"`
	Audio          uint64  `json:"audio"`
	Viewed         uint64  `json:"viewed"`
	Peers          int     `json:"peers"`
	Pending        int     `json:"pending"`
	CapturedTotal  uint64  `json:"capturedTotal"`
	EncodedTotal   uint64  `json:"encodedTotal"`
	SentTotal      uint64  `json:"sentTotal"`
	SentBytesTotal uint64  `json:"sentBytesTotal"`
	BitrateKbps    float64 `json:"bitrateKbps"`
	FrameTimeMs    float64 `json:"frameTimeMs"`
}

// PublishStats est la reponse de la commande Qt stream_stats.
type PublishStats struct {
	Active  bool                 `json:"active"`
	FPS     int                  `json:"fps"`
	Bitrate int                  `json:"bitrate"`
	Codec   string               `json:"codec"`
	Backend string               `json:"backend"`
	Samples []PublishStatsSample `json:"samples"`
}

type publishStatsRing struct {
	mu      sync.Mutex
	start   time.Time
	samples []PublishStatsSample
}

func (p *pubSession) resetStats() {
	p.stats.mu.Lock()
	p.stats.start = time.Now()
	p.stats.samples = p.stats.samples[:0]
	p.stats.mu.Unlock()
}

func (p *pubSession) appendStatsSample(sample PublishStatsSample) {
	p.stats.mu.Lock()
	if len(p.stats.samples) >= maxPublishStatsSamples {
		copy(p.stats.samples, p.stats.samples[1:])
		p.stats.samples = p.stats.samples[:len(p.stats.samples)-1]
	}
	p.stats.samples = append(p.stats.samples, sample)
	p.stats.mu.Unlock()
}

func (p *pubSession) statsSnapshot() []PublishStatsSample {
	p.stats.mu.Lock()
	defer p.stats.mu.Unlock()
	out := make([]PublishStatsSample, len(p.stats.samples))
	copy(out, p.stats.samples)
	return out
}

func deltaUint64(now, last uint64) uint64 {
	if now >= last {
		return now - last
	}
	return now
}

// statsRates calcule le debit video (kb/s) et le temps de trame moyen (ms)
// d'un intervalle d'echantillonnage.
func statsRates(deltaBytes uint64, elapsed time.Duration, deltaFrameUs, deltaEncoded uint64) (bitrateKbps, frameTimeMs float64) {
	if elapsed > 0 {
		bitrateKbps = float64(deltaBytes) * 8.0 / 1000.0 / elapsed.Seconds()
	}
	if deltaEncoded > 0 {
		frameTimeMs = float64(deltaFrameUs) / 1000.0 / float64(deltaEncoded)
	}
	return bitrateKbps, frameTimeMs
}

func (m *Manager) runPublishStats(ctx context.Context, p *pubSession, interval time.Duration) {
	p.resetStats()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	tracker := &publishCounterTracker{}
	var lastSample time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, totals, deltas := tracker.read(m, p)
			nowSample := time.Now()
			elapsed := interval
			if !lastSample.IsZero() {
				elapsed = nowSample.Sub(lastSample)
			}
			lastSample = nowSample
			bitrateKbps, frameTimeMs := statsRates(deltas.bytes, elapsed, deltas.frameUs, deltas.encoded)

			sample := PublishStatsSample{
				Captured:       deltas.captured,
				Encoded:        deltas.encoded,
				Sent:           deltas.sent,
				Paused:         deltas.paused,
				Dropped:        deltas.dropped + deltas.nativeDropped,
				Bnw:            deltas.nativeBnw,
				Skipped:        deltas.nativeSkipped,
				Audio:          deltas.audio,
				Viewed:         deltas.viewed,
				CapturedTotal:  totals.captured,
				EncodedTotal:   totals.encoded,
				SentTotal:      totals.sent,
				SentBytesTotal: totals.bytes,
				BitrateKbps:    bitrateKbps,
				FrameTimeMs:    frameTimeMs,
			}
			p.mu.Lock()
			sample.Peers = len(p.peers)
			sample.Pending = len(p.pending)
			p.mu.Unlock()
			p.stats.mu.Lock()
			if p.stats.start.IsZero() {
				p.stats.start = time.Now()
			}
			sample.T = time.Since(p.stats.start).Milliseconds()
			p.stats.mu.Unlock()
			p.appendStatsSample(sample)
		}
	}
}

// PublishStats retourne l'historique des mesures du partage actif.
func (m *Manager) PublishStats() PublishStats {
	m.mu.Lock()
	p := m.pub
	active := m.pubActive && p != nil
	opts := m.pubOpts
	codec := m.pubOpts.VideoCodec
	m.mu.Unlock()
	bitrate := streamspec.NormalizeBitrate(opts.Bitrate)
	if !active {
		return PublishStats{Active: false, FPS: opts.FPS, Bitrate: bitrate, Codec: streamspec.NormalizeVideoCodec(codec), Samples: []PublishStatsSample{}}
	}
	backend := ""
	p.videoMu.Lock()
	attempt := p.videoAttempt
	p.videoMu.Unlock()
	if attempt != nil {
		backend = attempt.backend.String()
	}
	return PublishStats{
		Active:  true,
		FPS:     opts.FPS,
		Bitrate: bitrate,
		Codec:   p.codec,
		Backend: backend,
		Samples: p.statsSnapshot(),
	}
}
