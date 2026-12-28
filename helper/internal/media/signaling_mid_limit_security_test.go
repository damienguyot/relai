package media

import (
	"strings"
	"testing"

	"github.com/honeybbq/teamspeak-go/stream"
)

func TestSignalingCandidateSDPMidIsBounded(t *testing.T) {
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	p := newTestPubSession(t, "vp8")
	m.mu.Lock()
	m.pub = p
	m.mu.Unlock()

	bigMid := strings.Repeat("M", 60<<10)
	cand := stream.IceCandidate{
		Candidate: "candidate:1 1 UDP 1 192.0.2.1 10000 typ host",
		SDPMid:    &bigMid,
	}
	if validSignalingCandidate(cand) {
		t.Fatal("candidat avec sdpMid hors borne accepte")
	}

	m.OnPublishCandidate("c7", cand)
	m.mu.Lock()
	early := len(m.earlyCands["c7"])
	m.mu.Unlock()
	if early != 0 {
		t.Fatalf("candidat a sdpMid geant conserve dans earlyCands: %d", early)
	}

	m.OnViewCandidate("st-view", cand)
	m.mu.Lock()
	pending := len(m.pendingCands["st-view"])
	m.mu.Unlock()
	if pending != 0 {
		t.Fatalf("candidat a sdpMid geant conserve dans pendingCands: %d", pending)
	}
}
