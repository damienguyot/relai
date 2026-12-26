package media

import (
	"testing"

	"github.com/honeybbq/teamspeak-go/stream"
)

func TestResetClearsAllSessionStateIncludingEarlySignals(t *testing.T) {
	frames := 0
	m := New(Options{Logger: discardLogger(), NoNetwork: true, OnFrame: func() { frames++ }})
	t.Cleanup(m.Close)
	v := newTestViewSession("v")
	p := newTestPubSession(t, "vp8")
	m.mu.Lock()
	m.view = v
	m.viewID = "v"
	m.viewName = "Flux"
	m.viewStatus = "Lecture"
	m.pendingCands["v"] = []stream.IceCandidate{{Candidate: "cand"}}
	m.pub = p
	m.pubActive = true
	m.pubPaused.Store(true)
	m.pubStartedAt = 1234567890
	m.pubStatus = "En direct"
	m.pubOpts = PublishOptions{Name: "Mon flux"}
	m.earlyAnswers["c7"] = "v=0"
	m.earlyCands["c7"] = []stream.IceCandidate{{Candidate: "early"}}
	m.mu.Unlock()
	m.frameMu.Lock()
	m.frame = &Frame{W: 1, H: 1, Pix: []byte{1, 2, 3, 4}}
	m.frameMu.Unlock()

	m.Reset()

	s := m.Snapshot()
	if s.PublishActive || s.PublishPaused || s.PublishStartedAt != 0 || s.PublishStatus != "" || s.PublishName != "" ||
		s.ViewID != "" || s.ViewName != "" || s.ViewStatus != "" {
		t.Fatalf("snapshot apres Reset = %+v", s)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.view != nil || m.pub != nil || len(m.pendingCands) != 0 ||
		len(m.earlyAnswers) != 0 || len(m.earlyCands) != 0 {
		t.Fatalf("etat residuel apres Reset: view=%v pub=%v pending=%d earlyAnswers=%d earlyCands=%d",
			m.view, m.pub, len(m.pendingCands), len(m.earlyAnswers), len(m.earlyCands))
	}
	if m.frame != nil {
		t.Fatal("frame non effacee par Reset")
	}
	if frames != 0 {
		t.Fatalf("Reset ne doit pas notifier OnFrame: %d", frames)
	}
}

func TestStopPublishAndPublishEndedClearDerivedState(t *testing.T) {
	changes := 0
	m := New(Options{Logger: discardLogger(), NoNetwork: true, OnChange: func() { changes++ }})
	t.Cleanup(m.Close)
	m.mu.Lock()
	m.earlyAnswers["c7"] = "v=0"
	m.earlyCands["c7"] = []stream.IceCandidate{{Candidate: "c"}}
	m.pubStatus = "Echec : test"
	m.mu.Unlock()
	before := changes
	m.StopPublish()
	if changes <= before {
		t.Fatal("StopPublish doit notifier apres nettoyage d'un statut d'erreur")
	}
	if s := m.Snapshot(); s.PublishStatus != "" {
		t.Fatalf("statut apres StopPublish = %q", s.PublishStatus)
	}
	m.mu.Lock()
	if len(m.earlyAnswers) != 0 || len(m.earlyCands) != 0 {
		t.Fatalf("signaux precoces conserves apres StopPublish: %d/%d", len(m.earlyAnswers), len(m.earlyCands))
	}
	m.earlyAnswers["c9"] = "v=0"
	m.pubStatus = "Echec : autre"
	m.mu.Unlock()
	m.OnPublishEnded()
	if s := m.Snapshot(); s.PublishStatus != "" {
		t.Fatalf("statut apres OnPublishEnded = %q", s.PublishStatus)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.earlyAnswers) != 0 || len(m.earlyCands) != 0 {
		t.Fatalf("signaux precoces conserves apres OnPublishEnded: %d/%d", len(m.earlyAnswers), len(m.earlyCands))
	}
}
