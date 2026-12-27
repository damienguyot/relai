package native

import (
	"errors"
	"fmt"
)

// Helpers de transition d'etat de session. Tous les noms suffixés Locked
// supposent a.mu deja tenu par l'appelant ; ils centralisent les nettoyages
// pour eviter les etats partiels entre evenements, commandes et deconnexion.

// clearViewStateLocked efface l'etat de visionnage et retourne l'id du flux
// qui etait regarde (vide si aucun).
func (a *App) clearViewStateLocked() string {
	id := a.viewStreamID
	a.viewStreamID = ""
	a.viewPeer = 0
	a.viewName = ""
	a.viewReady = false
	return id
}

// clearPublishStateLocked efface la publication locale et toutes les demandes
// de visionnage qui lui sont rattachees.
func (a *App) clearPublishStateLocked() {
	a.pubStreamID = ""
	a.pubPeers = map[string]uint16{}
	a.pubAccess = 0
	a.pubViewerLimit = 0
	a.joinReqs = map[string]joinReq{}
	a.joinOrder = nil
	a.joinLook = map[string]joinReq{}
}

// failPendingLocked termine toutes les commandes en attente avec err.
func (a *App) failPendingLocked(err error) {
	for rc, p := range a.pending {
		p.hasErr = true
		p.err = err
		delete(a.pending, rc)
		select {
		case p.ch <- cmdResult{notes: p.notes, err: err}:
		default:
		}
	}
}

// failWatchWaitLocked termine toutes les attentes de reponse de visionnage.
func (a *App) failWatchWaitLocked(err error) {
	for id, ch := range a.watchWait {
		delete(a.watchWait, id)
		select {
		case ch <- watchResult{err: err}:
		default:
		}
	}
}

// dropStreamsForClientLocked retire les flux d'un client qui n'est plus en
// streaming, resout les attentes de visionnage correspondantes et retourne
// l'eventuel flux regarde qui doit etre clos cote media.
func (a *App) dropStreamsForClientLocked(clid uint16) (changed bool, closedViewID string) {
	for id, st := range a.streams {
		if st.ClientID != clid {
			continue
		}
		delete(a.streams, id)
		changed = true
		if ch := a.watchWait[id]; ch != nil {
			delete(a.watchWait, id)
			select {
			case ch <- watchResult{err: errors.New("flux termine")}:
			default:
			}
		}
		if a.viewStreamID == id {
			a.clearViewStateLocked()
			closedViewID = id
		}
	}
	return changed, closedViewID
}

// dropViewerFromPublishLocked retire un spectateur des pairs et demandes de la
// publication locale. Retourne les peers a fermer cote media et si des
// demandes en attente (visibles dans l'UI) ont change.
func (a *App) dropViewerFromPublishLocked(clid uint16) (viewerPeers []string, uiChanged bool) {
	peerID := fmt.Sprintf("c%d", clid)
	if _, ok := a.pubPeers[peerID]; ok {
		delete(a.pubPeers, peerID)
		viewerPeers = append(viewerPeers, peerID)
	}
	for reqID, jr := range a.joinLook {
		if jr.viewer.ClientID == clid {
			delete(a.joinLook, reqID)
			uiChanged = true
		}
	}
	for reqID, jr := range a.joinReqs {
		if jr.viewer.ClientID == clid {
			delete(a.joinReqs, reqID)
			a.removeJoinOrder(reqID)
			uiChanged = true
		}
	}
	return viewerPeers, uiChanged
}
