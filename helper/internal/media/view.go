package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/honeybbq/teamspeak-go/stream"
	"github.com/pion/webrtc/v4"

	"relai/helper/internal/protocol"
)

// ---------- Visionnage ----------

type viewSession struct {
	id      string
	name    string
	pc      *webrtc.PeerConnection
	ctx     context.Context
	cancel  context.CancelFunc
	pending []stream.IceCandidate
	remote  bool
	closed  atomic.Bool

	answerSent   bool
	localPending []stream.IceCandidate

	mu      sync.Mutex
	videoIn io.WriteCloser
	vproc   *childProc
	audio   *audioPlayback
	metrics *viewMetrics

	videoTracks      int
	audioTracks      int
	remoteCandidates int
}

// admitTrack limite le nombre de decodeurs distants lances pour un visionnage :
// un editeur malveillant peut offrir plusieurs pistes video/audio dans son SDP
// et faire demarrer un processus ffmpeg par piste.
func (s *viewSession) admitTrack(mime string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch mime {
	case webrtc.MimeTypeH264, webrtc.MimeTypeVP8, webrtc.MimeTypeVP9, webrtc.MimeTypeAV1:
		if s.videoTracks >= 1 {
			return false
		}
		s.videoTracks++
		return true
	case webrtc.MimeTypeOpus:
		if s.audioTracks >= 1 {
			return false
		}
		s.audioTracks++
		return true
	default:
		return false
	}
}

// Watch demande a regarder un flux. Asynchrone : l'etat est dans Snapshot().
func (m *Manager) Watch(id, name string) {
	if m.ffmpegPath() == "" {
		m.setViewError(id, errors.New("ffmpeg.exe introuvable"))
		return
	}
	m.mu.Lock()
	old := m.view
	m.view = nil
	m.viewID = id
	m.viewName = name
	m.viewStatus = "Demande envoyee..."
	m.viewGen++
	gen := m.viewGen
	m.viewOfferPending = false
	m.mu.Unlock()
	m.clearFrame(false)
	if old != nil {
		go m.closeViewSession(old, true)
	}
	m.onChange()
	go m.runWatch(id, name, gen)
}

func (m *Manager) setViewError(id string, err error) {
	m.mu.Lock()
	if m.viewID == id {
		m.viewStatus = "Erreur : " + errString(err)
	}
	m.mu.Unlock()
	m.logger.Warn("visionnage", "err", err)
	m.onChange()
}

func (m *Manager) runWatch(id, name string, gen uint64) {
	wd, err := m.opt.Host.Watch(protocol.WatchPayload{ID: id, Message: ""})
	if err != nil {
		m.setViewError(id, err)
		return
	}
	if wd.Stream.Name != "" {
		name = wd.Stream.Name
	}
	sess, err := m.startView(id, name, wd.Offer)
	if err != nil {
		m.setViewError(id, err)
		return
	}
	m.mu.Lock()
	if m.viewGen != gen || m.viewID != id {
		m.mu.Unlock()
		m.closeViewSession(sess, true)
		return
	}
	previous := m.view
	pending := m.attachViewLocked(sess, name, "Connexion...")
	m.mu.Unlock()
	if previous != nil && previous != sess {
		go m.closeViewSession(previous, true)
	}
	for _, c := range pending {
		m.addViewCandidate(sess, c)
	}
	m.onChange()
}

var viewAnswerGatherTimeout = 2 * time.Second

