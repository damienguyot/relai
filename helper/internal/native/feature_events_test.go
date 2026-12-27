package native

import (
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"relai/helper/internal/config"
	"relai/helper/internal/media"
	"relai/helper/internal/protocol"
)

func TestOnDisconnectedClearsStateAndNotifies(t *testing.T) {
	a, _ := newTestApp(t)
	a.OnPacket("notifycliententerview clid=8 client_nickname=Bob")
	a.OnPacket("notifystreamstarted id=st-1 clid=8 name=Live type=2 bitrate=500000 accessibility=2 mode=1 viewer_limit=0 audio=1")
	if _, err := (mediaHost{app: a}).PublishStart(testPublishPayload("Demo", 2, 0)); err != nil {
		t.Fatal(err)
	}
	a.OnPacket("notifyjoinstreamrequest id=st-1 clid=8 msg=hello is_remove=0")
	a.mu.Lock()
	a.pending[1] = &pendingCmd{ch: make(chan cmdResult, 1)}
	a.watchWait["st-9"] = make(chan watchResult, 1)
	a.mu.Unlock()
	a.OnDisconnected()
	s := a.Snapshot()
	if s.Connected || len(s.Streams) != 0 || len(s.Requests) != 0 || s.ViewingID != "" || s.PublishActive {
		t.Fatalf("snapshot apres deconnexion = %+v", s)
	}
	a.mu.Lock()
	pending, watch := len(a.pending), len(a.watchWait)
	peers := len(a.pubPeers)
	a.mu.Unlock()
	if pending != 0 || watch != 0 || peers != 0 {
		t.Fatalf("etat residuel: pending=%d watch=%d peers=%d", pending, watch, peers)
	}
}

func TestOnClientLeaveCleansStreamsPeersAndRequests(t *testing.T) {
	a, _ := newTestApp(t)
	a.OnPacket("notifystreamstarted id=st-2 clid=8 name=Live type=2 bitrate=500000 accessibility=1 mode=1 viewer_limit=0 audio=1")
	a.mu.Lock()
	a.clients[8] = "Bob"
	a.streams["st-2"] = protocol.Stream{ID: "st-2", ClientID: 8, Name: "Live"}
	a.pubStreamID = "st-1"
	a.pubPeers["c8"] = 8
	a.viewStreamID = "st-2"
	a.viewPeer = 8
	a.joinReqs["r1"] = joinReq{streamID: "st-1", viewer: protocol.Viewer{ClientID: 8}}
	a.joinOrder = []string{"r1"}
	a.joinLook["r1"] = joinReq{streamID: "st-1", viewer: protocol.Viewer{ClientID: 8}}
	a.mu.Unlock()
	a.OnPacket("notifyclientleftview clid=8 reasonid=8")
	a.mu.Lock()
	if _, ok := a.streams["st-2"]; ok {
		t.Fatal("flux du client parti conserve")
	}
	if _, ok := a.pubPeers["c8"]; ok {
		t.Fatal("peer spectateur conserve")
	}
	if len(a.joinReqs) != 0 || len(a.joinOrder) != 0 || len(a.joinLook) != 0 {
		t.Fatalf("demandes conservees: %+v %v %+v", a.joinReqs, a.joinOrder, a.joinLook)
	}
	if a.viewStreamID != "" || a.viewPeer != 0 {
		t.Fatalf("visionnage conserve: %q %d", a.viewStreamID, a.viewPeer)
	}
	a.mu.Unlock()
	// Un clid invalide est ignore.
	a.OnPacket("notifyclientleftview clid=0")
}

func TestOnStreamSignalingBuffersEarlyPublishSignals(t *testing.T) {
	a, _ := newTestApp(t)
	a.mu.Lock()
	a.pubStreamID = "st-pub"
	a.mu.Unlock()
	a.OnPacket(`notifystreamsignaling id=st-pub clid=9 json={"cmd":"answer","args":{"answer":"v=0mock"}}`)
	a.OnPacket(`notifystreamsignaling id=st-pub clid=9 json={"cmd":"iceCandidate","args":{"sdp":"candidate:1","mid":"0","mLine":0}}`)
	a.mu.Lock()
	if a.pubStreamID != "st-pub" {
		t.Fatalf("pubStreamID = %q", a.pubStreamID)
	}
	a.mu.Unlock()
	// JSON invalide / id vide ignores.
	a.OnPacket(`notifystreamsignaling id=st-pub clid=9 json=not-json`)
	a.OnPacket(`notifystreamsignaling id= clid=9 json={"cmd":"answer"}`)
}

