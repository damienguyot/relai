package media

import (
	"errors"
	"strings"
	"time"

	"github.com/honeybbq/teamspeak-go/stream"
	"github.com/pion/webrtc/v4"

	"relai/helper/internal/protocol"
)

func (m *Manager) AcceptRequest(req protocol.JoinRequest) {
	m.mu.Lock()
	p := m.pub
	m.mu.Unlock()
	if p == nil {
		go func() {
			_ = m.opt.Host.DenyRequest(protocol.DenyPayload{RequestID: req.RequestID, Reason: "Partage inactif"})
		}()
		return
	}
	go m.acceptRequest(p, req)
}

var peerGatherTimeout = 2 * time.Second

func (m *Manager) acceptRequest(p *pubSession, req protocol.JoinRequest) {
	pc, err := m.newPublishPC(p.codec)
	if err != nil {
		_ = m.opt.Host.DenyRequest(protocol.DenyPayload{RequestID: req.RequestID, Reason: "Erreur interne"})
		return
	}
	peer := &pubPeer{requestID: req.RequestID, pc: pc}
	p.mu.Lock()
	p.pending[req.RequestID] = peer
	p.mu.Unlock()
	fail := func(err error) {
		p.mu.Lock()
		delete(p.pending, req.RequestID)
		p.mu.Unlock()
		_ = pc.Close()
		m.logger.Warn("acceptation", "err", err)
		_ = m.opt.Host.DenyRequest(protocol.DenyPayload{RequestID: req.RequestID, Reason: "Erreur interne"})
	}
	vsender, err := addSendOnlyTrack(pc, p.videoTrack)
	if err != nil {
		fail(err)
		return
	}
	go drainRTCP(vsender)
	asender, err := addSendOnlyTrack(pc, p.audioTrack)
	if err != nil {
		fail(err)
		return
	}
	go drainRTCP(asender)
	pc.OnICEConnectionStateChange(func(st webrtc.ICEConnectionState) {
		m.logger.Info("partage peer ice", "req", req.RequestID, "state", st.String())
	})
	pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		m.onPublishPeerConnectionState(req.RequestID, st)
	})
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		ci := pionToStream(c.ToJSON())
		peer.mu.Lock()
		pid := peer.peerID
		if pid == "" {
			peer.localQ = append(peer.localQ, ci)
			peer.mu.Unlock()
			return
		}
		peer.mu.Unlock()
		go func() {
			_ = m.opt.Host.PublishCandidate(protocol.PeerCandidatePayload{PeerID: pid, Candidate: toProtoCandidate(ci)})
		}()
	})
	offer, err := pc.CreateOffer(&webrtc.OfferOptions{OfferAnswerOptions: webrtc.OfferAnswerOptions{ICETricklingSupported: true}})
	if err != nil {
		fail(err)
		return
	}
	gatherDone := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(offer); err != nil {
		fail(err)
		return
	}
	select {
	case <-gatherDone:
	case <-time.After(peerGatherTimeout):
		m.logger.Warn("partage gather ICE incomplet")
	}
	offerSDP := pc.LocalDescription().SDP
	m.logger.Info("partage offer", "codec", p.codec, "encodeur", p.encoder.Encoder, "materiel", p.encoder.Hardware, "candidats_inline", strings.Contains(offerSDP, "a=candidate:"), "cryptex", strings.Contains(offerSDP, "a=cryptex"))
	ad, err := m.opt.Host.AcceptRequest(protocol.AcceptPayload{
		RequestID: req.RequestID, Offer: offerSDP, Message: "",
	})
	if err != nil {
		p.mu.Lock()
		delete(p.pending, req.RequestID)
		p.mu.Unlock()
		_ = pc.Close()
		m.logger.Warn("acceptRequest", "err", err)
		return
	}
	if ad.PeerID == "" {
		fail(errors.New("reponse du helper invalide"))
		return
	}
	peer.mu.Lock()
	peer.peerID = ad.PeerID
	queued := peer.localQ
	peer.localQ = nil
	peer.mu.Unlock()
	p.mu.Lock()
	delete(p.pending, req.RequestID)
	p.peers[ad.PeerID] = peer
	p.mu.Unlock()
	for _, c := range queued {
		_ = m.opt.Host.PublishCandidate(protocol.PeerCandidatePayload{PeerID: ad.PeerID, Candidate: toProtoCandidate(c)})
	}
}

func drainRTCP(sender *webrtc.RTPSender) {
	buf := make([]byte, 1500)
	for {
		if _, _, err := sender.Read(buf); err != nil {
			return
		}
	}
}

