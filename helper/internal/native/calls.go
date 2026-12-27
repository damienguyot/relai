package native

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"relai/helper/internal/media"
	"relai/helper/internal/protocol"
)

var watchResponseTimeout = 25 * time.Second

func boolInt(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// ---------- Call: actions demandees par media.Manager ----------

func (a *App) callPublishStart(p protocol.PublishPayload) (protocol.PublishData, error) {
	p = media.NormalizePublishPayload(p)
	line := buildCommand("setupstream",
		[2]string{"name", p.Name},
		[2]string{"type", strconv.Itoa(p.Source.RelaiType())},
		[2]string{"bitrate", strconv.Itoa(p.Bitrate)},
		[2]string{"accessibility", strconv.Itoa(p.Accessibility)},
		[2]string{"mode", "1"},
		[2]string{"viewer_limit", strconv.Itoa(p.ViewerLimit)},
		[2]string{"audio", boolInt(p.Audio)},
	)
	notes, err := a.sendCmd(line, "notifystreamstarted", 15*time.Second)
	if err != nil {
		return protocol.PublishData{}, err
	}
	params := notes[0]
	info := a.infoFrom(params, protocol.Stream{})
	if info.ID == "" || len(info.ID) > maxRemoteIDBytes {
		return protocol.PublishData{}, errors.New("flux sans identifiant")
	}
	a.mu.Lock()
	a.clearPublishStateLocked()
	a.pubStreamID = info.ID
	a.pubAccess = p.Accessibility
	a.pubViewerLimit = p.ViewerLimit
	cb := a.onStreamStarted
	a.mu.Unlock()
	a.notifyUI()
	if cb != nil {
		cb()
	}
	return protocol.PublishData{Stream: info}, nil
}

func (a *App) callPublishStop() error {
	a.mu.Lock()
	id := a.pubStreamID
	hadUIState := len(a.joinReqs) > 0 || len(a.pubPeers) > 0
	cb := a.onStreamStoppedCB
	a.clearPublishStateLocked()
	a.mu.Unlock()
	if hadUIState {
		a.notifyUI()
	}
	if id == "" {
		return nil
	}
	line := buildCommand("stopstream", [2]string{"id", id}, [2]string{"reason", "0"})
	_, err := a.sendCmd(line, "", 5*time.Second)
	if err == nil && cb != nil {
		cb()
	}
	return err
}

func (a *App) callUpdateStream(p protocol.UpdatePublishPayload) error {
	a.mu.Lock()
	streamID := a.pubStreamID
	a.mu.Unlock()
	if streamID == "" {
		return errors.New("aucun flux publie")
	}
	kv := [][2]string{
		{"id", streamID},
		{"name", p.Name},
		{"accessibility", strconv.Itoa(p.Accessibility)},
		{"viewer_limit", strconv.Itoa(p.ViewerLimit)},
	}
	if p.Bitrate > 0 {
		kv = append(kv, [2]string{"bitrate", strconv.Itoa(p.Bitrate)})
	}
	line := buildCommand("updatestream", kv...)
	_, err := a.sendCmd(line, "", 5*time.Second)
	return err
}

func (a *App) callAccept(p protocol.AcceptPayload) (protocol.AcceptData, error) {
	a.mu.Lock()
	jr, ok := a.joinLook[p.RequestID]
	if !ok {
		a.mu.Unlock()
		return protocol.AcceptData{}, errors.New("demande introuvable")
	}
	streamID := a.pubStreamID
	if jr.streamID != "" {
		streamID = jr.streamID
	}
	viewerClid := jr.viewer.ClientID
	if len(a.pubPeers) >= maxPublishViewers || a.publishViewerCountLocked() > maxPublishViewers {
		delete(a.joinLook, p.RequestID)
		a.mu.Unlock()
		return protocol.AcceptData{}, errors.New("limite de spectateurs atteinte")
	}
	a.mu.Unlock()
	if streamID == "" || viewerClid == 0 {
		a.mu.Lock()
		delete(a.joinLook, p.RequestID)
		a.mu.Unlock()
		return protocol.AcceptData{}, errors.New("demande invalide")
	}
	line := buildCommand("respondjoinstreamrequest",
		[2]string{"id", streamID},
		[2]string{"clid", strconv.Itoa(int(viewerClid))},
		[2]string{"msg", p.Message},
		[2]string{"offer", p.Offer},
		[2]string{"decision", "1"},
	)
	_, err := a.sendCmd(line, "", 15*time.Second)
	a.mu.Lock()
	delete(a.joinLook, p.RequestID)
	if err == nil {
		peerID := fmt.Sprintf("c%d", viewerClid)
		a.pubPeers[peerID] = viewerClid
		peer := peerID
		a.mu.Unlock()
		return protocol.AcceptData{PeerID: peer, Viewer: jr.viewer}, nil
	}
	a.mu.Unlock()
	return protocol.AcceptData{}, err
}

func (a *App) callDeny(p protocol.DenyPayload) error {
	a.mu.Lock()
	jr, ok := a.joinLook[p.RequestID]
	streamID := a.pubStreamID
	if ok && jr.streamID != "" {
		streamID = jr.streamID
	}
	a.mu.Unlock()
	if !ok || streamID == "" {
		return nil
	}
	line := buildCommand("respondjoinstreamrequest",
		[2]string{"id", streamID},
		[2]string{"clid", strconv.Itoa(int(jr.viewer.ClientID))},
		[2]string{"msg", p.Reason},
		[2]string{"offer", ""},
		[2]string{"decision", "0"},
	)
	_, err := a.sendCmd(line, "", 8*time.Second)
	a.mu.Lock()
	delete(a.joinLook, p.RequestID)
	a.mu.Unlock()
	return err
}

func candidateJSON(c protocol.IceCandidate) string {
	type args struct {
		SDP   string  `json:"sdp"`
		Mid   *string `json:"mid"`
		MLine *uint16 `json:"mLine"`
	}
	msg := struct {
		Cmd  string `json:"cmd"`
		Args args   `json:"args"`
	}{Cmd: "iceCandidate", Args: args{SDP: c.Candidate, Mid: c.SDPMid, MLine: c.SDPMLineIndex}}
	b, _ := json.Marshal(msg)
	return string(b)
}

func (a *App) callPublishCandidate(p protocol.PeerCandidatePayload) error {
	a.mu.Lock()
	clid, ok := a.pubPeers[p.PeerID]
	streamID := a.pubStreamID
	a.mu.Unlock()
	if !ok || streamID == "" {
		return nil
	}
	line := buildCommand("streamsignaling",
		[2]string{"id", streamID},
		[2]string{"clid", strconv.Itoa(int(clid))},
		[2]string{"json", candidateJSON(p.Candidate)},
	)
	_, err := a.sendCmd(line, "", 8*time.Second)
	return err
}

func (a *App) callWatch(p protocol.WatchPayload) (protocol.WatchData, error) {
	a.mu.Lock()
	st, ok := a.streams[p.ID]
	if !ok {
		a.mu.Unlock()
		return protocol.WatchData{}, errors.New("flux introuvable")
	}
	publisher := st.ClientID
	if publisher == 0 {
		a.mu.Unlock()
		return protocol.WatchData{}, errors.New("editeur inconnu")
	}
	waiter := make(chan watchResult, 1)
	a.watchWait[p.ID] = waiter
	a.viewStreamID = p.ID
	a.viewPeer = publisher
	a.viewName = st.Name
	a.viewReady = false
	a.mu.Unlock()
	line := buildCommand("joinstreamrequest",
		[2]string{"id", p.ID},
		[2]string{"clid", strconv.Itoa(int(publisher))},
		[2]string{"msg", p.Message},
		[2]string{"is_remove", "0"},
	)
	if _, err := a.sendCmd(line, "", 8*time.Second); err != nil {
		a.mu.Lock()
		delete(a.watchWait, p.ID)
		if a.viewStreamID == p.ID {
			a.clearViewStateLocked()
		}
		a.mu.Unlock()
		return protocol.WatchData{}, err
	}
	timer := time.NewTimer(watchResponseTimeout)
	defer timer.Stop()
	select {
	case res := <-waiter:
		if res.err != nil {
			a.mu.Lock()
			if a.viewStreamID == p.ID {
				a.clearViewStateLocked()
			}
			a.mu.Unlock()
			return protocol.WatchData{}, res.err
		}
		name := res.name
		if name == "" {
			name = st.Name
		}
		a.mu.Lock()
		st = a.streams[p.ID]
		if name != "" {
			st.Name = name
		}
		if a.viewStreamID == p.ID {
			a.viewReady = true
		}
		a.mu.Unlock()
		return protocol.WatchData{ID: p.ID, Offer: res.offer, Stream: st}, nil
	case <-timer.C:
		a.mu.Lock()
		delete(a.watchWait, p.ID)
		if a.viewStreamID == p.ID {
			a.clearViewStateLocked()
		}
		a.mu.Unlock()
		a.cancelJoinRequest(p.ID, publisher)
		return protocol.WatchData{}, errors.New("demande de visionnage sans reponse")
	}
}

func (a *App) cancelJoinRequest(id string, publisher uint16) {
	line := buildCommand("joinstreamrequest",
		[2]string{"id", id},
		[2]string{"clid", strconv.Itoa(int(publisher))},
		[2]string{"msg", ""},
		[2]string{"is_remove", "1"},
	)
	_, _ = a.sendCmd(line, "", 5*time.Second)
}

func (a *App) callAnswer(p protocol.AnswerPayload) error {
	a.mu.Lock()
	streamID, peer := a.viewStreamID, a.viewPeer
	a.mu.Unlock()
	if streamID == "" || peer == 0 {
		return errors.New("aucun visionnage")
	}
	text := `{"cmd":"answer","args":{"answer":` + jsonString(p.SDP) + `}}`
	line := buildCommand("streamsignaling",
		[2]string{"id", streamID},
		[2]string{"clid", strconv.Itoa(int(peer))},
		[2]string{"json", text},
	)
	_, err := a.sendCmd(line, "", 8*time.Second)
	return err
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func (a *App) callViewCandidate(p protocol.CandidatePayload) error {
	a.mu.Lock()
	streamID, peer := a.viewStreamID, a.viewPeer
	a.mu.Unlock()
	if streamID == "" || peer == 0 {
		return nil
	}
	line := buildCommand("streamsignaling",
		[2]string{"id", streamID},
		[2]string{"clid", strconv.Itoa(int(peer))},
		[2]string{"json", candidateJSON(p.Candidate)},
	)
	_, err := a.sendCmd(line, "", 8*time.Second)
	return err
}

func (a *App) callLeave(p protocol.IDPayload) error {
	a.mu.Lock()
	peer := a.viewPeer
	if id, ok := a.streams[p.ID]; ok && id.ClientID != 0 {
		peer = id.ClientID
	}
	if a.viewStreamID == p.ID {
		a.clearViewStateLocked()
	}
	a.mu.Unlock()
	if peer == 0 {
		return nil
	}
	line := buildCommand("joinstreamrequest",
		[2]string{"id", p.ID},
		[2]string{"clid", strconv.Itoa(int(peer))},
		[2]string{"msg", ""},
		[2]string{"is_remove", "1"},
	)
	_, err := a.sendCmd(line, "", 6*time.Second)
	return err
}
