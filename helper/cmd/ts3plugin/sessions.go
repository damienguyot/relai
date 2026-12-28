package main

import (
	"fmt"
	"log/slog"
	"sync"

	"relai/helper/internal/config"
	"relai/helper/internal/media"
	"relai/helper/internal/native"
	"relai/helper/internal/protocol"
)

// pluginSession est l'etat d'une connexion TS6 (un onglet/serveur TS3).
// Chaque session garde son propre App/media : un stream demarre reste lie a
// son serveur meme si l'onglet actif change.
type pluginSession struct {
	self uintptr
	app  *native.App
}

type hostRouter struct {
	mu       sync.Mutex
	applyMu  sync.Mutex
	dataDir  string
	logger   *slog.Logger
	ui       native.Notifier
	sessions map[uintptr]*pluginSession
	active   *pluginSession
	tabName  string
	prefs    config.Config
	debug    bool
	updates  updateState
}

func newHostRouter(dataDir string) *hostRouter {
	cfg, err := config.Load(dataDir)
	if err != nil {
		if logger != nil {
			logger.Warn("lecture config.json", "err", err)
		}
		cfg = config.Default()
	}
	cfg.Normalize()
	debug := hasMarker(dataDir, markerDebug)
	return &hostRouter{
		dataDir:  dataDir,
		logger:   logger,
		sessions: map[uintptr]*pluginSession{},
		prefs:    cfg,
		debug:    debug,
	}
}

func (r *hostRouter) attachUI(u native.Notifier) {
	r.mu.Lock()
	r.ui = u
	r.mu.Unlock()
}

func (r *hostRouter) currentUI() native.Notifier {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ui
}

// sessionNotifier ne reveille l'UI que si la session concernee est l'onglet actif.
type sessionNotifier struct {
	router *hostRouter
	self   uintptr
}

func (n *sessionNotifier) isActive() bool {
	n.router.mu.Lock()
	defer n.router.mu.Unlock()
	return n.router.active != nil && n.router.active.self == n.self
}

func (n *sessionNotifier) Notify() {
	if !n.isActive() {
		return
	}
	if u := n.router.currentUI(); u != nil {
		u.Notify()
	}
}

func (n *sessionNotifier) NotifyFrame() {
	if !n.isActive() {
		return
	}
	if u := n.router.currentUI(); u != nil {
		u.NotifyFrame()
	}
}

func (r *hostRouter) ensureSession(self uintptr) *pluginSession {
	r.mu.Lock()
	if s := r.sessions[self]; s != nil {
		r.mu.Unlock()
		return s
	}
	selfID := self
	s := &pluginSession{self: self}
	send := func(line string) int { return sendLineOn(selfID, line) }
	s.app = native.New(native.Options{
		Send:        send,
		Logger:      r.logger,
		Debug:       r.debug,
		DebugFunc:   streamLoggingActive,
		Preferences: r.prefs,
		OnStreamStarted: func() {
			r.notifyStreamStarted(self)
		},
		OnStreamStopped: func() {
			r.notifyStreamStopped(self)
		},
	})
	s.app.AttachUI(&sessionNotifier{router: r, self: self})
	r.sessions[self] = s
	r.mu.Unlock()
	return s
}

func (r *hostRouter) session(self uintptr) *pluginSession {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessions[self]
}

func (r *hostRouter) removeSession(self uintptr) {
	r.mu.Lock()
	s := r.sessions[self]
	delete(r.sessions, self)
	wasActive := r.active != nil && r.active.self == self
	if wasActive {
		r.active = nil
	}
	u := r.ui
	r.mu.Unlock()
	if s != nil {
		s.app.Close()
	}
	if wasActive && u != nil {
		u.Notify()
	}
}

func (r *hostRouter) activeSelf() uintptr {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active == nil {
		return 0
	}
	return r.active.self
}

func (r *hostRouter) setActiveTab(state int, name string, session uintptr) {
	var sess *pluginSession
	if state == 1 && session != 0 {
		sess = r.ensureSession(session)
	}
	r.mu.Lock()
	changed := r.active != sess || r.tabName != name
	r.tabName = name
	r.active = sess
	u := r.ui
	r.mu.Unlock()
	if changed && u != nil {
		u.Notify()
	}
}

func (r *hostRouter) closeAll() {
	r.updates.shutdown()
	r.mu.Lock()
	list := make([]*pluginSession, 0, len(r.sessions))
	for _, s := range r.sessions {
		list = append(list, s)
	}
	r.sessions = map[uintptr]*pluginSession{}
	r.active = nil
	r.mu.Unlock()
	for _, s := range list {
		s.app.Close()
	}
}

func (r *hostRouter) activeApp() *native.App {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active == nil {
		return nil
	}
	return r.active.app
}

func (r *hostRouter) Snapshot() native.Snapshot {
	if a := r.activeApp(); a != nil {
		return a.Snapshot()
	}
	r.mu.Lock()
	name := r.tabName
	r.mu.Unlock()
	if name == "" {
		name = "aucun serveur"
	}
	return native.Snapshot{
		StatusLine: "Hors ligne - onglet actif : " + name,
		AudioMuted: true,
	}
}

func (r *hostRouter) WithFrame(fn func(*media.Frame)) {
	if a := r.activeApp(); a != nil {
		a.WithFrame(fn)
	}
}

