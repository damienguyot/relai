package media

import (
	"context"

	"relai/helper/internal/streamspec"
)

func boolToInt(v bool) int32 {
	if v {
		return 1
	}
	return 0
}

func nativeVideoEligible(p *pubSession, opts PublishOptions) bool {
	if p == nil || p.codec != "av1" || p.encoder.Encoder != "av1_nvenc" {
		return false
	}
	src := opts.Source
	if (src.Kind != "monitor" && src.Kind != "screen") || !src.DXGIOutputSet || src.DXGIOutput < 0 {
		return false
	}
	return findTool("relai-video.dll") != ""
}

// tryStartNativeVideo tente le pipeline natif TS6 (capture DXGI + sws_scale +
// av1_nvenc in-process). Retourne false si indisponible pour laisser le repli
// ffmpeg prendre le relais.
func (m *Manager) tryStartNativeVideo(p *pubSession, opts PublishOptions, gen uint64) bool {
	if !nativeVideoEligible(p, opts) {
		return false
	}
	p.videoStartMu.Lock()
	defer p.videoStartMu.Unlock()
	p.videoMu.Lock()
	if p.videoGen != gen || p.ctx.Err() != nil {
		p.videoMu.Unlock()
		return false
	}
	old := p.videoAttempt
	p.videoAttempt = nil
	p.videoMu.Unlock()
	if old != nil {
		stopCaptureAttempt(old, m.logger)
	}

	fps := streamspec.NormalizeFPSForCodec(opts.FPS, opts.VideoCodec)
	bitrate := streamspec.NormalizeBitrate(opts.Bitrate)
	targetW, targetH, ok := streamspec.ResolutionDimensions(opts.Resolution)
	if !ok {
		targetW, targetH = 0, 0
	}
	cfg := nativeVideoConfig{
		OutputIdx:    int32(opts.Source.DXGIOutput), //nolint:gosec // index de sortie DXGI borne par la configuration native
		FPS:          int32(fps),                    //nolint:gosec // FPS borne par streamspec.NormalizeFPSForCodec
		Bitrate:      int32(bitrate),                //nolint:gosec // debit borne par streamspec.NormalizeBitrate
		TargetWidth:  int32(targetW),
		TargetHeight: int32(targetH),
		DrawMouse:    boolToInt(!opts.Source.HideCursor),
		Debug:        boolToInt(opts.Debug),
	}
	nv, err := newNativeVideo(cfg)
	if err != nil {
		m.logger.Warn("capture video native indisponible", "err", err)
		return false
	}
	if err := nv.start(); err != nil {
		msg := err.Error()
		if le := nv.lastError(); le != "" {
			msg = le
		}
		nv.destroy()
		m.logger.Warn("capture video native demarrage", "err", msg)
		return false
	}
	ctx, cancel := context.WithCancel(p.ctx)
	attempt := &captureAttempt{
		ctx:        ctx,
		cancel:     cancel,
		native:     nv,
		nativeDone: make(chan struct{}),
		backend:    captureBackendNative,
		gen:        gen,
	}
	p.videoMu.Lock()
	if p.videoGen != gen || p.ctx.Err() != nil {
		p.videoMu.Unlock()
		cancel()
		nv.stop()
		nv.destroy()
		return false
	}
	p.videoAttempt = attempt
	p.videoMu.Unlock()
	m.logger.Info("capture video", "backend", captureBackendNative.String(), "source", opts.Source.Kind, "pid", 0)
	go m.runNativeCaptureAttempt(p, opts, attempt, fps)
	return true
}

func (m *Manager) runNativeCaptureAttempt(p *pubSession, opts PublishOptions, attempt *captureAttempt, fps int) {
	defer close(attempt.nativeDone)
	pump := newVideoFramePump(m, p, attempt, fps)
	var readErr error
	for !attempt.stopping.Load() && attempt.ctx.Err() == nil {
		frame, err := attempt.native.readFrame(200)
		if err != nil {
			readErr = err
			break
		}
		if len(frame) == 0 {
			continue
		}
		if err := pump.push(frame); err != nil {
			break
		}
	}
	pump.finish()
	frames := pump.frames()
	if attempt.stopping.Load() || attempt.ctx.Err() != nil || p.ctx.Err() != nil {
		return
	}
	if frames == 0 || readErr != nil {
		m.logger.Warn("lecture video native", "codec", p.codec, "encodeur", p.encoder.Encoder, "err", readErr)
		p.videoMu.Lock()
		if p.videoAttempt == attempt {
			p.videoAttempt = nil
		}
		p.videoMu.Unlock()
		attempt.native.stop()
		attempt.native.destroy()
		chain := captureBackendChain(m.ffmpegPath(), opts.Source)
		if err := m.startPubVideoChain(p, opts, chain, 0, attempt.gen); err != nil {
			m.logger.Warn("repli capture video", "err", err)
		}
	}
}