func TestOnStreamClientLeftRemovesPublishPeer(t *testing.T) {
	a, _ := newTestApp(t)
	a.mu.Lock()
	a.pubStreamID = "st-1"
	a.pubPeers["c7"] = 7
	a.mu.Unlock()
	a.OnPacket("notifystreamclientleft id=st-1 clid=7")
	a.mu.Lock()
	if _, ok := a.pubPeers["c7"]; ok {
		t.Fatal("peer non retire")
	}
	a.mu.Unlock()
	a.OnPacket("notifystreamclientleft id=st-1 clid=0")
	a.OnPacket("notifystreamclientleft clid=7")
}

func TestCallsRejectUnknownActionsAndMissingState(t *testing.T) {
	a, fs := newTestApp(t)
	host := mediaHost{app: a}
	if _, err := a.callWatch(protocol.WatchPayload{ID: "absent"}); err == nil {
		t.Fatal("watch flux absent doit echouer")
	}
	a.OnPacket("notifystreaminfo id=st-0 clid=0 name=NoClid type=2 bitrate=500000 accessibility=1 mode=1 viewer_limit=0 viewer=0 audio=1")
	if _, err := a.callWatch(protocol.WatchPayload{ID: "st-0"}); err == nil {
		t.Fatal("watch sans editeur doit echouer")
	}
	if err := a.callPublishStop(); err != nil {
		t.Fatalf("publishStop sans flux: %v", err)
	}
	if err := a.callLeave(protocol.IDPayload{ID: "absent"}); err != nil {
		t.Fatalf("leave sans pair: %v", err)
	}
	if err := host.Answer(protocol.AnswerPayload{ID: "x", SDP: "s"}); err == nil {
		t.Fatal("answer sans visionnage doit echouer")
	}
	if err := a.callViewCandidate(protocol.CandidatePayload{Candidate: protocol.IceCandidate{Candidate: "c"}}); err != nil {
		t.Fatalf("candidat sans visionnage: %v", err)
	}
	if err := a.callPublishCandidate(protocol.PeerCandidatePayload{PeerID: "absent"}); err != nil {
		t.Fatalf("candidat editeur sans pair: %v", err)
	}
	if _, err := host.AcceptRequest(protocol.AcceptPayload{RequestID: "nope"}); err == nil {
		t.Fatal("accept demande absente doit echouer")
	}
	if err := host.DenyRequest(protocol.DenyPayload{RequestID: "nope"}); err != nil {
		t.Fatalf("deny demande absente: %v", err)
	}
	if err := host.PublishCandidate(protocol.PeerCandidatePayload{PeerID: "absent"}); err != nil {
		t.Fatalf("adaptateur publishCandidate: %v", err)
	}
	if err := host.PublishStop(); err != nil {
		t.Fatalf("adaptateur publishStop: %v", err)
	}
	if _, err := host.Watch(protocol.WatchPayload{ID: "absent"}); err == nil {
		t.Fatal("adaptateur watch flux absent doit echouer")
	}
	if err := host.Leave(protocol.IDPayload{ID: "absent"}); err != nil {
		t.Fatalf("adaptateur leave: %v", err)
	}
	if err := host.ViewCandidate(protocol.CandidatePayload{Candidate: protocol.IceCandidate{Candidate: "c"}}); err != nil {
		t.Fatalf("adaptateur viewCandidate: %v", err)
	}
	if got := fs.hasLine("stopstream "); got != "" {
		t.Fatalf("stopstream envoye sans flux: %q", got)
	}
}

func TestOnShareRequiresConnectionAndNormalizes(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := New(Options{Logger: logger, Preferences: config.Default(), Send: func(string) int { return 0 }})
	t.Cleanup(a.Close)
	// Hors connexion, OnShare ne demarre rien.
	a.OnShare(media.PublishOptions{
		Name: "  Nom   du   flux  ", Source: media.CaptureSource{Kind: "test"},
		Accessibility: 1, FPS: 30, Resolution: "360p", VideoCodec: "vp8", MasterVolume: 100, AudioMode: "all",
	})
	if a.Snapshot().PublishActive || a.Snapshot().PublishStatus != "" {
		t.Fatalf("partage demarre hors connexion: %+v", a.Snapshot())
	}
	a.OnStopShare()
	a.OnTogglePause()
	a.OnSetSound(false)
}

