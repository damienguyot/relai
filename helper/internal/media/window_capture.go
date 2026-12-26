package media

import (
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
)

// Surveillance de la source "window" : a la fermeture de la fenetre capturee,
// le partage doit etre arrete explicitement pour fermer les PeerConnections
// WebRTC et envoyer stopstream (les spectateurs ferment alors leur flux).
// gfxcapture termine par EOF, mais gdigrab peut continuer a produire des
// trames ; IsWindow couvre les deux backends.

var (
	user32Window        = windows.NewLazySystemDLL("user32.dll")
	procIsWindow        = user32Window.NewProc("IsWindow")
	windowWatchInterval atomic.Int64
	windowAliveHook     atomic.Pointer[func(uint64) bool]
)

func windowWatchPeriod() time.Duration {
	if ns := windowWatchInterval.Load(); ns > 0 {
		return time.Duration(ns)
	}
	return 250 * time.Millisecond
}

func isWindowAlive(hwnd uint64) bool {
	if hwnd == 0 {
		return true
	}
	r, _, _ := procIsWindow.Call(uintptr(hwnd))
	return r != 0
}

func windowAliveCheck(hwnd uint64) bool {
	if fn := windowAliveHook.Load(); fn != nil {
		return (*fn)(hwnd)
	}
	return isWindowAlive(hwnd)
}

func (m *Manager) watchWindowSource(p *pubSession, opts PublishOptions, attempt *captureAttempt) {
	if opts.Source.Kind != "window" || opts.Source.HWND == 0 {
		return
	}
	hwnd := opts.Source.HWND
	go func() {
		ticker := time.NewTicker(windowWatchPeriod())
		defer ticker.Stop()
		for {
			select {
			case <-attempt.ctx.Done():
				return
			case <-ticker.C:
				if attempt.stopping.Load() || attempt.ctx.Err() != nil {
					return
				}
				if windowAliveCheck(hwnd) {
					continue
				}
				if attempt.stopping.Swap(true) {
					return
				}
				m.logger.Info("capture video: fenetre partagee fermee", "hwnd", hwnd)
				m.stopPublishFromCapture(p, "fenetre partagee fermee")
				return
			}
		}
	}()
}

// stopSourceCaptureAfterEOF termine le partage quand le backend de capture
// d'une fenetre ou d'une camera s'arrete (EOF gfxcapture, camera debranchee,
// erreur gdigrab/dshow, etc.).
func (m *Manager) stopSourceCaptureAfterEOF(p *pubSession, kind string, attempt *captureAttempt, err error, frames int) {
	if attempt.stopping.Load() || attempt.ctx.Err() != nil || p.ctx.Err() != nil {
		return
	}
	reason := "capture " + kind + " terminee"
	if err != nil {
		reason = errString(err)
	}
	m.logger.Info("capture video: flux termine", "source", kind, "frames", frames, "reason", reason)
	m.stopPublishFromCapture(p, reason)
}
