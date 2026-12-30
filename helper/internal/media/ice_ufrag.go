package media

import (
	"fmt"
	"slices"
	"strings"

	"github.com/honeybbq/teamspeak-go/stream"
	"github.com/pion/webrtc/v4"
)

// p2pConnectionErrorStatus est le libelle affiche dans le lecteur quand la
// connexion P2P ne peut pas aboutir.
const p2pConnectionErrorStatus = "Erreur : impossible d'établir une connexion P2P :("

func p2pErrorStatus(err error) string {
	return p2pConnectionErrorStatus + " (err: " + err.Error() + ")"
}

// iceUfragMismatchError signale un candidat dont l'extension ufrag n'appartient
// pas au SDP distant actif. Pion rejetterait sinon le candidat avec un message
// generique.
type iceUfragMismatchError struct {
	CandidateUfrag string
	RemoteUfrags   []string
}

func (e *iceUfragMismatchError) Error() string {
	active := "aucun"
	if len(e.RemoteUfrags) > 0 {
		active = strings.Join(e.RemoteUfrags, ", ")
	}
	return fmt.Sprintf(
		"candidat ICE ignore : ufrag %s absent du SDP distant actif (ufrag actifs : %s) ; candidat d'une session precedente ou renégociation en cours",
		e.CandidateUfrag, active)
}

// candidateUfrag extrait l'extension ufrag d'un candidat ICE SDP.
func candidateUfrag(candidate string) string {
	fields := strings.Fields(strings.TrimPrefix(candidate, "candidate:"))
	for i := 0; i+1 < len(fields); i++ {
		if fields[i] == "ufrag" {
			return fields[i+1]
		}
	}
	return ""
}

// sdpUfrags retourne les ice-ufrag presents dans un SDP (session et sections
// media), dans l'ordre d'apparition et sans doublon.
func sdpUfrags(sdp string) []string {
	var ufrags []string
	for _, line := range strings.Split(sdp, "\n") {
		line = strings.TrimSuffix(line, "\r")
		value, ok := strings.CutPrefix(line, "a=ice-ufrag:")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if value != "" && !slices.Contains(ufrags, value) {
			ufrags = append(ufrags, value)
		}
	}
	return ufrags
}

// staleIceCandidateError verifie le candidat avant de le confier a Pion.
// Il retourne une erreur explicite si son ufrag ne correspond a aucun ufrag du
// SDP distant actif.
func staleIceCandidateError(pc *webrtc.PeerConnection, candidate string) error {
	if pc == nil {
		return nil
	}
	ufrag := candidateUfrag(candidate)
	if ufrag == "" {
		return nil
	}
	remote := pc.RemoteDescription()
	if remote == nil {
		return nil
	}
	active := sdpUfrags(remote.SDP)
	if slices.Contains(active, ufrag) {
		return nil
	}
	return &iceUfragMismatchError{CandidateUfrag: ufrag, RemoteUfrags: active}
}

func addIce(pc *webrtc.PeerConnection, c stream.IceCandidate) error {
	if pc == nil {
		return nil
	}
	if err := staleIceCandidateError(pc, c.Candidate); err != nil {
		return err
	}
	return pc.AddICECandidate(streamToPion(c))
}

func addIceInit(pc *webrtc.PeerConnection, c webrtc.ICECandidateInit) error {
	if pc == nil {
		return nil
	}
	if err := staleIceCandidateError(pc, c.Candidate); err != nil {
		return err
	}
	return pc.AddICECandidate(c)
}
