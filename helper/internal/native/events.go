package native

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/honeybbq/teamspeak-go/stream"

	"relai/helper/internal/protocol"
)

func atoiU16(s string) uint16 {
	n, err := strconv.ParseUint(s, 10, 16)
	if err != nil {
		return 0
	}
	return uint16(n)
}

func atoiInt(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

func (a *App) infoFrom(params map[string]string, known protocol.Stream) protocol.Stream {
	if id := params["id"]; id != "" {
		known.ID = id
	}
	if clid := atoiU16(params["clid"]); clid != 0 {
		known.ClientID = clid
	}
	if name, ok := params["name"]; ok {
		known.Name = truncateUTF8Bytes(name, maxRemoteStreamNameLen)
	}
	if v, ok := params["audio"]; ok {
		known.Audio = v == "1"
	}
	if _, ok := params["type"]; ok {
		known.Source = atoiInt(params["type"])
	}
	if v, ok := params["accessibility"]; ok {
		known.Accessibility = atoiInt(v)
	} else if v, ok := params["access"]; ok {
		known.Accessibility = atoiInt(v)
	}
	if v, ok := params["mode"]; ok {
		known.Transport = atoiInt(v)
	}
	if v, ok := params["bitrate"]; ok {
		known.Bitrate = atoiInt(v)
	}
	if v, ok := params["viewer_limit"]; ok {
		known.ViewerLimit = atoiInt(v)
	}
	if v, ok := params["viewer"]; ok {
		known.Viewers = atoiInt(v)
	}
	return known
}

func (a *App) onNotification(name string, params map[string]string) {
	switch name {
	case "notifystreamstarted", "notifystreaminfo", "notifystreamupdated":
		a.onStreamInfo(name, params)
	case "notifystreamstopped":
		a.onStreamStopped(params)
	case "notifycliententerview":
		a.onClientEnter(params)
	case "notifyclientupdated":
		a.onClientUpdated(params)
	case "notifyclientleftview":
		a.onClientLeave(params)
	case "notifyjoinstreamrequest":
		a.onJoinRequest(params)
	case "notifyrespondjoinstreamrequest":
		a.onRespondJoin(params)
	case "notifystreamsignaling":
		a.onStreamSignaling(params)
	case "notifystreamclientleft":
		a.onStreamClientLeft(params)
	}
}

func (a *App) onStreamInfo(name string, params map[string]string) {
	a.onNotificationWithRC(name, params)
	id := params["id"]
	if id == "" {
		id = params["session_id"]
	}
	if id == "" || len(id) > maxRemoteIDBytes {
		return
	}
	clid := atoiU16(params["clid"])
	a.mu.Lock()
	old, existed := a.streams[id]
	if !existed && len(a.streams) >= maxTrackedStreams {
		a.mu.Unlock()
		return
	}
	var known protocol.Stream
	if id == a.pubStreamID {
		// Le flux local est deja suivi par le media manager.
		known = protocol.Stream{ID: id, ClientID: clid}
	} else {
		known = old
		if clid != 0 && known.ClientID == 0 {
			known.ClientID = clid
		}
	}
	info := a.infoFrom(params, known)
	if info.ClientID == a.selfID && a.selfID != 0 {
		a.mu.Unlock()
		return
	}
	info.Streamer = a.clients[info.ClientID]
	changed := !existed || old != info
	if changed {
		a.streams[id] = info
	}
	started := name == "notifystreamstarted" && !existed && info.ClientID != 0 && info.ClientID != a.selfID
	cb := a.onStreamStarted
	a.mu.Unlock()
	if started && cb != nil {
		cb()
	}
	if changed {
		a.notifyUI()
	}
}

func (a *App) fireStreamStopped() {
	a.mu.Lock()
	cb := a.onStreamStoppedCB
	a.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (a *App) onStreamStopped(params map[string]string) {
	id := params["id"]
	if id == "" {
		return
	}
	a.mu.Lock()
	_, existed := a.streams[id]
	delete(a.streams, id)
	wasPub := a.pubStreamID == id
	if wasPub {
		a.clearPublishStateLocked()
	}
	wasView := a.viewStreamID == id
	if wasView {
		a.clearViewStateLocked()
	}
	if ch := a.watchWait[id]; ch != nil {
		delete(a.watchWait, id)
		select {
		case ch <- watchResult{err: errors.New("flux termine")}:
		default:
		}
	}
	a.mu.Unlock()
	if wasPub {
		a.media.OnPublishEnded()
	}
	if wasView {
		a.media.OnViewClosed(id, "stopped")
	}
	if existed || wasPub {
		a.fireStreamStopped()
	}
	a.notifyUI()
}

func (a *App) discover(clid uint16) {
	a.mu.Lock()
	if !a.connected || clid == 0 || clid == a.selfID || a.asked[clid] || len(a.asked) >= maxTrackedClients {
		a.mu.Unlock()
		return
	}
	a.asked[clid] = true
	a.mu.Unlock()
	go func() {
		line := buildCommand("requeststreaminfo", [2]string{"clid", strconv.Itoa(int(clid))})
		if _, err := a.sendCmd(line, "", 5*time.Second); err != nil {
			a.mu.Lock()
			delete(a.asked, clid)
			a.mu.Unlock()
		}
	}()
}

func (a *App) onClientEnter(params map[string]string) {
	clid := atoiU16(params["clid"])
	if clid == 0 {
		return
	}
	nick := truncateUTF8Bytes(params["client_nickname"], maxRemoteNicknameLen)
	streamingVal, hasStreaming := params["client_is_streaming"]
	streaming := hasStreaming && streamingVal == "1"
	a.mu.Lock()
	_, knownClient := a.clients[clid]
	if nick != "" && (knownClient || len(a.clients) < maxTrackedClients) {
		a.clients[clid] = nick
		for id, st := range a.streams {
			if st.ClientID == clid && st.Streamer != nick {
				st.Streamer = nick
				a.streams[id] = st
			}
		}
	}
	closedViewID := ""
	streamsChanged := false
	acceptedStreaming := false
	if hasStreaming {
		_, knownStreaming := a.streaming[clid]
		if knownStreaming || len(a.streaming) < maxTrackedClients {
			a.streaming[clid] = streaming
			acceptedStreaming = streaming
		}
		if !streaming && clid != a.selfID {
			delete(a.asked, clid)
			streamsChanged, closedViewID = a.dropStreamsForClientLocked(clid)
		}
	}
	a.mu.Unlock()
	if closedViewID != "" {
		a.media.OnViewClosed(closedViewID, "stopped")
	}
	if streamsChanged {
		a.fireStreamStopped()
	}
	if acceptedStreaming && clid != a.selfID {
		a.discover(clid)
	}
	a.notifyUI()
}

func (a *App) onClientUpdated(params map[string]string) {
	clid := atoiU16(params["clid"])
	if clid == 0 {
		return
	}
	v, has := params["client_is_streaming"]
	if !has {
		return
	}
	if v == "1" && clid != a.selfID {
		a.mu.Lock()
		if _, known := a.streaming[clid]; !known && len(a.streaming) >= maxTrackedClients {
			a.mu.Unlock()
			return
		}
		a.streaming[clid] = true
		a.mu.Unlock()
		a.discover(clid)
		return
	}
	if v == "0" {
		a.mu.Lock()
		if _, known := a.streaming[clid]; known || len(a.streaming) < maxTrackedClients {
			a.streaming[clid] = false
		}
		delete(a.asked, clid)
		changed, closedViewID := a.dropStreamsForClientLocked(clid)
		a.mu.Unlock()
		if closedViewID != "" {
			a.media.OnViewClosed(closedViewID, "stopped")
		}
		if changed {
			a.fireStreamStopped()
			a.notifyUI()
		}
	}
}

func (a *App) onClientLeave(params map[string]string) {
	clid := atoiU16(params["clid"])
	if clid == 0 {
		return
	}
	a.mu.Lock()
	delete(a.clients, clid)
	delete(a.streaming, clid)
	delete(a.asked, clid)
	changed, closedViewID := a.dropStreamsForClientLocked(clid)
	streamsChanged := changed
	viewerPeers, viewerChanged := a.dropViewerFromPublishLocked(clid)
	changed = changed || viewerChanged || len(viewerPeers) > 0
	if a.viewStreamID != "" && a.viewPeer == clid {
		closedViewID = a.clearViewStateLocked()
		changed = true
	}
	a.mu.Unlock()
	for _, peerID := range viewerPeers {
		a.media.OnPublishViewerClosed(peerID)
	}
	if closedViewID != "" {
		a.media.OnViewClosed(closedViewID, "publisher_left")
	}
	if streamsChanged {
		a.fireStreamStopped()
	}
	if changed {
		a.notifyUI()
	}
}

func (a *App) removeJoinOrder(reqID string) {
	for i, id := range a.joinOrder {
		if id == reqID {
			a.joinOrder = append(a.joinOrder[:i], a.joinOrder[i+1:]...)
			return
		}
	}
}

func (a *App) onJoinRequest(params map[string]string) {
	id := params["id"]
	viewerClid := atoiU16(params["clid"])
	if id == "" || viewerClid == 0 {
		return
	}
	isRemove := params["is_remove"] == "1"
	a.mu.Lock()
	if a.pubStreamID == "" || id != a.pubStreamID {
		a.mu.Unlock()
		return
	}
	if isRemove {
		viewerPeers, _ := a.dropViewerFromPublishLocked(viewerClid)
		a.mu.Unlock()
		for _, peerID := range viewerPeers {
			a.media.OnPublishViewerClosed(peerID)
		}
		a.notifyUI()
		return
	}
	peerID := fmt.Sprintf("c%d", viewerClid)
	if _, already := a.pubPeers[peerID]; already {
		a.mu.Unlock()
		return
	}
	if _, dup := a.joinReqsByViewerLocked(viewerClid); dup {
		a.mu.Unlock()
		return
	}
	if len(a.joinLook) >= maxPendingJoinRequests || a.publishViewerCountLocked() >= maxPublishViewers {
		a.mu.Unlock()
		return
	}
	a.joinSeq++
	reqID := fmt.Sprintf("r%d", a.joinSeq)
	nick := a.clients[viewerClid]
	jr := joinReq{
		streamID:  id,
		viewer:    protocol.Viewer{ClientID: viewerClid, Nickname: nick},
		message:   truncateUTF8Bytes(params["msg"], maxJoinMessageLen),
		requestID: reqID,
	}
	action := joinDecision(a.pubAccess, a.pubViewerLimit, a.publishViewerCountLocked())
	if action == joinAccept {
		jr.slotReserved = true
	}
	a.joinLook[reqID] = jr
	if action == joinPending {
		a.joinReqs[reqID] = jr
		a.joinOrder = append(a.joinOrder, reqID)
	}
	a.mu.Unlock()
	switch action {
	case joinAccept:
		a.media.AcceptRequest(protocol.JoinRequest{
			RequestID: reqID, StreamID: id, Viewer: jr.viewer, Message: jr.message,
		})
		return
	case joinDeny:
		go func() {
			_ = a.callDeny(protocol.DenyPayload{RequestID: reqID, Reason: "Limite de spectateurs atteinte"})
		}()
		return
	}
	a.notifyUI()
}

type joinAction int

const (
	joinPending joinAction = iota
	joinAccept
	joinDeny
)

// publishViewerCountLocked compte les spectateurs deja connectes et les
// acceptations en cours (creneau reserve dans joinLook) afin d'appliquer la
// limite sans fenetre de course entre demandes simultanees.
func (a *App) publishViewerCountLocked() int {
	count := len(a.pubPeers)
	for _, jr := range a.joinLook {
		if jr.slotReserved {
			count++
		}
	}
	return count
}

// joinDecision reproduit la politique du client TS6 officiel : un flux Public
// accepte automatiquement les spectateurs tant que la limite n'est pas
// atteinte ; Contacts et Prive restent en attente dans le panneau.
func joinDecision(access, viewerLimit, viewers int) joinAction {
	if access != 1 {
		return joinPending
	}
	if viewerLimit > 0 && viewers >= viewerLimit {
		return joinDeny
	}
	return joinAccept
}

func (a *App) joinReqsByViewerLocked(clid uint16) (string, bool) {
	for reqID, jr := range a.joinReqs {
		if jr.viewer.ClientID == clid {
			return reqID, true
		}
	}
	for reqID, jr := range a.joinLook {
		if jr.viewer.ClientID == clid {
			return reqID, true
		}
	}
	return "", false
}

func (a *App) onRespondJoin(params map[string]string) {
	id := params["id"]
	if id == "" {
		return
	}
	a.mu.Lock()
	ch := a.watchWait[id]
	if ch == nil {
		a.mu.Unlock()
		return
	}
	delete(a.watchWait, id)
	name := a.streams[id].Name
	offer := params["offer"]
	decision := params["decision"]
	msg := truncateUTF8Bytes(params["msg"], maxRemoteMessageLen)
	a.mu.Unlock()
	if decision == "1" && offer != "" {
		if len(offer) > maxWatchOfferBytes {
			ch <- watchResult{err: fmt.Errorf("offre SDP initiale trop grande (%d octets)", len(offer))}
			return
		}
		ch <- watchResult{offer: offer, name: name}
		return
	}
	if msg == "" {
		msg = "refuse"
	}
	ch <- watchResult{err: fmt.Errorf("visionnage refuse: %s", msg)}
}

type iceArgs struct {
	SDP   string  `json:"sdp"`
	Mid   *string `json:"mid"`
	MLine *uint16 `json:"mLine"`
}

type signalArgs struct {
	Answer string `json:"answer"`
	Offer  string `json:"offer"`
}

// isAcceptedPublishViewerLocked indique si le client TS6 correspond a un
// spectateur deja accepte, ou en cours d'acceptation (creneau reserve). Le
// serveur relaie streamsignaling sans controler l'expediteur : ignorer les
// autres empeche un tiers de remplir les files de signalisation du partage.
func (a *App) isAcceptedPublishViewerLocked(clid uint16) bool {
	if clid == 0 {
		return false
	}
	if _, ok := a.pubPeers[fmt.Sprintf("c%d", clid)]; ok {
		return true
	}
	for _, jr := range a.joinLook {
		if jr.slotReserved && jr.viewer.ClientID == clid {
			return true
		}
	}
	return false
}

func (a *App) onStreamSignaling(params map[string]string) {
	id := params["id"]
	sender := atoiU16(params["clid"])
	raw := params["json"]
	if id == "" || raw == "" || len(raw) > maxSignalingJSONBytes {
		return
	}
	a.mu.Lock()
	isPub := id == a.pubStreamID
	if isPub && !a.isAcceptedPublishViewerLocked(sender) {
		a.mu.Unlock()
		return
	}
	// Une offre de renégociation n'est admise qu'après l'acceptation de la
	// demande de visionnage : pendant l'attente de notifyrespondjoinstreamrequest
	// ou après un refus, un editeur ne doit pas pouvoir ouvrir une session media.
	isView := id == a.viewStreamID && sender == a.viewPeer && a.viewReady
	a.mu.Unlock()
	if !isPub && !isView {
		return
	}
	var msg struct {
		Cmd  string          `json:"cmd"`
		Args json.RawMessage `json:"args"`
	}
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		return
	}
	if isPub {
		peerID := fmt.Sprintf("c%d", sender)
		switch msg.Cmd {
		case "answer":
			var args signalArgs
			if json.Unmarshal(msg.Args, &args) == nil && args.Answer != "" {
				a.media.OnPublishAnswer(peerID, args.Answer)
			}
		case "iceCandidate":
			var args iceArgs
			if json.Unmarshal(msg.Args, &args) == nil {
				a.media.OnPublishCandidate(peerID, stream.IceCandidate{
					Candidate: args.SDP, SDPMid: args.Mid, SDPMLineIndex: args.MLine,
				})
			}
		}
		return
	}
	if isView && msg.Cmd == "iceCandidate" {
		var args iceArgs
		if json.Unmarshal(msg.Args, &args) == nil {
			a.media.OnViewCandidate(id, stream.IceCandidate{
				Candidate: args.SDP, SDPMid: args.Mid, SDPMLineIndex: args.MLine,
			})
		}
		return
	}
	if isView && msg.Cmd == "offer" {
		var args signalArgs
		if json.Unmarshal(msg.Args, &args) == nil && args.Offer != "" {
			a.media.OnViewOffer(id, args.Offer)
		}
	}
}

func (a *App) onStreamClientLeft(params map[string]string) {
	id := params["id"]
	clid := atoiU16(params["clid"])
	if id == "" || clid == 0 {
		return
	}
	a.mu.Lock()
	peerID := fmt.Sprintf("c%d", clid)
	_, hadPeer := a.pubPeers[peerID]
	if hadPeer && id == a.pubStreamID {
		delete(a.pubPeers, peerID)
	}
	wasView := id == a.viewStreamID && clid == a.selfID
	if wasView {
		a.clearViewStateLocked()
	}
	a.mu.Unlock()
	if hadPeer {
		a.media.OnPublishViewerClosed(peerID)
	}
	if wasView {
		a.media.OnViewClosed(id, "left")
	}
}
