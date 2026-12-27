package media

import (
	"strings"
	"testing"

	"github.com/honeybbq/teamspeak-go/stream"
)

func TestPublishAnswerRejectsOversizedSDPForAcceptedPeer(t *testing.T) {
	logger, logs := newNoticeLogger()
	m := New(Options{Logger: logger, NoNetwork: true})
	t.Cleanup(m.Close)
	p := newTestPubSession(t, "vp8")
	peer := &pubPeer{peerID: "c7"}
	p.peers["c7"] = peer
	m.mu.Lock()
	m.pub = p
	m.mu.Unlock()

	m.OnPublishAnswer("c7", strings.Repeat("A", maxSignalingSDPBytes+1))
	for {
		select {
		case msg := <-logs:
			if strings.Contains(msg, "partage answer recu") {
				t.Fatalf("reponse SDP hors borne traitee: %q", msg)
			}
		default:
			return
		}
	}
}

func TestOversizedCandidatesAreIgnoredBeforeLogging(t *testing.T) {
	logger, logs := newNoticeLogger()
	m := New(Options{Logger: logger, NoNetwork: true})
	t.Cleanup(m.Close)
	p := newTestPubSession(t, "vp8")
	m.mu.Lock()
	m.pub = p
	m.mu.Unlock()
	big := strings.Repeat("D", maxSignalingCandidateSize+1)

	m.OnPublishCandidate("c7", stream.IceCandidate{Candidate: big})
	m.OnViewCandidate("st-view", stream.IceCandidate{Candidate: big})
	select {
	case msg := <-logs:
		t.Fatalf("candidat hors borne journalise: %q", msg)
	default:
	}
}
