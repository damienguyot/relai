package media

import (
	"fmt"
	"strings"
	"testing"

	"github.com/honeybbq/teamspeak-go/stream"
)

const maxTestSignalingPeers = 64
const maxTestSignalingCandidates = 64

func TestPublishSignalingMemoryIsBounded(t *testing.T) {
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	p := newTestPubSession(t, "vp8")
	m.mu.Lock()
	m.pub = p
	m.mu.Unlock()

	for i := range 1000 {
		peerID := fmt.Sprintf("ghost-%d", i)
		m.OnPublishAnswer(peerID, "v=0\r\n"+strings.Repeat("a", 32))
	}
	m.mu.Lock()
	earlyAnswers := len(m.earlyAnswers)
	m.mu.Unlock()
	if earlyAnswers > maxTestSignalingPeers {
		t.Fatalf("earlyAnswers non borne: %d > %d", earlyAnswers, maxTestSignalingPeers)
	}

	for i := range 1000 {
		m.OnPublishCandidate("ghost-same", stream.IceCandidate{Candidate: fmt.Sprintf("candidate:%d 1 UDP 1 192.0.2.1 %d typ host", i, 10000+i)})
	}
	m.mu.Lock()
	samePeerCandidates := len(m.earlyCands["ghost-same"])
	m.mu.Unlock()
	if samePeerCandidates > maxTestSignalingCandidates {
		t.Fatalf("earlyCands par pair non borne: %d > %d", samePeerCandidates, maxTestSignalingCandidates)
	}

	for i := range 1000 {
		m.OnPublishCandidate(fmt.Sprintf("ghost-many-%d", i), stream.IceCandidate{Candidate: "candidate:1 1 UDP 1 192.0.2.1 10000 typ host"})
	}
	m.mu.Lock()
	earlyCandPeers := len(m.earlyCands)
	m.mu.Unlock()
	if earlyCandPeers > maxTestSignalingPeers {
		t.Fatalf("earlyCands pairs non bornes: %d > %d", earlyCandPeers, maxTestSignalingPeers)
	}

	peer := &pubPeer{peerID: "c7"}
	p.mu.Lock()
	p.peers["c7"] = peer
	p.mu.Unlock()
	for i := range 1000 {
		m.OnPublishCandidate("c7", stream.IceCandidate{Candidate: fmt.Sprintf("candidate:%d 1 UDP 1 192.0.2.1 %d typ host", i, 20000+i)})
	}
	peer.mu.Lock()
	remoteQ := len(peer.remoteQ)
	peer.mu.Unlock()
	if remoteQ > maxTestSignalingCandidates {
		t.Fatalf("remoteQ non borne: %d > %d", remoteQ, maxTestSignalingCandidates)
	}
}

func TestViewSignalingMemoryIsBounded(t *testing.T) {
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	for i := range 1000 {
		m.OnViewCandidate("st-view", stream.IceCandidate{Candidate: fmt.Sprintf("candidate:%d 1 UDP 1 192.0.2.1 %d typ host", i, 30000+i)})
	}
	m.mu.Lock()
	pending := len(m.pendingCands["st-view"])
	m.mu.Unlock()
	if pending > maxTestSignalingCandidates {
		t.Fatalf("pendingCands non borne: %d > %d", pending, maxTestSignalingCandidates)
	}

	pc, err := m.newViewPC()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pc.Close() }()
	s := newTestViewSession("st-view")
	s.pc = pc
	s.remote = true
	for i := range 1000 {
		m.addViewCandidate(s, stream.IceCandidate{Candidate: fmt.Sprintf("candidate:%d 1 UDP 1 192.0.2.1 %d typ host", i, 40000+i)})
	}
	s.mu.Lock()
	remoteCount := s.remoteCandidates
	pendingCount := len(s.pending)
	s.mu.Unlock()
	if remoteCount > maxTestSignalingCandidates {
		t.Fatalf("candidats distants de vue non bornes: %d > %d", remoteCount, maxTestSignalingCandidates)
	}
	if pendingCount > maxTestSignalingCandidates {
		t.Fatalf("pending de vue non borne: %d > %d", pendingCount, maxTestSignalingCandidates)
	}
}