func (m *Manager) startView(id, name, offer string) (*viewSession, error) {
	if len(offer) > maxSignalingSDPBytes {
		return nil, fmt.Errorf("offre SDP initiale trop grande (%d octets)", len(offer))
	}
	if err := validateViewOfferSDP(offer); err != nil {
		return nil, err
	}
	pc, err := m.newViewPC()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(m.ctx)
	s := &viewSession{id: id, name: name, pc: pc, ctx: ctx, cancel: cancel, metrics: newViewMetrics()}
	go m.logViewStartup(s)
	pc.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		ci := pionToStream(c.ToJSON())
		m.logger.Info("vue candidat local", "id", id, "cand", ci.Candidate)
		// Un candidat qui devance la reponse SDP est ignore par l'editeur :
		// on le met en attente, il part apres l'envoi de la reponse.
		s.mu.Lock()
		if !s.answerSent {
			if len(s.localPending) < maxPendingIceCandidates {
				s.localPending = append(s.localPending, ci)
			}
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
		m.sendViewCandidate(s, ci)
	})
	pc.OnICEConnectionStateChange(func(st webrtc.ICEConnectionState) {
		m.logger.Info("vue etat ice", "id", id, "state", st.String())
	})
	pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		m.logger.Info("vue etat pc", "id", id, "state", st.String())
		m.mu.Lock()
		if m.view == s {
			switch st {
			case webrtc.PeerConnectionStateConnected:
				if m.viewStatus != "Lecture" {
					m.viewStatus = "Lecture"
					m.mu.Unlock()
					m.onChange()
					return
				}
			case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateDisconnected:
				m.viewStatus = "Connexion perdue"
			}
		}
		m.mu.Unlock()
	})
	pc.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		go m.handleViewTrack(s, track)
	})
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		cancel()
		_ = pc.Close()
		return nil, fmt.Errorf("offre SDP refusee: %w", err)
	}
	m.logger.Info("vue offre appliquee", "id", id, "len", len(offer))
	s.remote = true
	s.mu.Lock()
	earlyCands := s.pending
	s.pending = nil
	s.mu.Unlock()
	for _, c := range earlyCands {
		m.addViewCandidate(s, c)
	}
	answer, err := pc.CreateAnswer(&webrtc.AnswerOptions{OfferAnswerOptions: webrtc.OfferAnswerOptions{ICETricklingSupported: true}})
	if err != nil {
		cancel()
		_ = pc.Close()
		return nil, err
	}
	gatherDone := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(answer); err != nil {
		cancel()
		_ = pc.Close()
		return nil, err
	}
	go func() {
		// Inclure les candidats dans le SDP answer : le client TS6 officiel
		// n'exploite pas forcement un candidat trickle separe.
		select {
		case <-gatherDone:
		case <-time.After(viewAnswerGatherTimeout):
			m.logger.Warn("vue gather ICE incomplet", "id", id)
		}
		if s.closed.Load() {
			return
		}
		m.mu.Lock()
		replaced := m.view != nil && m.view != s
		m.mu.Unlock()
		if replaced {
			return
		}
		sdp := alignAnswerOrigin(pc.LocalDescription().SDP, offer)
		m.logger.Info("vue answer", "id", id, "candidats_inline", strings.Contains(sdp, "a=candidate:"))
		if err := m.opt.Host.Answer(protocol.AnswerPayload{ID: id, SDP: sdp}); err != nil {
			m.logger.Warn("envoi reponse SDP", "err", err)
		}
		s.mu.Lock()
		s.answerSent = true
		waiting := s.localPending
		s.localPending = nil
		s.mu.Unlock()
		for _, ci := range waiting {
			m.sendViewCandidate(s, ci)
		}
	}()
	return s, nil
}

func (m *Manager) sendViewCandidate(s *viewSession, ci stream.IceCandidate) {
	if s.closed.Load() {
		return
	}
	m.mu.Lock()
	replaced := m.view != nil && m.view != s
	m.mu.Unlock()
	if replaced {
		return
	}
	go func() {
		if err := m.opt.Host.ViewCandidate(protocol.CandidatePayload{ID: s.id, Candidate: toProtoCandidate(ci)}); err != nil {
			m.logger.Warn("envoi candidat vue", "id", s.id, "err", err)
		}
	}()
}

// OnViewOffer traite une offre de renégociation envoyee par l'editeur pendant
// le visionnage : l'ancienne session est remplacee par une nouvelle qui repond
// a cette offre (le client TS6 officiel retente ainsi quand ICE n'aboutit pas).
// Une seule renégociation est admise à la fois : sans cette borne, un editeur
// peut lancer autant de PeerConnections/goroutines/decodeurs qu'il envoie
// d'offres et les sessions ecrasees ne sont jamais fermees.
func (m *Manager) OnViewOffer(id, offer string) {
	if offer == "" || len(offer) > maxSignalingSDPBytes || validateViewOfferSDP(offer) != nil {
		return
	}
	m.mu.Lock()
	if m.viewID != id || m.viewOfferPending {
		m.mu.Unlock()
		return
	}
	m.viewOfferPending = true
	gen := m.viewGen
	name := m.viewName
	old := m.view
	m.view = nil
	m.viewStatus = "Renegociation..."
	m.mu.Unlock()
	if old != nil {
		go m.closeViewSession(old, false)
	}
	m.logger.Info("vue offre de renégociation", "id", id)
	go func() {
		sess, err := m.startView(id, name, offer)
		m.mu.Lock()
		if gen != m.viewGen || m.viewID != id {
			m.mu.Unlock()
			if sess != nil {
				m.closeViewSession(sess, true)
			}
			return
		}
		m.viewOfferPending = false
		if err != nil {
			m.mu.Unlock()
			m.setViewError(id, err)
			return
		}
		previous := m.view
		pending := m.attachViewLocked(sess, name, "Connexion...")
		m.mu.Unlock()
		if previous != nil && previous != sess {
			go m.closeViewSession(previous, true)
		}
		for _, c := range pending {
			m.addViewCandidate(sess, c)
		}
		m.onChange()
	}()
}

