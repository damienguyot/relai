package media

import (
	"errors"

	"relai/helper/internal/protocol"
)

// Host est le contrat typé entre le moteur média et la session TS6 native.
// Les méthodes sont appelées depuis les goroutines média : l'implémentation
// doit être sûre en concurrence, comme l'était le routeur de commandes.
type Host interface {
	PublishStart(protocol.PublishPayload) (protocol.PublishData, error)
	PublishStop() error
	AcceptRequest(protocol.AcceptPayload) (protocol.AcceptData, error)
	DenyRequest(protocol.DenyPayload) error
	PublishCandidate(protocol.PeerCandidatePayload) error
	Watch(protocol.WatchPayload) (protocol.WatchData, error)
	Answer(protocol.AnswerPayload) error
	ViewCandidate(protocol.CandidatePayload) error
	Leave(protocol.IDPayload) error
}

var errNoMediaHost = errors.New("hote media non configure")

type noopHost struct{}

func (noopHost) PublishStart(protocol.PublishPayload) (protocol.PublishData, error) {
	return protocol.PublishData{}, errNoMediaHost
}
func (noopHost) PublishStop() error { return errNoMediaHost }
func (noopHost) AcceptRequest(protocol.AcceptPayload) (protocol.AcceptData, error) {
	return protocol.AcceptData{}, errNoMediaHost
}
func (noopHost) DenyRequest(protocol.DenyPayload) error { return errNoMediaHost }
func (noopHost) PublishCandidate(protocol.PeerCandidatePayload) error {
	return errNoMediaHost
}
func (noopHost) Watch(protocol.WatchPayload) (protocol.WatchData, error) {
	return protocol.WatchData{}, errNoMediaHost
}
func (noopHost) Answer(protocol.AnswerPayload) error           { return errNoMediaHost }
func (noopHost) ViewCandidate(protocol.CandidatePayload) error { return errNoMediaHost }
func (noopHost) Leave(protocol.IDPayload) error                { return errNoMediaHost }

var _ Host = noopHost{}
