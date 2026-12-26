// Package protocol contient les DTO echanges entre native.App, media.Manager
// et les commandes TS6 de streaming (payloads de commandes et resultats).
package protocol

type Stream struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	ClientID      uint16 `json:"clientId"`
	Streamer      string `json:"streamer"`
	Source        int    `json:"source"`
	Bitrate       int    `json:"bitrate"`
	Accessibility int    `json:"accessibility"`
	Transport     int    `json:"transport"`
	ViewerLimit   int    `json:"viewerLimit"`
	Viewers       int    `json:"viewers"`
	Audio         bool   `json:"audio"`
}

type IceCandidate struct {
	Candidate     string  `json:"candidate"`
	SDPMid        *string `json:"sdpMid"`
	SDPMLineIndex *uint16 `json:"sdpMLineIndex"`
}

// ---- Payloads de commandes ----

type WatchPayload struct {
	ID      string `json:"id"`
	Message string `json:"message,omitempty"`
}

type IDPayload struct {
	ID string `json:"id"`
}

type AnswerPayload struct {
	ID  string `json:"id"`
	SDP string `json:"sdp"`
}

type CandidatePayload struct {
	ID        string       `json:"id"`
	Candidate IceCandidate `json:"candidate"`
}

// PublishSource est le type de source d'un partage tel qu'echange entre le
// moteur media et la session native (champ type= de setupstream cote TS6).
type PublishSource string

const (
	PublishSourceScreen PublishSource = "screen"
	PublishSourceWindow PublishSource = "window"
	PublishSourceCamera PublishSource = "camera"
)

// RelaiType retourne la valeur du parametre type= de la commande setupstream.
// Toute valeur inconnue retombe sur l'ecran (2).
func (s PublishSource) RelaiType() int {
	switch s {
	case PublishSourceWindow:
		return 3
	case PublishSourceCamera:
		return 1
	default:
		return 2
	}
}

type PublishPayload struct {
	Name          string        `json:"name"`
	Source        PublishSource `json:"source"`
	Bitrate       int           `json:"bitrate"`
	Accessibility int           `json:"accessibility"`
	ViewerLimit   int           `json:"viewerLimit"`
	Audio         bool          `json:"audio"`
}

// UpdatePublishPayload modifie a la volee les parametres du stream publie.
type UpdatePublishPayload struct {
	Name          string `json:"name"`
	Accessibility int    `json:"accessibility"`
	ViewerLimit   int    `json:"viewerLimit"`
	Bitrate       int    `json:"bitrate"`
	FPS           int    `json:"fps"`
	Resolution    string `json:"resolution"`
	Debug         *bool  `json:"debug,omitempty"`
}

type AcceptPayload struct {
	RequestID string `json:"requestId"`
	Offer     string `json:"offer"`
	Message   string `json:"message,omitempty"`
}

type DenyPayload struct {
	RequestID string `json:"requestId"`
	Reason    string `json:"reason,omitempty"`
}

type PeerCandidatePayload struct {
	PeerID    string       `json:"peerId"`
	Candidate IceCandidate `json:"candidate"`
}

// ---- Donnees de notifications ----

type Viewer struct {
	ClientID uint16 `json:"clientId"`
	Nickname string `json:"nickname"`
	UID      string `json:"uid"`
}

type JoinRequest struct {
	RequestID string `json:"requestId"`
	StreamID  string `json:"streamId"`
	Viewer    Viewer `json:"viewer"`
	Message   string `json:"message,omitempty"`
}

// ---- Resultats de commandes ----

type WatchData struct {
	ID     string `json:"id"`
	Offer  string `json:"offer"`
	Stream Stream `json:"stream"`
}

type PublishData struct {
	Stream Stream `json:"stream"`
}

type AcceptData struct {
	PeerID string `json:"peerId"`
	Viewer Viewer `json:"viewer"`
}