func (m *Manager) addViewCandidate(s *viewSession, c stream.IceCandidate) {
	s.mu.Lock()
	pc := s.pc
	remote := s.remote
	var target *viewSession
	if pc != nil && remote {
		if s.remoteCandidates >= maxAcceptedIceCandidates || !validSignalingCandidate(c) {
			s.mu.Unlock()
			return
		}
		s.remoteCandidates++
		target = s
	} else if validSignalingCandidate(c) && len(s.pending) < maxPendingIceCandidates {
		s.pending = append(s.pending, c)
	}
	s.mu.Unlock()
	if target != nil {
		m.logger.Info("vue candidat distant", "id", s.id, "cand", c.Candidate)
		if err := addIce(pc, c); err != nil {
			var stale *iceUfragMismatchError
			if errors.As(err, &stale) {
				m.logger.Warn("candidat ICE obsolete ignore", "id", s.id, "err", err)
				m.setViewCandidateError(s, p2pErrorStatus(err))
			} else {
				m.logger.Warn("ajout candidat distant", "id", s.id, "err", err)
			}
		}
	}
}

// setViewCandidateError affiche l'erreur dans le lecteur si la session est
// toujours active et pas encore connectee (un candidat perime est sans effet
// une fois la lecture etablie).
func (m *Manager) setViewCandidateError(s *viewSession, status string) {
	if s == nil || s.closed.Load() || (s.pc != nil && s.pc.ConnectionState() == webrtc.PeerConnectionStateConnected) {
		return
	}
	m.mu.Lock()
	if m.view != s {
		m.mu.Unlock()
		return
	}
	m.viewStatus = status
	m.mu.Unlock()
	m.onChange()
}

func (m *Manager) OnViewCandidate(id string, c stream.IceCandidate) {
	if !validSignalingCandidate(c) {
		return
	}
	m.mu.Lock()
	v := m.view
	if v != nil && v.id == id {
		m.mu.Unlock()
		m.addViewCandidate(v, c)
		return
	}
	m.logger.Info("vue candidat distant en attente", "id", id, "cand", c.Candidate)
	m.appendPendingViewCandidateLocked(id, c)
	m.mu.Unlock()
}

func (m *Manager) OnViewClosed(id, cause string) {
	m.mu.Lock()
	v := m.view
	switch {
	case v != nil && v.id == id:
		m.view = nil
		m.viewStatus = "Le partage est termine"
		m.viewName = ""
		m.viewID = ""
		m.viewGen++
		m.viewOfferPending = false
	case m.viewID == id:
		v = nil
		m.view = nil
		m.viewStatus = "Le partage est termine"
		m.viewName = ""
		m.viewID = ""
		m.viewGen++
		m.viewOfferPending = false
	default:
		v = nil
	}
	delete(m.pendingCands, id)
	m.mu.Unlock()
	if v != nil {
		go m.closeViewSession(v, false)
		m.clearFrame(true)
	}
	m.onChange()
}

func (m *Manager) Leave() {
	m.mu.Lock()
	id := m.viewID
	v := m.detachViewLocked()
	if id != "" {
		delete(m.pendingCands, id)
	}
	m.mu.Unlock()
	if v != nil {
		go m.closeViewSession(v, false)
	}
	if id != "" {
		go func() { _ = m.opt.Host.Leave(protocol.IDPayload{ID: id}) }()
	}
	m.clearFrame(false)
	m.onChange()
}

func (m *Manager) closeViewSession(s *viewSession, sendLeave bool) {
	if !s.closed.CompareAndSwap(false, true) {
		return
	}
	s.cancel()
	if sendLeave {
		if err := m.opt.Host.Leave(protocol.IDPayload{ID: s.id}); err != nil {
			m.logger.Debug("leave", "err", err)
		}
	}
	s.mu.Lock()
	vproc := s.vproc
	vin := s.videoIn
	aud := s.audio
	s.audio = nil
	s.mu.Unlock()
	if vin != nil {
		_ = vin.Close()
	}
	if vproc != nil {
		vproc.stop()
	}
	if aud != nil {
		aud.close()
	}
	if s.pc != nil {
		_ = s.pc.Close()
	}
}
