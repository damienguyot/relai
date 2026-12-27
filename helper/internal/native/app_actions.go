package native

import (
	"fmt"
	"sort"

	"relai/helper/internal/media"
	"relai/helper/internal/protocol"
)

func (a *App) Snapshot() Snapshot {
	a.mu.Lock()
	ms := a.media.Snapshot()
	s := Snapshot{
		Connected:            a.connected,
		SelfClientID:         a.selfID,
		PublishActive:        ms.PublishActive,
		PublishPaused:        ms.PublishPaused,
		PublishStartedAt:     ms.PublishStartedAt,
		PublishName:          ms.PublishName,
		PublishAccessibility: ms.PublishAccessibility,
		PublishViewerLimit:   ms.PublishViewerLimit,
		PublishBitrate:       ms.PublishBitrate,
		PublishFPS:           ms.PublishFPS,
		PublishResolution:    ms.PublishResolution,
		PublishCodec:         ms.PublishCodec,
		PublishHardware:      ms.PublishHardware,
		PublishAudio:         ms.PublishAudio,
		ViewingID:            ms.ViewID,
		ViewName:             ms.ViewName,
		ViewStatus:           ms.ViewStatus,
		PublishStatus:        ms.PublishStatus,
		AudioMuted:           ms.AudioMuted,
		FramesIn:             ms.FramesIn,
		FramesOut:            ms.FramesOut,
		PublishDebug:         ms.PublishDebug,
	}
	if s.ViewingID == "" {
		s.ViewingID = a.viewStreamID
	}
	if a.connected {
		s.StatusLine = fmt.Sprintf("En ligne via TeamSpeak 3 - %d flux", len(a.streams))
	} else {
		s.StatusLine = "Hors ligne - connecte a un serveur TS6 dans TeamSpeak 3"
	}
	if ms.PublishActive {
		s.PublishStatus = "En direct"
		if ms.PublishPaused {
			s.PublishStatus = "En pause"
		} else if ms.AudioActive {
			s.PublishStatus = "En direct (avec son)"
		}
	}
	if len(a.streams) > 0 {
		ids := make([]string, 0, len(a.streams))
		for id := range a.streams {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool {
			return a.streams[ids[i]].Name < a.streams[ids[j]].Name
		})
		for _, id := range ids {
			st := a.streams[id]
			streamer := st.Streamer
			if streamer == "" {
				streamer = fmt.Sprintf("client %d", st.ClientID)
			}
			label := st.Name + " - " + streamer
			if st.Viewers > 0 {
				label += fmt.Sprintf(" (%d)", st.Viewers)
			}
			s.Streams = append(s.Streams, StreamItem{
				ID:            id,
				Label:         label,
				Name:          st.Name,
				ClientID:      st.ClientID,
				Streamer:      st.Streamer,
				Accessibility: st.Accessibility,
			})
		}
	}
	viewers := make([]string, 0, len(a.pubPeers))
	for _, clid := range a.pubPeers {
		nick := a.clients[clid]
		if nick == "" {
			nick = fmt.Sprintf("client %d", clid)
		}
		viewers = append(viewers, nick)
	}
	sort.Strings(viewers)
	s.PublishViewers = viewers
	for _, id := range a.joinOrder {
		jr, ok := a.joinReqs[id]
		if !ok {
			continue
		}
		nick := jr.viewer.Nickname
		if nick == "" {
			nick = fmt.Sprintf("client %d", jr.viewer.ClientID)
		}
		label := nick + " demande a voir"
		if jr.message != "" {
			label += " : " + jr.message
		}
		s.Requests = append(s.Requests, RequestItem{ID: id, Label: label})
	}
	a.mu.Unlock()
	return s
}

func (a *App) WithFrame(fn func(*media.Frame)) { a.media.WithFrame(fn) }

// VideoInfo retourne les statistiques de la piste video en cours de visionnage.
func (a *App) VideoInfo() media.VideoInfo { return a.media.VideoInfo() }

func (a *App) PublishStats() media.PublishStats { return a.media.PublishStats() }

func (a *App) OnWatch(id string) {
	a.mu.Lock()
	name := a.streams[id].Name
	a.viewStreamID = id
	a.viewName = name
	a.mu.Unlock()
	a.media.Watch(id, name)
	a.notifyUI()
}

func (a *App) OnLeave() {
	a.media.Leave()
	a.mu.Lock()
	a.clearViewStateLocked()
	a.mu.Unlock()
	a.notifyUI()
}

func (a *App) OnShare(opts media.PublishOptions) {
	a.mu.Lock()
	prefs := a.prefs
	connected := a.connected
	a.mu.Unlock()
	if !connected {
		return
	}
	opts.ExcludeTeamSpeak = prefs.ExcludeTeamSpeak
	a.media.StartPublish(opts)
}

func (a *App) OnStopShare() { a.media.StopPublish() }

func (a *App) OnTogglePause() { a.media.TogglePublishPause() }

// OnUpdateStream modifie a la volee les parametres du stream publie : annonce
// serveur (updatestream) puis application locale (encodeur et acces).
func (a *App) OnUpdateStream(p protocol.UpdatePublishPayload) {
	a.mu.Lock()
	id := a.pubStreamID
	connected := a.connected
	a.mu.Unlock()
	if !connected || id == "" {
		return
	}
	p = media.NormalizePublishUpdate(p)
	if err := a.callUpdateStream(p); err != nil {
		a.logWarn("updatestream", "err", err)
	}
	a.mu.Lock()
	a.pubAccess = p.Accessibility
	a.pubViewerLimit = p.ViewerLimit
	a.mu.Unlock()
	if err := a.media.UpdatePublish(media.PublishUpdate{
		Name:          p.Name,
		Accessibility: p.Accessibility,
		ViewerLimit:   p.ViewerLimit,
		Bitrate:       p.Bitrate,
		FPS:           p.FPS,
		Resolution:    p.Resolution,
		Debug:         p.Debug,
	}); err != nil {
		a.logWarn("mise a jour stream", "err", err)
	}
	a.notifyUI()
}

func (a *App) OnAccept(reqID string) {
	a.mu.Lock()
	jr, ok := a.joinReqs[reqID]
	if ok {
		delete(a.joinReqs, reqID)
		a.removeJoinOrder(reqID)
		if a.publishViewerCountLocked() >= maxPublishViewers {
			delete(a.joinLook, reqID)
			ok = false
		} else if look, exists := a.joinLook[reqID]; exists {
			look.slotReserved = true
			a.joinLook[reqID] = look
		}
	}
	a.mu.Unlock()
	if ok {
		a.media.AcceptRequest(protocol.JoinRequest{
			RequestID: reqID, StreamID: jr.streamID, Viewer: jr.viewer, Message: jr.message,
		})
	}
	a.notifyUI()
}

func (a *App) OnDeny(reqID string) {
	a.mu.Lock()
	_, ok := a.joinReqs[reqID]
	if ok {
		delete(a.joinReqs, reqID)
		a.removeJoinOrder(reqID)
	}
	a.mu.Unlock()
	if ok {
		go func() {
			_ = a.callDeny(protocol.DenyPayload{RequestID: reqID, Reason: "Refuse par le diffuseur"})
		}()
	}
	a.notifyUI()
}

func (a *App) OnSetSound(on bool) { a.media.SetAudioMuted(!on) }
