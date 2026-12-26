package media

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"

	"relai/helper/internal/streamspec"
)

type captureAttempt struct {
	ctx        context.Context
	cancel     context.CancelFunc
	enc        *childProc
	native     *nativeVideo
	nativeDone chan struct{}
	backend    captureBackend
	gen        uint64
	advanced   atomic.Bool
	stopping   atomic.Bool
}

// startPubVideo lance (ou remplace pour une mise a jour a la volee) la chaine
// de capture video. Les spectateurs restent connectes lors d'un redemarrage.
func (m *Manager) startPubVideo(p *pubSession, opts PublishOptions) error {
	chain := captureBackendChain(m.ffmpegPath(), opts.Source)
	p.videoMu.Lock()
	p.videoGen++
	gen := p.videoGen
	p.videoMu.Unlock()
	if m.tryStartNativeVideo(p, opts, gen) {
		return nil
	}
	return m.startPubVideoChain(p, opts, chain, 0, gen)
}

func logCaptureStop(logger *slog.Logger, backend captureBackend, enc *childProc, res procStopResult) {
	if logger == nil || enc == nil {
		return
	}
	logger.Info("capture video arret",
		"backend", backend.String(),
		"pid", enc.pid(),
		"duration_ms", res.duration.Milliseconds(),
		"forced", res.forced,
	)
}

func (m *Manager) startPubVideoChain(p *pubSession, opts PublishOptions, chain []captureBackend, startIdx int, gen uint64) error {
	p.videoStartMu.Lock()
	defer p.videoStartMu.Unlock()
	fps := streamspec.NormalizeFPSForCodec(opts.FPS, opts.VideoCodec)
	// Arrete l'ancienne capture avant de lancer la nouvelle : jamais deux
	// processus de capture actifs simultanement.
	p.videoMu.Lock()
	if p.videoGen != gen || p.ctx.Err() != nil {
		p.videoMu.Unlock()
		return nil
	}
	old := p.videoAttempt
	p.videoAttempt = nil
	p.videoMu.Unlock()
	if old != nil {
		stopCaptureAttempt(old, m.logger)
	}
	for idx := startIdx; idx < len(chain); idx++ {
		p.videoMu.Lock()
		if p.videoGen != gen || p.ctx.Err() != nil {
			p.videoMu.Unlock()
			return nil
		}
		p.videoMu.Unlock()
		backend := chain[idx]
		ctx, cancel := context.WithCancel(p.ctx)
		enc, err := startVideoEncodeBackendDebug(ctx, m.ffmpegPath(), p.encoder, opts.Source, opts.Bitrate, fps, opts.Resolution, backend, opts.Debug)
		if err != nil {
			cancel()
			if idx+1 < len(chain) {
				m.logger.Warn("capture video indisponible", "backend", backend.String(), "suivant", chain[idx+1].String(), "err", err)
				continue
			}
			return err
		}
		attempt := &captureAttempt{ctx: ctx, cancel: cancel, enc: enc, backend: backend, gen: gen}
		p.videoMu.Lock()
		if p.videoGen != gen || p.ctx.Err() != nil {
			p.videoMu.Unlock()
			go func() { _, _ = io.Copy(io.Discard, enc.stdout) }()
			res := enc.stopGraceful()
			cancel()
			logCaptureStop(m.logger, backend, enc, res)
			return nil
		}
		p.videoAttempt = attempt
		p.videoMu.Unlock()
		m.logger.Info("capture video", "backend", backend.String(), "source", opts.Source.Kind, "pid", enc.pid())
		go m.runCaptureAttempt(p, opts, chain, idx, attempt, fps)
		m.watchWindowSource(p, opts, attempt)
		return nil
	}
	return nil
}

func (m *Manager) advanceCaptureBackend(p *pubSession, opts PublishOptions, chain []captureBackend, idx int, attempt *captureAttempt, reason string, attrs ...any) {
	if idx+1 >= len(chain) {
		return
	}
	p.videoMu.Lock()
	stale := p.videoGen != attempt.gen || p.videoAttempt != attempt || p.ctx.Err() != nil
	p.videoMu.Unlock()
	if stale || attempt.ctx.Err() != nil {
		return
	}
	if !attempt.advanced.CompareAndSwap(false, true) {
		return
	}
	next := chain[idx+1]
	pid := 0
	if attempt.enc != nil {
		pid = attempt.enc.pid()
	}
	logAttrs := append([]any{"backend", attempt.backend.String(), "pid", pid, "suivant", next.String()}, attrs...)
	m.logger.Warn(reason, logAttrs...)
	if err := m.startPubVideoChain(p, opts, chain, idx+1, attempt.gen); err != nil {
		m.logger.Warn("repli capture video", "backend", next.String(), "err", err)
	}
}

func (m *Manager) runCaptureAttempt(p *pubSession, opts PublishOptions, chain []captureBackend, idx int, attempt *captureAttempt, fps int) {
	pump := newVideoFramePump(m, p, attempt, fps)
	err := readVideoFrames(attempt.enc.stdout, p.codec, pump.push)
	pump.finish()
	frames := pump.frames()
	if attempt.stopping.Load() || attempt.ctx.Err() != nil || p.ctx.Err() != nil {
		return
	}
	if frames == 0 && idx+1 < len(chain) {
		m.advanceCaptureBackend(p, opts, chain, idx, attempt, "capture video indisponible",
			"err", err, "stderr", strings.TrimSpace(attempt.enc.stderrString()))
		return
	}
	if err != nil || frames == 0 {
		m.logger.Warn("lecture video", "codec", p.codec, "encodeur", p.encoder.Encoder, "err", err)
	}
	if opts.Source.Kind == "window" || opts.Source.Kind == "camera" {
		m.stopSourceCaptureAfterEOF(p, opts.Source.Kind, attempt, err, frames)
	}
}

func (p *pubSession) stopVideo() {
	p.videoStartMu.Lock()
	defer p.videoStartMu.Unlock()
	p.videoMu.Lock()
	p.videoGen++
	attempt := p.videoAttempt
	p.videoAttempt = nil
	p.videoMu.Unlock()
	stopCaptureAttempt(attempt, p.logger)
}