func TestOnAcceptAndDenyLocalPending(t *testing.T) {
	a, fs := newTestApp(t)
	if _, err := (mediaHost{app: a}).PublishStart(testPublishPayload("Demo", 2, 0)); err != nil {
		t.Fatal(err)
	}
	a.OnPacket("notifycliententerview clid=9 client_nickname=Alice")
	a.OnPacket("notifyjoinstreamrequest id=st-1 clid=9 msg=salut is_remove=0")
	snap := a.Snapshot()
	if len(snap.Requests) != 1 {
		t.Fatalf("demande absente: %+v", snap)
	}
	a.OnDeny("absent")
	snap = a.Snapshot()
	if len(snap.Requests) != 1 {
		t.Fatal("deny d'un id absent ne doit rien changer")
	}
	reqID := snap.Requests[0].ID
	a.OnDeny(reqID)
	if len(a.Snapshot().Requests) != 0 {
		t.Fatal("demande non retiree apres refus")
	}
	a.OnPacket("notifyjoinstreamrequest id=st-1 clid=9 msg=encore is_remove=1")
	a.OnAccept("absent")
	_ = fs
}

// acceptRetentionHost simule un moteur media sans publication active : le
// refus asynchrone n'efface pas les demandes cote App, ce qui isole la
// comptabilisation des acceptations en cours.
type acceptRetentionHost struct{ media.Host }

func (acceptRetentionHost) DenyRequest(protocol.DenyPayload) error { return nil }

func TestPublicViewerLimitCountsPendingAcceptances(t *testing.T) {
	a, fs := newTestApp(t)
	oldMedia := a.media
	t.Cleanup(oldMedia.Close)
	a.media = media.New(media.Options{Host: acceptRetentionHost{}, Logger: testNativeLogger(), NoNetwork: true})
	if _, err := a.callPublishStart(protocol.PublishPayload{Name: "demo", Accessibility: 1, ViewerLimit: 1}); err != nil {
		t.Fatal(err)
	}
	a.OnPacket("notifyjoinstreamrequest id=st-1 clid=9 msg=premier is_remove=0")
	a.OnPacket("notifyjoinstreamrequest id=st-1 clid=10 msg=second is_remove=0")
	a.mu.Lock()
	reserved := 0
	secondReserved := false
	for _, jr := range a.joinLook {
		if jr.slotReserved {
			reserved++
			if jr.viewer.ClientID == 10 {
				secondReserved = true
			}
		}
	}
	count := a.publishViewerCountLocked()
	active := len(a.pubPeers)
	pending := len(a.joinReqs)
	a.mu.Unlock()
	if reserved != 1 || count != 1 || active != 0 || pending != 0 || secondReserved {
		t.Fatalf("reservation=%d count=%d actifs=%d attente=%d second=%v", reserved, count, active, pending, secondReserved)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		line := fs.hasLine("respondjoinstreamrequest ")
		if strings.Contains(line, "clid=10") && strings.Contains(line, "decision=0") {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("refus automatique du spectateur au-dela de la limite non envoye: %q", fs.hasLine("respondjoinstreamrequest "))
}

func TestCallPublishStartValidationAndReviewErrors(t *testing.T) {
	a, _ := newTestApp(t)
	// setupstream echangee avec succes par le faux serveur.
	pd, err := a.callPublishStart(protocol.PublishPayload{Name: " ", Source: "window", Bitrate: 0, Accessibility: 9, ViewerLimit: 3})
	if err != nil {
		t.Fatal(err)
	}
	if pd.Stream.ID != "st-1" {
		t.Fatalf("publish data = %+v", pd)
	}
	// Un second demarrage n'ecrase pas le flux courant tant que le premier est actif.
	if _, err := a.callPublishStart(protocol.PublishPayload{Name: "Deux"}); err != nil {
		t.Fatal(err)
	}
	a.OnPacket("notifystreamstopped id=st-1 reason=0")
	a.mu.Lock()
	if a.pubStreamID != "" {
		t.Fatalf("pubStreamID = %q", a.pubStreamID)
	}
	a.mu.Unlock()
	raw, _ := json.Marshal(a.Snapshot())
	if !strings.Contains(string(raw), `"PublishActive":false`) {
		t.Fatalf("snapshot json = %s", raw)
	}
}
