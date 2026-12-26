package media

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"relai/helper/internal/protocol"
)

func newPublishLifecycleManager(t *testing.T, host Host) *Manager {
	t.Helper()
	exe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-ivf")
	m := New(Options{Logger: discardLogger(), NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, exe)
	return m
}

func waitPublishLifecycle(t *testing.T, timeout time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal(msg)
}

func publishStarting(m *Manager) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pubStarting
}

func TestStartPublishFallsBackToGdigrabWhenGfxCaptureFails(t *testing.T) {
	overrideWindowAlive(t, func(uint64) bool { return true })
	exe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-gfx-fallback")
	host := &testHost{
		publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
			return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
		},
	}
	m := New(Options{Logger: discardLogger(), NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, exe)
	m.StartPublish(PublishOptions{
		Source:     CaptureSource{Kind: "window", Title: "Fenetre test", HWND: 4242},
		VideoCodec: "vp8",
		FPS:        30,
	})
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		s := m.Snapshot()
		return s.PublishActive && s.FramesOut > 0
	}, "repli gdigrab non actif ou aucune trame produite")
	m.StopPublish()
}

func TestStartPublishConcurrentCallsStartOnce(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseFn := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseFn)
	var startCalls atomic.Int32
	host := &testHost{
		publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
			if startCalls.Add(1) == 1 {
				close(entered)
				<-release
			}
			return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
		},
	}
	m := newPublishLifecycleManager(t, host)
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		select {
		case <-entered:
			return true
		default:
			return false
		}
	}, "PublishStart non atteint")
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
		}()
	}
	wg.Wait()
	if got := startCalls.Load(); got != 1 {
		t.Fatalf("StartPublish concurrents ont annonce %d flux, attendu 1", got)
	}
	releaseFn()
	waitPublishLifecycle(t, 3*time.Second, func() bool { return m.Snapshot().PublishActive }, "publication non active")
	if got := startCalls.Load(); got != 1 {
		t.Fatalf("appels PublishStart = %d, attendu 1", got)
	}
	m.StopPublish()
}

func TestCancelPublishStartCleansUpWithoutActivation(t *testing.T) {
	cases := []struct {
		name   string
		cancel func(*Manager)
	}{
		{"StopPublish", func(m *Manager) { m.StopPublish() }},
		{"Reset", func(m *Manager) { m.Reset() }},
		{"OnPublishEnded", func(m *Manager) { m.OnPublishEnded() }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entered := make(chan struct{})
			release := make(chan struct{})
			var releaseOnce sync.Once
			releaseFn := func() { releaseOnce.Do(func() { close(release) }) }
			t.Cleanup(releaseFn)
			var startCalls, stopCalls atomic.Int32
			host := &testHost{
				publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
					if startCalls.Add(1) == 1 {
						close(entered)
						<-release
					}
					return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
				},
				publishStopFn: func() error {
					stopCalls.Add(1)
					return nil
				},
			}
			m := newPublishLifecycleManager(t, host)
			m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
			waitPublishLifecycle(t, 3*time.Second, func() bool {
				select {
				case <-entered:
					return true
				default:
					return false
				}
			}, "PublishStart non atteint")
			tc.cancel(m)
			if s := m.Snapshot(); s.PublishActive || s.PublishStatus != "" {
				t.Fatalf("apres annulation = %+v", s)
			}
			releaseFn()
			waitPublishLifecycle(t, 3*time.Second, func() bool { return !publishStarting(m) }, "demarrage annule non libere")
			waitPublishLifecycle(t, 3*time.Second, func() bool { return stopCalls.Load() == 1 }, "PublishStop de reconciliation absent")
			if s := m.Snapshot(); s.PublishActive || s.PublishStatus != "" {
				t.Fatalf("etat final apres annulation = %+v", s)
			}
		})
	}
}