func (r *hostRouter) VideoInfo() media.VideoInfo {
	if a := r.activeApp(); a != nil {
		return a.VideoInfo()
	}
	return media.VideoInfo{}
}

func (r *hostRouter) PublishStats() media.PublishStats {
	if a := r.activeApp(); a != nil {
		return a.PublishStats()
	}
	return media.PublishStats{}
}

func (r *hostRouter) OnWatch(id string) {
	if a := r.activeApp(); a != nil {
		a.OnWatch(id)
	}
}

func (r *hostRouter) OnLeave() {
	if a := r.activeApp(); a != nil {
		a.OnLeave()
	}
}

func (r *hostRouter) OnShare(opts media.PublishOptions) {
	if a := r.activeApp(); a != nil {
		a.OnShare(opts)
	}
}

func (r *hostRouter) OnStopShare() {
	if a := r.activeApp(); a != nil {
		a.OnStopShare()
	}
}

func (r *hostRouter) OnTogglePause() {
	if a := r.activeApp(); a != nil {
		a.OnTogglePause()
	}
}

func (r *hostRouter) OnUpdateStream(p protocol.UpdatePublishPayload) {
	if a := r.activeApp(); a != nil {
		a.OnUpdateStream(p)
	}
}

func (r *hostRouter) notifyStreamStarted(self uintptr) {
	r.mu.Lock()
	active := r.active != nil && r.active.self == self
	play := r.prefs.PlayStreamStartSound
	soundFile := r.prefs.StreamStartSoundFile
	r.mu.Unlock()
	if active && play {
		playStreamStartSound(soundFile)
	}
}

func (r *hostRouter) notifyStreamStopped(self uintptr) {
	r.mu.Lock()
	active := r.active != nil && r.active.self == self
	play := r.prefs.PlayStreamStopSound
	soundFile := r.prefs.StreamStopSoundFile
	r.mu.Unlock()
	if active && play {
		playStreamStopSound(soundFile)
	}
}

func (r *hostRouter) OnAccept(reqID string) {
	if a := r.activeApp(); a != nil {
		a.OnAccept(reqID)
	}
}

func (r *hostRouter) OnDeny(reqID string) {
	if a := r.activeApp(); a != nil {
		a.OnDeny(reqID)
	}
}

func (r *hostRouter) OnSetSound(on bool) {
	if a := r.activeApp(); a != nil {
		a.OnSetSound(on)
	}
}

// preferences retourne une copie des preferences globales (proprietaire unique :
// hostRouter).
func (r *hostRouter) preferences() config.Config {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.prefs
}

func (r *hostRouter) appsLocked() []*native.App {
	apps := make([]*native.App, 0, len(r.sessions))
	for _, s := range r.sessions {
		apps = append(apps, s.app)
	}
	return apps
}

// updatePreferences est le seul chemin de mutation/persistance des preferences.
// applyMu serialise toute la sequence mutation -> config.Save -> App.Configure ;
// r.mu ne protege que l'etat partage et est relache avant Configure (qui peut
// declencher une notification revenant sur le routeur).
func (r *hostRouter) updatePreferences(change func(*config.Config)) {
	r.applyMu.Lock()
	defer r.applyMu.Unlock()
	r.mu.Lock()
	prefs := r.prefs
	change(&prefs)
	prefs.Normalize()
	alertDisabled := r.prefs.ShowUpdateAlert && !prefs.ShowUpdateAlert
	r.prefs = prefs
	apps := r.appsLocked()
	u := r.ui
	err := config.Save(r.dataDir, prefs)
	r.mu.Unlock()
	if alertDisabled {
		r.updates.disable()
	}
	if err != nil && r.logger != nil {
		r.logger.Warn("sauvegarde config.json", "err", err)
	}
	for _, a := range apps {
		a.Configure(prefs)
	}
	if u != nil {
		u.Notify()
	}
}

func (r *hostRouter) setOptions(shareAudio, excludeTS bool) {
	r.setOptionsWithSound(shareAudio, excludeTS, nil, nil, nil, nil, nil)
}

func (r *hostRouter) setOptionsWithSound(shareAudio, excludeTS bool, playStart, playStop *bool,
	startFile, stopFile, language *string, showUpdateAlert ...*bool) {
	r.updatePreferences(func(p *config.Config) {
		p.ShareAudio = shareAudio
		p.ExcludeTeamSpeak = excludeTS
		if playStart != nil {
			p.PlayStreamStartSound = *playStart
		}
		if playStop != nil {
			p.PlayStreamStopSound = *playStop
		}
		if startFile != nil {
			p.StreamStartSoundFile = *startFile
		}
		if stopFile != nil {
			p.StreamStopSoundFile = *stopFile
		}
		if language != nil {
			p.Language = *language
		}
		if len(showUpdateAlert) > 0 && showUpdateAlert[0] != nil {
			p.ShowUpdateAlert = *showUpdateAlert[0]
		}
	})
}

// setAudioVolume regle le volume de lecture des flux (0..100), le persiste et
// l'applique a toutes les sessions TS6.
func (r *hostRouter) setAudioVolume(volume int) {
	r.updatePreferences(func(p *config.Config) {
		p.Volume = volume
	})
}

func (r *hostRouter) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return fmt.Sprintf("sessions=%d active=%v tab=%q", len(r.sessions), r.active != nil, r.tabName)
}
