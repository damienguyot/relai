package media

import (
	"context"
	"time"
)

var publishDebugInterval = 1 * time.Second

func (p *pubSession) stopDebug() {
	p.debugMu.Lock()
	cancel := p.debugCancel
	p.debugCancel = nil
	p.debugMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (m *Manager) setPublishDebug(p *pubSession, opts PublishOptions, enabled bool) {
	p.debugMu.Lock()
	cancel := p.debugCancel
	p.debugCancel = nil
	if enabled {
		ctx, debugCancel := context.WithCancel(p.ctx)
		p.debugCancel = debugCancel
		go m.runPublishDebug(ctx, p, opts)
	}
	p.debugMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// runPublishDebug journalise toutes les 1 s les compteurs du partage actif :
// trames reellement capturees (showinfo, sans filtre fps), encodees
// (echantillons lus sur stdout ffmpeg), envoyees aux spectateurs, pause,
// rejets, audio et trames de visionnage decodees.
func (m *Manager) runPublishDebug(ctx context.Context, p *pubSession, opts PublishOptions) {
	ticker := time.NewTicker(publishDebugInterval)
	defer ticker.Stop()
	tracker := &publishCounterTracker{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			attempt, totals, deltas := tracker.read(m, p)
			backend := ""
			if attempt != nil {
				backend = attempt.backend.String()
			}
			p.mu.Lock()
			peers := len(p.peers)
			pending := len(p.pending)
			p.mu.Unlock()
			m.logger.Info("stream debug",
				"backend", backend,
				"source", opts.Source.Kind,
				"target_fps", opts.FPS,
				"captured_1s", deltas.captured,
				"encoded_1s", deltas.encoded,
				"sent_1s", deltas.sent,
				"paused_1s", deltas.paused,
				"dropped_1s", deltas.dropped+deltas.nativeDropped,
				"bnw_1s", deltas.nativeBnw,
				"capture_skipped_1s", deltas.nativeSkipped,
				"audio_1s", deltas.audio,
				"viewed_1s", deltas.viewed,
				"peers", peers,
				"pending", pending,
				"captured_total", totals.captured,
				"encoded_total", totals.encoded,
				"sent_total", totals.sent,
			)
		}
	}
}
