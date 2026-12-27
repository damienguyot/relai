package media

import "github.com/honeybbq/teamspeak-go/stream"

// Helpers de cycle de vie des sessions media. Les fonctions suffixees Locked
// supposent m.mu tenu par l'appelant.

func (m *Manager) clearEarlyPublishSignalsLocked() {
	m.earlyAnswers = map[string]string{}
	m.earlyCands = map[string][]stream.IceCandidate{}
}

// detachPublishLocked detache la publication active, annule un demarrage en
// cours et purge tout etat derive (signaux precoces, options, statut, pause).
// Un demarrage annule garde pubStarting=true jusqu'a la fin de son nettoyage
// local et, si besoin, de son PublishStop synchrone (voir publish.go).
func (m *Manager) detachPublishLocked() *pubSession {
	if m.pubStartCancel != nil {
		m.pubStartCancel()
	}
	p := m.pub
	m.pub = nil
	m.pubActive = false
	m.pubPaused.Store(false)
	m.pubStartedAt = 0
	m.pubStatus = ""
	m.pubOpts = PublishOptions{}
	m.clearEarlyPublishSignalsLocked()
	return p
}

// detachViewLocked detache la session de visionnage et efface sa projection.
// Incrementer viewGen invalide toute negociation ou tout Watch encore en vol.
func (m *Manager) detachViewLocked() *viewSession {
	v := m.view
	m.view = nil
	m.viewID = ""
	m.viewName = ""
	m.viewStatus = ""
	m.viewGen++
	m.viewOfferPending = false
	return v
}

// attachViewLocked publie une nouvelle session de visionnage et retourne les
// candidats ICE arrives avant elle pour ce flux.
func (m *Manager) attachViewLocked(s *viewSession, name, status string) []stream.IceCandidate {
	m.view = s
	if name != "" {
		m.viewName = name
	}
	m.viewStatus = status
	pending := m.pendingCands[s.id]
	delete(m.pendingCands, s.id)
	return pending
}

// clearFrame efface la derniere frame publiee et notifie optionnellement le
// consommateur (bridge Qt) apres le deverrouillage.
func (m *Manager) clearFrame(notify bool) {
	m.frameMu.Lock()
	m.frame = nil
	m.frameMu.Unlock()
	if notify && m.opt.OnFrame != nil {
		m.opt.OnFrame()
	}
}
