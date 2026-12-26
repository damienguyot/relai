package media

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestVideoFramePumpPausedFramesCountedWithoutSend(t *testing.T) {
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	p := newTestPubSession(t, "vp8")
	ctx, cancel := context.WithCancel(context.Background())
	attempt := &captureAttempt{ctx: ctx, cancel: cancel}
	pump := newVideoFramePump(m, p, attempt, 30)
	m.pubPaused.Store(true)
	if err := pump.push([]byte{1, 2, 3}); err != nil {
		t.Fatalf("push 1: %v", err)
	}
	time.Sleep(2 * time.Millisecond)
	if err := pump.push([]byte{4}); err != nil {
		t.Fatalf("push 2: %v", err)
	}
	pump.finish()
	if pump.frames() != 2 || p.encodedFrames.Load() != 2 || p.pausedFrames.Load() != 2 {
		t.Fatalf("compteurs pause: frames=%d encoded=%d paused=%d", pump.frames(), p.encodedFrames.Load(), p.pausedFrames.Load())
	}
	if p.sentFrames.Load() != 0 || p.sentBytes.Load() != 0 || p.droppedFrames.Load() != 0 {
		t.Fatalf("pause ne doit rien envoyer: sent=%d bytes=%d dropped=%d", p.sentFrames.Load(), p.sentBytes.Load(), p.droppedFrames.Load())
	}
	if p.frameTimeUs.Load() == 0 {
		t.Fatal("intervalle de trame non mesure")
	}
	cancel()
}

func TestVideoFramePumpRejectsAfterStopOrCancel(t *testing.T) {
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	p := newTestPubSession(t, "vp8")
	ctx, cancel := context.WithCancel(context.Background())
	attempt := &captureAttempt{ctx: ctx, cancel: cancel}
	pump := newVideoFramePump(m, p, attempt, 30)
	attempt.stopping.Store(true)
	if err := pump.push([]byte{1}); err != nil {
		t.Fatalf("push apres arret: %v", err)
	}
	pump.finish()
	if pump.frames() != 0 || p.encodedFrames.Load() != 0 {
		t.Fatalf("trame comptee apres arret: frames=%d encoded=%d", pump.frames(), p.encodedFrames.Load())
	}
	cancel()

	canceledCtx, canceled := context.WithCancel(context.Background())
	canceled()
	attempt2 := &captureAttempt{ctx: canceledCtx, cancel: func() {}}
	pump2 := newVideoFramePump(m, p, attempt2, 30)
	if err := pump2.push([]byte{2}); !errors.Is(err, context.Canceled) {
		t.Fatalf("push avec contexte annule = %v, attendu context.Canceled", err)
	}
	pump2.finish()
	if pump2.frames() != 0 {
		t.Fatalf("trame comptee avec contexte annule: %d", pump2.frames())
	}
}