func TestStopPublishCancelsStartAllowsNextStart(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseFn := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseFn)
	var startCalls, stopCalls atomic.Int32
	host := &testHost{
		publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
			if startCalls.Add(1) == 1 {
				close(entered)
				<-release
			}
			return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
		},
		publishStopFn: func() error {
			stopCalls.Add(1)
			return nil
		},
	}
	m := newPublishLifecycleManager(t, host)
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		select {
		case <-entered:
			return true
		default:
			return false
		}
	}, "PublishStart non atteint")
	m.StopPublish()
	releaseFn()
	waitPublishLifecycle(t, 3*time.Second, func() bool { return !publishStarting(m) }, "premier demarrage non libere")
	if got := stopCalls.Load(); got != 1 {
		t.Fatalf("PublishStop apres annulation = %d, attendu 1", got)
	}
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
	waitPublishLifecycle(t, 3*time.Second, func() bool { return m.Snapshot().PublishActive }, "second demarrage non actif")
	if got := startCalls.Load(); got != 2 {
		t.Fatalf("appels PublishStart = %d, attendu 2", got)
	}
	m.StopPublish()
	waitPublishLifecycle(t, 3*time.Second, func() bool { return stopCalls.Load() == 2 }, "second PublishStop absent")
}

func TestPublishStartFailureKeepsStopStatusEmpty(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseFn := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseFn)
	var startCalls, stopCalls atomic.Int32
	host := &testHost{
		publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
			if startCalls.Add(1) == 1 {
				close(entered)
				<-release
			}
			return protocol.PublishData{}, errors.New("refus")
		},
		publishStopFn: func() error {
			stopCalls.Add(1)
			return nil
		},
	}
	m := newPublishLifecycleManager(t, host)
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		select {
		case <-entered:
			return true
		default:
			return false
		}
	}, "PublishStart non atteint")
	m.StopPublish()
	releaseFn()
	waitPublishLifecycle(t, 3*time.Second, func() bool { return !publishStarting(m) }, "demarrage non libere")
	if s := m.Snapshot(); s.PublishActive || s.PublishStatus != "" {
		t.Fatalf("echec annule a ecrase l'arret: %+v", s)
	}
	if got := stopCalls.Load(); got != 0 {
		t.Fatalf("PublishStop appele %d fois sans flux annonce", got)
	}
}

func TestStartPublishCanRetryAfterFailure(t *testing.T) {
	var startCalls atomic.Int32
	host := &testHost{
		publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
			if startCalls.Add(1) == 1 {
				return protocol.PublishData{}, errors.New("refus")
			}
			return protocol.PublishData{Stream: protocol.Stream{ID: "st-2", Name: "Nom"}}, nil
		},
	}
	m := newPublishLifecycleManager(t, host)
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		s := m.Snapshot()
		return !publishStarting(m) && strings.HasPrefix(s.PublishStatus, "Echec")
	}, "echec de demarrage non expose")
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
	waitPublishLifecycle(t, 3*time.Second, func() bool { return m.Snapshot().PublishActive }, "reessai non actif")
	if got := startCalls.Load(); got != 2 {
		t.Fatalf("appels PublishStart = %d, attendu 2", got)
	}
	m.StopPublish()
}

