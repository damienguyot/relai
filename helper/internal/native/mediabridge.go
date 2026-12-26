package native

import (
	"relai/helper/internal/media"
	"relai/helper/internal/protocol"
)

// mediaHost adapte App au contrat typé media.Host sans exposer les methodes
// de commande TS6 sur l'API publique de App.
type mediaHost struct{ app *App }

func (h mediaHost) PublishStart(p protocol.PublishPayload) (protocol.PublishData, error) {
	return h.app.callPublishStart(p)
}

func (h mediaHost) PublishStop() error { return h.app.callPublishStop() }

func (h mediaHost) AcceptRequest(p protocol.AcceptPayload) (protocol.AcceptData, error) {
	return h.app.callAccept(p)
}

func (h mediaHost) DenyRequest(p protocol.DenyPayload) error { return h.app.callDeny(p) }

func (h mediaHost) PublishCandidate(p protocol.PeerCandidatePayload) error {
	return h.app.callPublishCandidate(p)
}

func (h mediaHost) Watch(p protocol.WatchPayload) (protocol.WatchData, error) {
	return h.app.callWatch(p)
}

func (h mediaHost) Answer(p protocol.AnswerPayload) error { return h.app.callAnswer(p) }

func (h mediaHost) ViewCandidate(p protocol.CandidatePayload) error {
	return h.app.callViewCandidate(p)
}

func (h mediaHost) Leave(p protocol.IDPayload) error { return h.app.callLeave(p) }

var _ media.Host = mediaHost{}
