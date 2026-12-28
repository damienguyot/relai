package media

import "github.com/honeybbq/teamspeak-go/stream"

// Bornes des files de signalisation WebRTC alimentees par un pair distant.
// Le serveur TS6 relaie la signalisation sans controler son volume : sans ces
// bornes, un client ou un editeur malveillant peut faire croitre la memoire du
// processus TS3 sans limite (candidats ICE avant reponse, offres precoces).
const (
	maxSignalingPeers         = 64
	maxPendingIceCandidates   = 32
	maxAcceptedIceCandidates  = 64
	maxPendingViewStreams     = 4
	maxSignalingSDPBytes      = 16 << 10
	maxSignalingCandidateSize = 2048
	maxSignalingMidBytes      = 256
)

func validSignalingCandidate(c stream.IceCandidate) bool {
	if len(c.Candidate) == 0 || len(c.Candidate) > maxSignalingCandidateSize {
		return false
	}
	if c.SDPMid != nil && len(*c.SDPMid) > maxSignalingMidBytes {
		return false
	}
	return true
}

// storeEarlyAnswerLocked enregistre une reponse SDP precoce sans depasser les
// bornes globales de pairs ni la taille maximale d'un SDP. m.mu est tenu.
func (m *Manager) storeEarlyAnswerLocked(peerID, sdp string) {
	if sdp == "" || len(sdp) > maxSignalingSDPBytes {
		return
	}
	if _, exists := m.earlyAnswers[peerID]; !exists && len(m.earlyAnswers) >= maxSignalingPeers {
		return
	}
	m.earlyAnswers[peerID] = sdp
}

// appendEarlyCandidateLocked enregistre un candidat ICE precoce dans les
// bornes par pair et globales. m.mu est tenu.
func (m *Manager) appendEarlyCandidateLocked(peerID string, c stream.IceCandidate) {
	if !validSignalingCandidate(c) {
		return
	}
	_, exists := m.earlyCands[peerID]
	if !exists && len(m.earlyCands) >= maxSignalingPeers {
		return
	}
	if len(m.earlyCands[peerID]) >= maxPendingIceCandidates {
		return
	}
	m.earlyCands[peerID] = append(m.earlyCands[peerID], c)
}

// appendPendingViewCandidateLocked met en attente un candidat recu avant la
// creation de la session de visionnage, dans les bornes fixees. m.mu est tenu.
func (m *Manager) appendPendingViewCandidateLocked(id string, c stream.IceCandidate) {
	if !validSignalingCandidate(c) {
		return
	}
	_, exists := m.pendingCands[id]
	if !exists && len(m.pendingCands) >= maxPendingViewStreams {
		return
	}
	if len(m.pendingCands[id]) >= maxPendingIceCandidates {
		return
	}
	m.pendingCands[id] = append(m.pendingCands[id], c)
}