func TestWaitPendingHostStop(t *testing.T) {
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	done := make(chan struct{})
	m.mu.Lock()
	m.pubStopDone = done
	m.mu.Unlock()
	result := make(chan error, 1)
	go func() { result <- m.waitPendingHostStop(context.Background()) }()
	select {
	case err := <-result:
		t.Fatalf("attente terminee avant PublishStop: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(done)
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("attente PublishStop = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("attente PublishStop non debloquee")
	}
	// Un demarrage annule pendant l'attente doit sortir immediatement.
	blocked := make(chan struct{})
	m.mu.Lock()
	m.pubStopDone = blocked
	m.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := m.waitPendingHostStop(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("attente annulee = %v", err)
	}
}

type countingWriteCloser struct {
	mu     sync.Mutex
	closes int
}

func (c *countingWriteCloser) Write(p []byte) (int, error) { return len(p), nil }

func (c *countingWriteCloser) Close() error {
	c.mu.Lock()
	c.closes++
	c.mu.Unlock()
	return nil
}

func (c *countingWriteCloser) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closes
}

func newFakeAudioProc() (*childProc, *countingWriteCloser) {
	closer := &countingWriteCloser{}
	return &childProc{cmd: &exec.Cmd{}, stdin: closer}, closer
}

func TestAttachAudioAfterCancelStopsProcesses(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	p := &pubSession{ctx: ctx, cancel: cancel}
	proc, procCloser := newFakeAudioProc()
	enc, encCloser := newFakeAudioProc()
	if !p.attachAudio([]*childProc{proc}, enc) {
		t.Fatal("attachement audio refuse avec contexte actif")
	}
	if procCloser.count() != 0 || encCloser.count() != 0 {
		t.Fatal("processus audio arrete avant attachement")
	}
	if len(p.audioPCMs) != 1 || p.audioEnc != enc {
		t.Fatal("processus audio non attaches")
	}
	p.stopAudio()
	if procCloser.count() != 1 || encCloser.count() != 1 {
		t.Fatalf("stopAudio fermetures = %d/%d, attendu 1/1", procCloser.count(), encCloser.count())
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2()
	p2 := &pubSession{ctx: ctx2, cancel: cancel2}
	proc2, procCloser2 := newFakeAudioProc()
	enc2, encCloser2 := newFakeAudioProc()
	if p2.attachAudio([]*childProc{proc2}, enc2) {
		t.Fatal("attachement audio accepte apres annulation")
	}
	if p2.audioPCMs != nil || p2.audioEnc != nil {
		t.Fatal("processus audio attaches apres annulation")
	}
	if procCloser2.count() != 1 || encCloser2.count() != 1 {
		t.Fatalf("processus orphelins apres annulation: fermetures %d/%d", procCloser2.count(), encCloser2.count())
	}
}

func TestAttachAudioRacesWithStopAudio(t *testing.T) {
	for i := range 100 {
		ctx, cancel := context.WithCancel(context.Background())
		p := &pubSession{ctx: ctx, cancel: cancel}
		proc, procCloser := newFakeAudioProc()
		enc, encCloser := newFakeAudioProc()
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			p.attachAudio([]*childProc{proc}, enc)
		}()
		go func() {
			defer wg.Done()
			p.cancel()
			p.stopAudio()
		}()
		wg.Wait()
		p.stopAudio()
		if p.audioPCMs != nil || p.audioEnc != nil {
			t.Fatalf("iteration %d: processus audio restes attaches", i)
		}
		if procCloser.count() != 1 || encCloser.count() != 1 {
			t.Fatalf("iteration %d: fermetures %d/%d, attendu 1/1", i, procCloser.count(), encCloser.count())
		}
	}
}

func TestStopPublishCancelsAudioStart(t *testing.T) {
	exe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "")
	t.Setenv("RELAI_TEST_FFMPEG_MODE", "ffmpeg-ivf")
	t.Setenv("RELAI_TEST_AUDIO_MODE", "audio-block")
	t.Setenv("RELAI_TOOL_RELAI-AUDIO", exe)
	signalFile := filepath.Join(t.TempDir(), "audio-started")
	t.Setenv("RELAI_TEST_AUDIO_SIGNAL", signalFile)
	var startCalls atomic.Int32
	host := &testHost{
		publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
			startCalls.Add(1)
			return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
		},
	}
	m := New(Options{Logger: discardLogger(), NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, exe)
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8", Audio: true})
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		_, statErr := os.Stat(signalFile)
		return statErr == nil
	}, "helper audio non demarre")
	m.StopPublish()
	waitPublishLifecycle(t, 3*time.Second, func() bool { return !publishStarting(m) }, "demarrage audio annule non libere")
	if s := m.Snapshot(); s.PublishActive || s.PublishStatus != "" {
		t.Fatalf("etat apres annulation audio = %+v", s)
	}
	if got := startCalls.Load(); got != 0 {
		t.Fatalf("PublishStart appele %d fois malgre l'annulation audio", got)
	}
}

func TestStopPublishTwiceSendsOneHostStop(t *testing.T) {
	var stopCalls atomic.Int32
	host := &testHost{
		publishStopFn: func() error {
			stopCalls.Add(1)
			return nil
		},
	}
	m := newPublishLifecycleManager(t, host)
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
	waitPublishLifecycle(t, 3*time.Second, func() bool { return m.Snapshot().PublishActive }, "publication non active")
	m.StopPublish()
	m.StopPublish()
	waitPublishLifecycle(t, 3*time.Second, func() bool { return stopCalls.Load() == 1 }, "PublishStop absent")
	time.Sleep(50 * time.Millisecond)
	if got := stopCalls.Load(); got != 1 {
		t.Fatalf("PublishStop apres double arret = %d, attendu 1", got)
	}
	if s := m.Snapshot(); s.PublishActive || s.PublishStatus != "" {
		t.Fatalf("etat apres double arret = %+v", s)
	}
}

