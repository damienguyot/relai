package media

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"

	"relai/helper/internal/protocol"
)

func overrideWindowAlive(t *testing.T, fn func(uint64) bool) {
	t.Helper()
	prev := windowAliveHook.Load()
	windowAliveHook.Store(&fn)
	t.Cleanup(func() { windowAliveHook.Store(prev) })
}

func attachTestPublishPeer(t *testing.T, m *Manager, p *pubSession, peerID string) *webrtc.PeerConnection {
	t.Helper()
	pc, err := m.newPublishPC(p.codec)
	if err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	p.peers[peerID] = &pubPeer{peerID: peerID, pc: pc}
	p.mu.Unlock()
	return pc
}

func TestWindowCaptureEOFStopsPublishAndClosesPeers(t *testing.T) {
	overrideWindowAlive(t, func(uint64) bool { return true })

	exe := testHelperExe(t)
	readyFile := filepath.Join(t.TempDir(), "ready")
	exitSignal := filepath.Join(t.TempDir(), "exit")
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-ivf-wait-exit")
	t.Setenv("RELAI_TEST_READY_FILE", readyFile)
	t.Setenv("RELAI_TEST_EXIT_SIGNAL", exitSignal)
	var stopCalls atomic.Int32
	host := &testHost{
		publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
			return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
		},
		publishStopFn: func() error {
			stopCalls.Add(1)
			return nil
		},
	}
	m := New(Options{Logger: discardLogger(), NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, exe)
	m.StartPublish(PublishOptions{
		Source:     CaptureSource{Kind: "window", Title: "Fenetre test", HWND: 4242},
		VideoCodec: "vp8", FPS: 30, Bitrate: 100,
	})
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		s := m.Snapshot()
		return s.PublishActive && s.FramesOut > 0
	}, "publication fenetre non active")
	_, statErr := os.Stat(readyFile)
	if statErr != nil {
		t.Fatalf("helper non pret: %v", statErr)
	}
	m.mu.Lock()
	p := m.pub
	m.mu.Unlock()
	pc := attachTestPublishPeer(t, m, p, "c7")

	if err := os.WriteFile(exitSignal, []byte("exit"), 0o600); err != nil {
		t.Fatal(err)
	}
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		return !m.Snapshot().PublishActive && stopCalls.Load() == 1
	}, "arret du partage apres EOF fenetre absent")
	p.mu.Lock()
	peers := len(p.peers) + len(p.pending)
	p.mu.Unlock()
	if peers != 0 {
		t.Fatalf("pairs restants apres fermeture: %d", peers)
	}
	if st := pc.ConnectionState(); st != webrtc.PeerConnectionStateClosed {
		t.Fatalf("PeerConnection non fermee: %s", st)
	}
	if s := m.Snapshot(); s.PublishStatus != "" {
		t.Fatalf("statut residuel apres arret: %q", s.PublishStatus)
	}
}

func TestWindowCaptureClosedWindowStopsPublish(t *testing.T) {
	windowWatchInterval.Store(int64(10 * time.Millisecond))
	t.Cleanup(func() { windowWatchInterval.Store(0) })
	var alive atomic.Bool
	alive.Store(true)
	overrideWindowAlive(t, func(uint64) bool { return alive.Load() })

	exe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-ivf-hold")
	var stopCalls atomic.Int32
	host := &testHost{
		publishStartFn: func(protocol.PublishPayload) (protocol.PublishData, error) {
			return protocol.PublishData{Stream: protocol.Stream{ID: "st-1", Name: "Nom"}}, nil
		},
		publishStopFn: func() error {
			stopCalls.Add(1)
			return nil
		},
	}
	m := New(Options{Logger: discardLogger(), NoNetwork: true, Host: host})
	t.Cleanup(m.Close)
	setManagerFFmpeg(m, exe)
	m.StartPublish(PublishOptions{
		Source:     CaptureSource{Kind: "window", Title: "Fenetre test", HWND: 4242},
		VideoCodec: "vp8", FPS: 30, Bitrate: 100,
	})
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		s := m.Snapshot()
		return s.PublishActive && s.FramesOut > 0
	}, "publication fenetre non active")
	m.mu.Lock()
	p := m.pub
	m.mu.Unlock()
	pc := attachTestPublishPeer(t, m, p, "c7")
	if !m.Snapshot().PublishActive || stopCalls.Load() != 0 {
		t.Fatal("arret premature avant fermeture de la fenetre")
	}
	alive.Store(false)
	waitPublishLifecycle(t, 3*time.Second, func() bool {
		return !m.Snapshot().PublishActive && stopCalls.Load() == 1
	}, "arret du partage apres fermeture fenetre absent")
	p.mu.Lock()
	peers := len(p.peers) + len(p.pending)
	p.mu.Unlock()
	if peers != 0 {
		t.Fatalf("pairs restants apres fermeture fenetre: %d", peers)
	}
	if st := pc.ConnectionState(); st != webrtc.PeerConnectionStateClosed {
		t.Fatalf("PeerConnection non fermee: %s", st)
	}
}
