package media

import (
	"log/slog"
	"time"

	"github.com/pion/webrtc/v4/pkg/media"

	"relai/helper/internal/streamspec"
)

const videoSendQueueSize = 4

// videoFramePump possede le chemin canonique trame encodee/lue -> file bornee
// -> TrackLocalStaticSample pour les captures ffmpeg et native : cadence
// d'ecriture, pause, abandons, compteurs et vidage a la fermeture. Les deux
// backends ne different plus que par la source qui appelle push.
type videoFramePump struct {
	manager     *Manager
	pub         *pubSession
	attempt     *captureAttempt
	queue       *videoSendQueue
	done        chan struct{}
	lastEncoded time.Time
	frameCount  int
}

func newVideoFramePump(m *Manager, p *pubSession, attempt *captureAttempt, fps int) *videoFramePump {
	duration := time.Second / time.Duration(streamspec.NormalizeFPS(fps))
	pump := &videoFramePump{
		manager: m,
		pub:     p,
		attempt: attempt,
		queue:   newVideoSendQueue(videoSendQueueSize),
		done:    make(chan struct{}),
	}
	go func() {
		defer close(pump.done)
		for {
			frame, ok := pump.queue.pop()
			if !ok {
				return
			}
			if attempt.stopping.Load() || attempt.ctx.Err() != nil {
				continue
			}
			if m.pubPaused.Load() {
				p.pausedFrames.Add(1)
				continue
			}
			if werr := p.videoTrack.WriteSample(media.Sample{Data: frame, Duration: duration}); werr != nil {
				p.droppedFrames.Add(1)
				continue
			}
			p.sentFrames.Add(1)
			p.sentBytes.Add(uint64(len(frame)))
			m.framesOut.Add(1)
		}
	}()
	return pump
}

// push comptabilise une trame encodee/lue et l'insere dans la file bornee.
// Une trame arrivee apres arret est ignoree sans erreur ; l'annulation du
// contexte de tentative est propagee pour arreter le lecteur amont.
func (p *videoFramePump) push(frame []byte) error {
	if p.attempt.stopping.Load() {
		return nil
	}
	if err := p.attempt.ctx.Err(); err != nil {
		return err
	}
	p.frameCount++
	now := time.Now()
	if !p.lastEncoded.IsZero() {
		p.pub.frameTimeUs.Add(uint64(now.Sub(p.lastEncoded).Microseconds())) //nolint:gosec // duree monotone non negative en microsecondes
	}
	p.lastEncoded = now
	p.pub.encodedFrames.Add(1)
	if p.manager.pubPaused.Load() {
		p.pub.pausedFrames.Add(1)
		return nil
	}
	if p.queue.pushCopy(frame) {
		p.pub.droppedFrames.Add(1)
	}
	return nil
}

func (p *videoFramePump) frames() int {
	return p.frameCount
}

// finish ferme la file et attend le vidage de la derniere trame sans bloquer
// l'arret de la capture au-dela de 500 ms.
func (p *videoFramePump) finish() {
	p.queue.close()
	select {
	case <-p.done:
	case <-p.attempt.ctx.Done():
	case <-time.After(500 * time.Millisecond):
	}
}

// stopCaptureAttempt arrete une tentative de capture native ou ffmpeg de
// maniere unique et journalise l'arret. L'appelant detache d'abord attempt de
// la session (sous verrou) pour qu'aucune autre goroutine ne la redemarre.
func stopCaptureAttempt(attempt *captureAttempt, logger *slog.Logger) {
	if attempt == nil {
		return
	}
	attempt.stopping.Store(true)
	if attempt.native != nil {
		start := time.Now()
		attempt.native.stop()
		attempt.cancel()
		if attempt.nativeDone != nil {
			select {
			case <-attempt.nativeDone:
			case <-time.After(2 * time.Second):
			}
		}
		attempt.native.destroy()
		if logger != nil {
			logger.Info("capture video arret",
				"backend", attempt.backend.String(),
				"pid", 0,
				"duration_ms", time.Since(start).Milliseconds(),
				"forced", false,
			)
		}
		return
	}
	if attempt.enc == nil {
		attempt.cancel()
		return
	}
	res := attempt.enc.stopGraceful()
	attempt.cancel()
	logCaptureStop(logger, attempt.backend, attempt.enc, res)
}