func TestCancelPublishStartWhileWaitingHostStop(t *testing.T) {
	stopEntered := make(chan struct{})
	stopRelease := make(chan struct{})
	var releaseOnce sync.Once
	releaseFn := func() { releaseOnce.Do(func() { close(stopRelease) }) }
	t.Cleanup(releaseFn)
	var startCalls, stopCalls atomic.Int32
	host := &testHost{
		publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
			startCalls.Add(1)
			return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
		},
		publishStopFn: func() error {
			if stopCalls.Add(1) == 1 {
				close(stopEntered)
				<-stopRelease
			}
			return nil
		},
	}
	m := newPublishLifecycleManager(t, host)
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
	waitPublishLifecycle(t, 3*time.Second, func() bool { return m.Snapshot().PublishActive }, "premiere publication non active")
	m.StopPublish()
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		select {
		case <-stopEntered:
			return true
		default:
			return false
		}
	}, "PublishStop asynchrone non demarre")
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
	time.Sleep(100 * time.Millisecond)
	if got := startCalls.Load(); got != 1 {
		t.Fatalf("PublishStart lance pendant l'attente du PublishStop: %d", got)
	}
	if s := m.Snapshot(); s.PublishStatus != "Demarrage..." {
		t.Fatalf("statut pendant l'attente = %q", s.PublishStatus)
	}
	m.StopPublish()
	waitPublishLifecycle(t, 3*time.Second, func() bool { return !publishStarting(m) }, "demarrage en attente non libere")
	if s := m.Snapshot(); s.PublishActive || s.PublishStatus != "" {
		t.Fatalf("etat apres annulation en attente = %+v", s)
	}
	if got := startCalls.Load(); got != 1 {
		t.Fatalf("PublishStart lance apres annulation en attente: %d", got)
	}
	releaseFn()
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.pubStopDone == nil
	}, "arret asynchrone precedent non termine")
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		return m.Snapshot().PublishActive && startCalls.Load() == 2
	}, "demarrage apres arret non actif")
	m.StopPublish()
	waitPublishLifecycle(t, 3*time.Second, func() bool { return stopCalls.Load() == 2 }, "second PublishStop absent")
}

func TestStartPublishWaitsForPendingHostStop(t *testing.T) {
	stopEntered := make(chan struct{})
	stopRelease := make(chan struct{})
	var releaseOnce sync.Once
	var stopReleased atomic.Bool
	releaseFn := func() {
		releaseOnce.Do(func() {
			stopReleased.Store(true)
			close(stopRelease)
		})
	}
	t.Cleanup(releaseFn)
	var startCalls, stopCalls atomic.Int32
	var startedBeforeRelease atomic.Bool
	host := &testHost{
		publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
			if startCalls.Add(1) > 1 && !stopReleased.Load() {
				startedBeforeRelease.Store(true)
			}
			return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
		},
		publishStopFn: func() error {
			if stopCalls.Add(1) == 1 {
				close(stopEntered)
				<-stopRelease
			}
			return nil
		},
	}
	m := newPublishLifecycleManager(t, host)
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
	waitPublishLifecycle(t, 3*time.Second, func() bool { return m.Snapshot().PublishActive }, "premiere publication non active")
	m.StopPublish()
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		select {
		case <-stopEntered:
			return true
		default:
			return false
		}
	}, "PublishStop asynchrone non demarre")
	m.StartPublish(PublishOptions{Source: CaptureSource{Kind: "test"}, VideoCodec: "vp8"})
	time.Sleep(150 * time.Millisecond)
	if got := startCalls.Load(); got != 1 {
		t.Fatalf("PublishStart lance avant la fin du PublishStop precedent: %d", got)
	}
	releaseFn()
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		s := m.Snapshot()
		return s.PublishActive && startCalls.Load() == 2
	}, "second demarrage non actif apres PublishStop")
	if startedBeforeRelease.Load() {
		t.Fatal("PublishStart appele avant la fin du PublishStop asynchrone")
	}
	m.StopPublish()
	waitPublishLifecycle(t, 3*time.Second, func() bool { return stopCalls.Load() == 2 }, "PublishStop final absent")
}
