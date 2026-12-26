package native

import (
	"strings"
	"testing"

	"relai/helper/internal/protocol"
)

func TestPublishStopAndServerEndClearPendingJoinRequests(t *testing.T) {
	t.Run("arret local", func(t *testing.T) {
		a, _ := newTestApp(t)
		host := mediaHost{app: a}
		pd, err := host.PublishStart(protocol.PublishPayload{Name: "Demo", Accessibility: 2})
		if err != nil || pd.Stream.ID != "st-1" {
			t.Fatalf("publishStart = %+v err=%v", pd, err)
		}
		a.OnPacket("notifycliententerview clid=9 client_nickname=Alice")
		a.OnPacket("notifyjoinstreamrequest id=st-1 clid=9 msg=salut is_remove=0")
		if reqs := a.Snapshot().Requests; len(reqs) != 1 {
			t.Fatalf("demande absente avant arret: %+v", reqs)
		}
		if err := host.PublishStop(); err != nil {
			t.Fatalf("publishStop: %v", err)
		}
		if reqs := a.Snapshot().Requests; len(reqs) != 0 {
			t.Fatalf("demandes conservees apres arret: %+v", reqs)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.pubStreamID != "" || len(a.pubPeers) != 0 || len(a.joinReqs) != 0 ||
			len(a.joinOrder) != 0 || len(a.joinLook) != 0 {
			t.Fatalf("etat publication residuel: id=%q peers=%d reqs=%d order=%d look=%d",
				a.pubStreamID, len(a.pubPeers), len(a.joinReqs), len(a.joinOrder), len(a.joinLook))
		}
	})

	t.Run("fin annoncee par le serveur", func(t *testing.T) {
		a, _ := newTestApp(t)
		host := mediaHost{app: a}
		if _, err := host.PublishStart(protocol.PublishPayload{Name: "Demo", Accessibility: 2}); err != nil {
			t.Fatal(err)
		}
		a.OnPacket("notifycliententerview clid=9 client_nickname=Alice")
		a.OnPacket("notifyjoinstreamrequest id=st-1 clid=9 msg=salut is_remove=0")
		if len(a.Snapshot().Requests) != 1 {
			t.Fatal("demande absente avant fin serveur")
		}
		a.OnPacket("notifystreamstopped id=st-1 reason=0")
		if reqs := a.Snapshot().Requests; len(reqs) != 0 {
			t.Fatalf("demandes conservees apres fin serveur: %+v", reqs)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.pubStreamID != "" || len(a.joinReqs) != 0 || len(a.joinLook) != 0 || len(a.joinOrder) != 0 {
			t.Fatalf("etat publication residuel: %q %v %v %v", a.pubStreamID, a.joinReqs, a.joinLook, a.joinOrder)
		}
	})

	t.Run("nouveau partage", func(t *testing.T) {
		a, _ := newTestApp(t)
		host := mediaHost{app: a}
		if _, err := host.PublishStart(protocol.PublishPayload{Name: "Demo", Accessibility: 2}); err != nil {
			t.Fatal(err)
		}
		a.OnPacket("notifycliententerview clid=9 client_nickname=Alice")
		a.OnPacket("notifyjoinstreamrequest id=st-1 clid=9 msg=salut is_remove=0")
		if len(a.Snapshot().Requests) != 1 {
			t.Fatal("demande absente avant redemarrage")
		}
		if _, err := host.PublishStart(protocol.PublishPayload{Name: "Demo2", Accessibility: 2}); err != nil {
			t.Fatal(err)
		}
		if reqs := a.Snapshot().Requests; len(reqs) != 0 {
			t.Fatalf("demandes de l'ancien partage conservees: %+v", reqs)
		}
	})
}

func TestClientStreamingStopClearsViewAndWaiters(t *testing.T) {
	for _, face := range []string{"updated", "enter"} {
		t.Run(face, func(t *testing.T) {
			a, _ := newTestApp(t)
			a.mu.Lock()
			a.streams["st-5"] = protocol.Stream{ID: "st-5", ClientID: 5, Name: "Flux"}
			a.viewStreamID = "st-5"
			a.viewPeer = 5
			a.viewName = "Flux"
			ch := make(chan watchResult, 1)
			a.watchWait["st-5"] = ch
			a.mu.Unlock()
			if face == "updated" {
				a.OnPacket("notifyclientupdated clid=5 client_is_streaming=0")
			} else {
				a.OnPacket("notifycliententerview clid=5 client_nickname=Pub client_is_streaming=0")
			}
			a.mu.Lock()
			defer a.mu.Unlock()
			if _, ok := a.streams["st-5"]; ok {
				t.Fatal("flux du client non streaming conserve")
			}
			if a.viewStreamID != "" || a.viewPeer != 0 || a.viewName != "" {
				t.Fatalf("etat visionnage residuel: %q %d %q", a.viewStreamID, a.viewPeer, a.viewName)
			}
			select {
			case res := <-ch:
				if res.err == nil || !strings.Contains(res.err.Error(), "flux termine") {
					t.Fatalf("waiter = %+v", res)
				}
			default:
				t.Fatal("waiter de visionnage non resolu")
			}
		})
	}
}

func TestOnConnectedWhileConnectedClearsPendingAndViewState(t *testing.T) {
	a, _ := newTestApp(t)
	pendingCh := make(chan cmdResult, 1)
	watchCh := make(chan watchResult, 1)
	a.mu.Lock()
	a.pending[7] = &pendingCmd{ch: pendingCh}
	a.watchWait["st-9"] = watchCh
	a.streams["st-1"] = protocol.Stream{ID: "st-1"}
	a.clients[5] = "Bob"
	a.viewStreamID = "st-9"
	a.viewPeer = 5
	a.joinReqs["r1"] = joinReq{viewer: protocol.Viewer{ClientID: 5}}
	a.joinOrder = []string{"r1"}
	a.joinLook["r1"] = joinReq{viewer: protocol.Viewer{ClientID: 5}}
	a.pubStreamID = "st-pub"
	a.pubPeers["c5"] = 5
	a.mu.Unlock()

	a.OnConnected(1)

	select {
	case res := <-pendingCh:
		if res.err == nil || !strings.Contains(res.err.Error(), "reconnectee") {
			t.Fatalf("pending = %+v", res)
		}
	default:
		t.Fatal("commande en attente non terminee")
	}
	select {
	case res := <-watchCh:
		if res.err == nil || !strings.Contains(res.err.Error(), "reconnectee") {
			t.Fatalf("watch = %+v", res)
		}
	default:
		t.Fatal("attente visionnage non terminee")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.pending) != 0 || len(a.watchWait) != 0 || len(a.streams) != 0 || len(a.clients) != 0 ||
		a.pubStreamID != "" || len(a.pubPeers) != 0 || len(a.joinReqs) != 0 || len(a.joinLook) != 0 ||
		a.viewStreamID != "" || a.viewPeer != 0 {
		t.Fatalf("etat residuel apres reconnexion: pending=%d watch=%d streams=%d clients=%d pub=%q view=%q",
			len(a.pending), len(a.watchWait), len(a.streams), len(a.clients), a.pubStreamID, a.viewStreamID)
	}
}