// onPublishPeerConnectionState notifie l'UI quand la connexion WebRTC d'un
// spectateur est etablie : le pair est deja dans la liste publiee par l'hote
// depuis l'acceptation, mais aucun etat n'etait pousse a ce moment la.
func (m *Manager) onPublishPeerConnectionState(reqID string, st webrtc.PeerConnectionState) {
	m.logger.Info("partage peer pc", "req", reqID, "state", st.String())
	if st == webrtc.PeerConnectionStateConnected {
		m.onChange()
	}
}

// addSendOnlyTrack ajoute une piste en a=sendonly. Le client TS6 officiel
// refuse une offre dont les sections media sont sendrecv (il attend sendonly
// ou inactive de la part du diffuseur).
func addSendOnlyTrack(pc *webrtc.PeerConnection, track webrtc.TrackLocal) (*webrtc.RTPSender, error) {
	tr, err := pc.AddTransceiverFromTrack(track, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionSendonly})
	if err != nil {
		return nil, err
	}
	return tr.Sender(), nil
}

func (m *Manager) findPubPeer(peerID string) *pubPeer {
	m.mu.Lock()
	p := m.pub
	m.mu.Unlock()
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.peers[peerID]
}

func (m *Manager) OnPublishAnswer(peerID, sdp string) {
	if sdp == "" || len(sdp) > maxSignalingSDPBytes {
		m.logger.Warn("partage answer ignoree", "peer", peerID, "len", len(sdp))
		return
	}
	m.logger.Info("partage answer recu", "peer", peerID, "len", len(sdp))
	peer := m.findPubPeer(peerID)
	if peer == nil {
		m.mu.Lock()
		if m.pub != nil {
			m.storeEarlyAnswerLocked(peerID, sdp)
		}
		m.mu.Unlock()
		return
	}
	peer.mu.Lock()
	if peer.answerPending || peer.remoteSet {
		peer.mu.Unlock()
		return
	}
	peer.answerPending = true
	pc := peer.pc
	peer.mu.Unlock()
	if pc == nil {
		peer.mu.Lock()
		peer.answerPending = false
		peer.mu.Unlock()
		return
	}
	go func() {
		if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: sdp}); err != nil {
			peer.mu.Lock()
			peer.answerPending = false
			peer.mu.Unlock()
			m.logger.Warn("reponse SDP editeur", "err", err)
			return
		}
		m.logger.Info("partage answer applique", "peer", peerID, "candidats_inline", strings.Contains(sdp, "a=candidate:"))
		peer.mu.Lock()
		peer.remoteSet = true
		peer.answerPending = false
		q := peer.remoteQ
		peer.remoteQ = nil
		peer.mu.Unlock()
		for _, c := range q {
			if err := addIceInit(pc, c); err != nil {
				m.logger.Warn("candidat spectateur ignore", "peer", peerID, "err", err)
			}
		}
	}()
}

func (m *Manager) OnPublishCandidate(peerID string, c stream.IceCandidate) {
	if !validSignalingCandidate(c) {
		return
	}
	m.logger.Info("partage candidat distant", "peer", peerID, "cand", c.Candidate)
	peer := m.findPubPeer(peerID)
	if peer == nil {
		m.mu.Lock()
		if m.pub != nil {
			m.appendEarlyCandidateLocked(peerID, c)
		}
		m.mu.Unlock()
		return
	}
	peer.mu.Lock()
	if !peer.remoteSet {
		if len(peer.remoteQ) < maxPendingIceCandidates && peer.candidateCount < maxAcceptedIceCandidates && validSignalingCandidate(c) {
			peer.candidateCount++
			peer.remoteQ = append(peer.remoteQ, streamToPion(c))
		}
		peer.mu.Unlock()
		return
	}
	if peer.candidateCount >= maxAcceptedIceCandidates || !validSignalingCandidate(c) {
		peer.mu.Unlock()
		return
	}
	peer.candidateCount++
	pc := peer.pc
	peer.mu.Unlock()
	if err := addIce(pc, c); err != nil {
		m.logger.Warn("candidat spectateur ignore", "peer", peerID, "err", err)
	}
}

func (m *Manager) OnPublishViewerClosed(peerID string) {
	m.mu.Lock()
	p := m.pub
	m.mu.Unlock()
	if p == nil {
		return
	}
	p.mu.Lock()
	peer := p.peers[peerID]
	delete(p.peers, peerID)
	p.mu.Unlock()
	if peer != nil && peer.pc != nil {
		_ = peer.pc.Close()
	}
}

// OnPublishEnded est appele quand le serveur annonce la fin du flux.
func (m *Manager) OnPublishEnded() {
	m.mu.Lock()
	p := m.detachPublishLocked()
	m.mu.Unlock()
	if p != nil {
		p.shutdown()
	}
	m.onChange()
}
