package media

import (
	"errors"
	"testing"

	"relai/helper/internal/protocol"
)

func TestNoopHostReturnsNotConfigured(t *testing.T) {
	var h Host = noopHost{}
	if _, err := h.PublishStart(protocol.PublishPayload{}); !errors.Is(err, errNoMediaHost) {
		t.Fatalf("PublishStart err = %v", err)
	}
	if err := h.PublishStop(); !errors.Is(err, errNoMediaHost) {
		t.Fatalf("PublishStop err = %v", err)
	}
	if _, err := h.AcceptRequest(protocol.AcceptPayload{}); !errors.Is(err, errNoMediaHost) {
		t.Fatalf("AcceptRequest err = %v", err)
	}
	if err := h.DenyRequest(protocol.DenyPayload{}); !errors.Is(err, errNoMediaHost) {
		t.Fatalf("DenyRequest err = %v", err)
	}
	if err := h.PublishCandidate(protocol.PeerCandidatePayload{}); !errors.Is(err, errNoMediaHost) {
		t.Fatalf("PublishCandidate err = %v", err)
	}
	if _, err := h.Watch(protocol.WatchPayload{}); !errors.Is(err, errNoMediaHost) {
		t.Fatalf("Watch err = %v", err)
	}
	if err := h.Answer(protocol.AnswerPayload{}); !errors.Is(err, errNoMediaHost) {
		t.Fatalf("Answer err = %v", err)
	}
	if err := h.ViewCandidate(protocol.CandidatePayload{}); !errors.Is(err, errNoMediaHost) {
		t.Fatalf("ViewCandidate err = %v", err)
	}
	if err := h.Leave(protocol.IDPayload{}); !errors.Is(err, errNoMediaHost) {
		t.Fatalf("Leave err = %v", err)
	}
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	t.Cleanup(m.Close)
	if _, ok := m.opt.Host.(noopHost); !ok {
		t.Fatalf("New sans Host doit installer noopHost, got %T", m.opt.Host)
	}
}
