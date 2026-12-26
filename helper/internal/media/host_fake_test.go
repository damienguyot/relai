package media

import (
	"sync"

	"relai/helper/internal/protocol"
)

// testHost implemente media.Host avec des reponses par defaut reussies et des
// callbacks optionnels par methode. Il remplace les anciens mocks par action
// textuelle dans les tests.
type testHost struct {
	mu      *sync.Mutex
	actions *[]string

	publishStartFn     func(protocol.PublishPayload) (protocol.PublishData, error)
	publishStopFn      func() error
	acceptRequestFn    func(protocol.AcceptPayload) (protocol.AcceptData, error)
	denyRequestFn      func(protocol.DenyPayload) error
	publishCandidateFn func(protocol.PeerCandidatePayload) error
	watchFn            func(protocol.WatchPayload) (protocol.WatchData, error)
	answerFn           func(protocol.AnswerPayload) error
	viewCandidateFn    func(protocol.CandidatePayload) error
	leaveFn            func(protocol.IDPayload) error
}

func (h *testHost) record(action string) {
	if h == nil || h.actions == nil {
		return
	}
	if h.mu != nil {
		h.mu.Lock()
		defer h.mu.Unlock()
	}
	*h.actions = append(*h.actions, action)
}

func (h *testHost) PublishStart(p protocol.PublishPayload) (protocol.PublishData, error) {
	h.record("publishStart")
	if h.publishStartFn != nil {
		return h.publishStartFn(p)
	}
	return protocol.PublishData{}, nil
}

func (h *testHost) PublishStop() error {
	h.record("publishStop")
	if h.publishStopFn != nil {
		return h.publishStopFn()
	}
	return nil
}

func (h *testHost) AcceptRequest(p protocol.AcceptPayload) (protocol.AcceptData, error) {
	h.record("acceptRequest")
	if h.acceptRequestFn != nil {
		return h.acceptRequestFn(p)
	}
	return protocol.AcceptData{PeerID: "c7"}, nil
}

func (h *testHost) DenyRequest(p protocol.DenyPayload) error {
	h.record("denyRequest")
	if h.denyRequestFn != nil {
		return h.denyRequestFn(p)
	}
	return nil
}

func (h *testHost) PublishCandidate(p protocol.PeerCandidatePayload) error {
	h.record("publishCandidate")
	if h.publishCandidateFn != nil {
		return h.publishCandidateFn(p)
	}
	return nil
}

func (h *testHost) Watch(p protocol.WatchPayload) (protocol.WatchData, error) {
	h.record("watch")
	if h.watchFn != nil {
		return h.watchFn(p)
	}
	return protocol.WatchData{}, nil
}

func (h *testHost) Answer(p protocol.AnswerPayload) error {
	h.record("answer")
	if h.answerFn != nil {
		return h.answerFn(p)
	}
	return nil
}

func (h *testHost) ViewCandidate(p protocol.CandidatePayload) error {
	h.record("viewCandidate")
	if h.viewCandidateFn != nil {
		return h.viewCandidateFn(p)
	}
	return nil
}

func (h *testHost) Leave(p protocol.IDPayload) error {
	h.record("leave")
	if h.leaveFn != nil {
		return h.leaveFn(p)
	}
	return nil
}

var _ Host = (*testHost)(nil)
