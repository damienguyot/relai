package native

import (
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"relai/helper/internal/config"
	"relai/helper/internal/media"
	"relai/helper/internal/protocol"
)

type coverNotifier struct {
	notify atomic.Int32
	frames atomic.Int32
}

func (c *coverNotifier) Notify()      { c.notify.Add(1) }
func (c *coverNotifier) NotifyFrame() { c.frames.Add(1) }

func testNativeLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestCoverCoreHelpersAndCallbacks(t *testing.T) {
	in := []config.ICEServer{{URLs: []string{"stun:x"}, Username: "u", Credential: "p"}}
	got := toMediaICEServers(in)
	if len(got) != 1 || got[0].URLs[0] != "stun:x" || got[0].Username != "u" || got[0].Credential != "p" {
		t.Fatalf("toMediaICEServers = %+v", got)
	}
	a := New(Options{Send: func(string) int { return 0 }})
	t.Cleanup(a.Close)
	ui := &coverNotifier{}
	a.AttachUI(ui)
	a.Configure(config.Config{Volume: 250})
	if p := a.Preferences(); p.Volume != 100 {
		t.Fatalf("volume = %d", p.Volume)
	}
	a.onMediaChange()
	a.onFrame()
	if ui.notify.Load() < 1 || ui.frames.Load() != 1 {
		t.Fatalf("notifications = %d/%d", ui.notify.Load(), ui.frames.Load())
	}
	a.AttachUI(nil)
	a.notifyUI()
	a.onFrame()
	// Reconnexion : les cartes clients/flux de l'ancienne session sont purgees.
	a.OnConnected(2)
	a.mu.Lock()
	a.clients[5] = "Bob"
	a.streams["st"] = protocol.Stream{ID: "st"}
	a.streaming[6] = true
	a.mu.Unlock()
	a.OnConnected(2)
	a.mu.Lock()
	if len(a.clients) != 0 || len(a.streams) != 0 || a.streaming[6] {
		t.Fatal("etat de session non purge a la reconnexion")
	}
	a.mu.Unlock()
}

func TestCoverOnConnectedDiscoversPendingStreamingClients(t *testing.T) {
	a, fs := newRawTestApp(t)
	a.OnPacket("notifyclientupdated clid=7 client_is_streaming=1")
	a.OnConnected(1)
	deadline := time.Now().Add(2 * time.Second)
	for fs.hasLine("requeststreaminfo ") == "" && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if fs.hasLine("requeststreaminfo ") == "" {
		t.Fatal("requeststreaminfo non envoye pour le client deja en stream")
	}
}

func TestCoverDiscoverSendErrorCleansAsked(t *testing.T) {
	a := New(Options{
		Logger:      testNativeLogger(),
		Preferences: config.Default(),
		Send:        func(string) int { return 3 },
	})
	t.Cleanup(a.Close)
	a.OnConnected(1)
	a.discover(9)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		asked := a.asked[9]
		a.mu.Unlock()
		if !asked {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("asked non nettoye apres echec d'envoi")
}

func TestCoverErrorLinesAndSendCmdFailures(t *testing.T) {
	a, _ := newTestApp(t)
	a.onErrorLine(map[string]string{})
	a.onErrorLine(map[string]string{"return_code": "bad"})
	a.onErrorLine(map[string]string{"return_code": "999"})

	full := make(chan cmdResult, 1)
	full <- cmdResult{}
	a.mu.Lock()
	a.pending[7] = &pendingCmd{ch: full}
	a.pending[8] = &pendingCmd{waitNote: "notifystreamstarted", ch: make(chan cmdResult, 1)}
	a.mu.Unlock()
	a.onErrorLine(map[string]string{"return_code": "7", "id": "5", "msg": "boom"})
	a.onErrorLine(map[string]string{"return_code": "8"})
	a.mu.Lock()
	if _, ok := a.pending[7]; ok {
		t.Fatal("pending 7 non supprime")
	}
	if p8 := a.pending[8]; p8 == nil || !p8.hasErr || p8.err != nil {
		t.Fatalf("pending 8 = %+v", p8)
	}
	delete(a.pending, 8)
	a.mu.Unlock()

	a.onNotificationWithRC("notifystreaminfo", map[string]string{})
	a.onNotificationWithRC("notifystreaminfo", map[string]string{"return_code": "bad"})
	a.onNotificationWithRC("notifystreaminfo", map[string]string{"return_code": "555"})
	a.mu.Lock()
	a.pending[10] = &pendingCmd{waitNote: "autre", ch: make(chan cmdResult, 1)}
	a.pending[11] = &pendingCmd{waitNote: "notifystreamstarted", hasErr: true, ch: full}
	a.pending[12] = &pendingCmd{waitNote: "notifystreamstarted", ch: make(chan cmdResult, 1)}
	a.mu.Unlock()
	a.onNotificationWithRC("notifystreamstarted", map[string]string{"return_code": "10"})
	a.onNotificationWithRC("notifystreamstarted", map[string]string{"return_code": "11"})
	a.onNotificationWithRC("notifystreamstarted", map[string]string{"return_code": "12"})
	a.mu.Lock()
	if _, ok := a.pending[10]; !ok {
		t.Fatal("pending 10 supprime malgre waitNote different")
	}
	if _, ok := a.pending[12]; !ok {
		t.Fatal("pending 12 resolu sans erreur")
	}
	delete(a.pending, 10)
	delete(a.pending, 12)
	a.mu.Unlock()

	sendFail := New(Options{
		Logger:      testNativeLogger(),
		Preferences: config.Default(),
		Send:        func(string) int { return 7 },
	})
	t.Cleanup(sendFail.Close)
	sendFail.OnConnected(1)
	if _, err := sendFail.sendCmd("cmd", "", time.Second); err == nil || !strings.Contains(err.Error(), "envoi commande") {
		t.Fatalf("sendCmd echec envoi = %v", err)
	}
	sendTimeout := New(Options{
		Logger:      testNativeLogger(),
		Preferences: config.Default(),
		Send:        func(string) int { return 0 },
	})
	t.Cleanup(sendTimeout.Close)
	sendTimeout.OnConnected(1)
	if _, err := sendTimeout.sendCmd("cmd arg", "", 10*time.Millisecond); err == nil || !strings.Contains(err.Error(), "delai depasse") {
		t.Fatalf("sendCmd timeout = %v", err)
	}
	// Lignes non-notification et enregistrements batches vides.
	a.OnPacket("clientlist foo=1")
	a.OnPacket("notifyclientupdated clid=3 client_is_streaming=0||")
	a.OnPacket("")
}

func TestCoverWireEscapesAndCommands(t *testing.T) {
	if name, params := parseLine(""); name != "" || len(params) != 0 {
		t.Fatalf("parseLine vide = %q %v", name, params)
	}
	if name, _ := parseLine(" leading=1"); name != "" {
		t.Fatalf("parseLine espace = %q", name)
	}
	if isCommandName("") || isCommandName("bad-name") || !isCommandName("cmd_1") {
		t.Fatal("isCommandName incorrect")
	}
	in := `\a\b\f\n\r\t\v\/\\\p\s\x\`
	want := "\a\b\f\n\r\t\v/\\| x\\"
	if got := unescapeTS3(in); got != want {
		t.Fatalf("unescapeTS3 = %q, attendu %q", got, want)
	}
	got := buildCommand("cmd", [2]string{"-flag", ""}, [2]string{"v", "\a\b\f\n\r\t\v\x01 \x7f"})
	if !strings.HasPrefix(got, "cmd -flag v=") {
		t.Fatalf("buildCommand = %q", got)
	}
	for _, esc := range []string{`\a`, `\b`, `\f`, `\n`, `\r`, `\t`, `\v`} {
		if !strings.Contains(got, esc) {
			t.Fatalf("buildCommand sans %s: %q", esc, got)
		}
	}
	lines := splitLines("\x01\x02abc\r\n\x7fdef\x00ghi")
	if len(lines) != 3 || lines[0] != "abc" || lines[1] != "def" || lines[2] != "ghi" {
		t.Fatalf("splitLines = %q", lines)
	}
}

func TestCoverCallDispatchErrorsAndValidation(t *testing.T) {
	a, fs := newTestApp(t)
	if boolInt(true) != "1" || boolInt(false) != "0" {
		t.Fatal("boolInt incorrect")
	}
	if err := a.callUpdateStream(protocol.UpdatePublishPayload{Name: "x"}); err == nil {
		t.Fatal("callUpdateStream sans flux doit echouer")
	}

	var scripted *App
	scripted = New(Options{
		Logger:      testNativeLogger(),
		Preferences: config.Default(),
		Send: func(line string) int {
			rc := rcOf(t, line)
			scripted.OnPacket("notifystreamstarted clid=1 name=x return_code=" + rc + "\nerror id=0 msg=ok return_code=" + rc)
			return 0
		},
	})
	t.Cleanup(scripted.Close)
	scripted.OnConnected(1)
	if _, err := scripted.callPublishStart(testPublishPayload("Sans id", 1, 0)); err == nil || !strings.Contains(err.Error(), "flux sans identifiant") {
		t.Fatalf("publishStart sans id = %v", err)
	}

	// Cas nominal avec differents types de source et valeurs par defaut.
	if _, err := a.callPublishStart(protocol.PublishPayload{Source: "window"}); err != nil {
		t.Fatal(err)
	}
	if line := lastLine(fs, "setupstream "); !strings.Contains(line, "type=3") || !strings.Contains(line, "bitrate=2500000") ||
		!strings.Contains(line, "accessibility=1") || !strings.Contains(line, "name=Partage\\sd'ecran") {
		t.Fatalf("setupstream = %q", line)
	}
	if _, err := a.callPublishStart(protocol.PublishPayload{Name: "Cam", Source: "camera", Bitrate: 1000, Accessibility: 2}); err != nil {
		t.Fatal(err)
	}
	if line := lastLine(fs, "setupstream "); !strings.Contains(line, "type=1") || !strings.Contains(line, "accessibility=2") {
		t.Fatalf("setupstream camera = %q", line)
	}
	if err := a.callPublishStop(); err != nil {
		t.Fatal(err)
	}
	// callUpdateStream sans debit n'ajoute pas bitrate.
	if _, err := a.callPublishStart(testPublishPayload("Maj", 1, 0)); err != nil {
		t.Fatal(err)
	}
	if err := a.callUpdateStream(protocol.UpdatePublishPayload{Name: "Maj", Accessibility: 2, ViewerLimit: 3}); err != nil {
		t.Fatal(err)
	}
	if line := lastLine(fs, "updatestream "); strings.Contains(line, "bitrate=") {
		t.Fatalf("updatestream sans bitrate = %q", line)
	}
}

func lastLine(fs *fakeServer, prefix string) string {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	for i := len(fs.lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(fs.lines[i], prefix) {
			return fs.lines[i]
		}
	}
	return ""
}

func TestCoverCallsAcceptCandidateWatchAndAnswer(t *testing.T) {
	a, fs := newTestApp(t)
	a.mu.Lock()
	a.pubStreamID = "st-pub"
	a.joinLook["bad"] = joinReq{}
	a.mu.Unlock()
	if _, err := a.callAccept(protocol.AcceptPayload{RequestID: "bad"}); err == nil {
		t.Fatal("acceptRequest invalide doit echouer")
	}
	a.mu.Lock()
	if _, ok := a.joinLook["bad"]; ok {
		t.Fatal("demande invalide non nettoyee")
	}
	a.mu.Unlock()
	// Echec d'envoi de respondjoinstreamrequest : erreur propagee et entree supprimee.
	fail := New(Options{
		Logger:      testNativeLogger(),
		Preferences: config.Default(),
		Send:        func(string) int { return 4 },
	})
	t.Cleanup(fail.Close)
	fail.OnConnected(1)
	fail.mu.Lock()
	fail.pubStreamID = "st"
	fail.joinLook["r1"] = joinReq{streamID: "st", viewer: protocol.Viewer{ClientID: 7}, slotReserved: true}
	fail.mu.Unlock()
	if _, err := fail.callAccept(protocol.AcceptPayload{RequestID: "r1", Offer: "o"}); err == nil {
		t.Fatal("acceptRequest doit propager l'erreur d'envoi")
	}
	fail.mu.Lock()
	if _, ok := fail.joinLook["r1"]; ok {
		t.Fatal("joinLook non nettoye apres echec")
	}
	if count := fail.publishViewerCountLocked(); count != 0 {
		t.Fatalf("reservation non liberee apres echec: %d", count)
	}
	fail.mu.Unlock()

	cj := candidateJSON(protocol.IceCandidate{Candidate: "cand", SDPMid: ptrString("0"), SDPMLineIndex: ptrU16(1)})
	if !strings.Contains(cj, `"cmd":"iceCandidate"`) || !strings.Contains(cj, `"sdp":"cand"`) {
		t.Fatalf("candidateJSON = %s", cj)
	}
	a.mu.Lock()
	a.pubPeers["c7"] = 7
	a.mu.Unlock()
	if err := a.callPublishCandidate(protocol.PeerCandidatePayload{PeerID: "c7", Candidate: protocol.IceCandidate{Candidate: "c"}}); err != nil {
		t.Fatal(err)
	}
	if fs.hasLine("streamsignaling ") == "" {
		t.Fatal("streamsignaling non envoye")
	}

	// callWatch echec sendCmd nettoie l'etat.
	fail.mu.Lock()
	fail.streams["st-w"] = protocol.Stream{ID: "st-w", ClientID: 5, Name: "W"}
	fail.mu.Unlock()
	if _, err := fail.callWatch(protocol.WatchPayload{ID: "st-w"}); err == nil {
		t.Fatal("watch doit echouer si l'envoi echoue")
	}
	fail.mu.Lock()
	if fail.viewStreamID != "" || len(fail.watchWait) != 0 {
		t.Fatalf("etat watch non nettoye: %q %d", fail.viewStreamID, len(fail.watchWait))
	}
	fail.mu.Unlock()

	newWatchApp := func(t *testing.T, response string) *App {
		var app *App
		app = New(Options{
			Logger:      testNativeLogger(),
			Preferences: config.Default(),
			Send: func(line string) int {
				rc := rcOf(t, line)
				app.OnPacket("error id=0 msg=ok return_code=" + rc)
				if strings.HasPrefix(line, "joinstreamrequest ") && !strings.Contains(line, "is_remove=1") && response != "" {
					go app.OnPacket(response)
				}
				return 0
			},
		})
		t.Cleanup(app.Close)
		app.OnConnected(1)
		return app
	}
	app := newWatchApp(t, "notifyrespondjoinstreamrequest id=st-w clid=5 decision=1 offer=offre msg=ok")
	app.mu.Lock()
	app.streams["st-w"] = protocol.Stream{ID: "st-w", ClientID: 5}
	app.mu.Unlock()
	wd, err := app.callWatch(protocol.WatchPayload{ID: "st-w", Message: "salut"})
	if err != nil || wd.Offer != "offre" {
		t.Fatalf("watch succes = %+v err=%v", wd, err)
	}
	// Refus avec message vide : texte par defaut.
	refused := newWatchApp(t, "notifyrespondjoinstreamrequest id=st-r clid=5 decision=0 msg=")
	refused.mu.Lock()
	refused.streams["st-r"] = protocol.Stream{ID: "st-r", ClientID: 5, Name: "R"}
	refused.mu.Unlock()
	if _, err := refused.callWatch(protocol.WatchPayload{ID: "st-r"}); err == nil || !strings.Contains(err.Error(), "refuse") {
		t.Fatalf("watch refuse = %v", err)
	}
	// Timeout de reponse puis annulation.
	oldTimeout := watchResponseTimeout
	watchResponseTimeout = 20 * time.Millisecond
	t.Cleanup(func() { watchResponseTimeout = oldTimeout })
	timedOut := newWatchApp(t, "")
	timedOut.mu.Lock()
	timedOut.streams["st-t"] = protocol.Stream{ID: "st-t", ClientID: 5, Name: "T"}
	timedOut.mu.Unlock()
	if _, err := timedOut.callWatch(protocol.WatchPayload{ID: "st-t"}); err == nil || !strings.Contains(err.Error(), "sans reponse") {
		t.Fatalf("watch timeout = %v", err)
	}

	// Reponse de visionnage isolee pour couvrir le chemin direct.
	ch := make(chan watchResult, 1)
	a.mu.Lock()
	a.watchWait["st-direct"] = ch
	a.streams["st-direct"] = protocol.Stream{ID: "st-direct", Name: "Direct"}
	a.mu.Unlock()
	a.OnPacket("notifyrespondjoinstreamrequest id=st-direct clid=5 decision=1 offer=o msg=ok")
	if res := <-ch; res.offer != "o" || res.name != "Direct" {
		t.Fatalf("watchResult = %+v", res)
	}
	chRef := make(chan watchResult, 1)
	a.mu.Lock()
	a.watchWait["st-ref"] = chRef
	a.mu.Unlock()
	a.OnPacket("notifyrespondjoinstreamrequest id=st-ref clid=5 decision=1 offer= msg=")
	if res := <-chRef; res.err == nil || !strings.Contains(res.err.Error(), "refuse") {
		t.Fatalf("refus = %+v", res)
	}
	a.OnPacket("notifyrespondjoinstreamrequest id=absent clid=5 decision=1 offer=x")
	a.OnPacket("notifyrespondjoinstreamrequest clid=5 decision=1 offer=x")

	// callAnswer / callViewCandidate / callLeave avec etat de visionnage.
	a.mu.Lock()
	a.viewStreamID = "st-v"
	a.viewPeer = 5
	a.streams["st-l"] = protocol.Stream{ID: "st-l", ClientID: 5}
	a.mu.Unlock()
	if err := a.callAnswer(protocol.AnswerPayload{SDP: "sdp"}); err != nil {
		t.Fatal(err)
	}
	if err := a.callViewCandidate(protocol.CandidatePayload{Candidate: protocol.IceCandidate{Candidate: "c"}}); err != nil {
		t.Fatal(err)
	}
	if err := a.callLeave(protocol.IDPayload{ID: "st-l"}); err != nil {
		t.Fatal(err)
	}
	if jsonString(`a"b`) != `"a\"b"` {
		t.Fatalf("jsonString = %s", jsonString(`a"b`))
	}
}

func ptrString(s string) *string { return &s }
func ptrU16(v uint16) *uint16    { return &v }

func TestCoverEventsBranches(t *testing.T) {
	a, fs := newTestApp(t)
	a.OnPacket("notifystreaminfo session_id=st-sess clid=5 name=Sess type=2 audio=0 access=2 mode=1 bitrate=1 viewer_limit=0 viewer=1")
	a.OnPacket("notifystreaminfo clid=5 name=NoId")
	a.OnPacket("notifystreaminfo id=st-bad clid=abc name=X type=abc accessibility=abc mode=1 audio=1")
	a.OnPacket("notifystreamstopped")
	// Arret d'un flux regarde avec un waiter dont le canal est plein.
	fullWatch := make(chan watchResult, 1)
	fullWatch <- watchResult{}
	a.mu.Lock()
	a.viewStreamID = "st-v"
	a.viewPeer = 5
	a.viewName = "V"
	a.watchWait["st-v"] = fullWatch
	a.mu.Unlock()
	a.OnPacket("notifystreamstopped id=st-v reason=0")
	a.mu.Lock()
	if a.viewStreamID != "" || a.viewPeer != 0 || a.viewName != "" {
		t.Fatal("etat visionnage non purge a l'arret du flux")
	}
	a.mu.Unlock()

	// Client enter/updated/leave.
	a.OnPacket("notifycliententerview clid=0")
	a.mu.Lock()
	a.streams["st-n"] = protocol.Stream{ID: "st-n", ClientID: 7, Streamer: "old"}
	a.mu.Unlock()
	a.OnPacket("notifycliententerview clid=7 client_nickname=New client_is_streaming=0")
	a.mu.Lock()
	if a.clients[7] != "New" {
		t.Fatalf("nickname = %q", a.clients[7])
	}
	if _, ok := a.streams["st-n"]; ok {
		t.Fatal("flux d'un client non streaming conserve")
	}
	a.mu.Unlock()
	a.OnPacket("notifyclientupdated clid=0")
	a.OnPacket("notifyclientupdated clid=5")
	a.mu.Lock()
	a.streams["st-u"] = protocol.Stream{ID: "st-u", ClientID: 5}
	a.mu.Unlock()
	a.OnPacket("notifyclientupdated clid=5 client_is_streaming=0")
	a.mu.Lock()
	if _, ok := a.streams["st-u"]; ok {
		t.Fatal("flux non retire apres streaming=0")
	}
	a.pubPeers["c5"] = 5
	a.joinReqs["r5"] = joinReq{viewer: protocol.Viewer{ClientID: 5}}
	a.joinOrder = []string{"r5"}
	a.joinLook["r5"] = joinReq{viewer: protocol.Viewer{ClientID: 5}}
	a.viewPeer = 5
	a.viewStreamID = "st-v5"
	a.mu.Unlock()
	a.OnPacket("notifyclientleftview clid=5 reasonid=8")
	a.OnPacket("notifyclientleftview clid=0")
	a.mu.Lock()
	if len(a.pubPeers) != 0 || len(a.joinReqs) != 0 || len(a.joinLook) != 0 || a.viewStreamID != "" {
		t.Fatal("nettoyage client parti incomplet")
	}
	a.mu.Unlock()

	// Demandes de visionnage.
	a.mu.Lock()
	a.pubStreamID = "st-pub"
	a.pubAccess = 1
	a.pubViewerLimit = 0
	a.mu.Unlock()
	a.OnPacket("notifyjoinstreamrequest id=st-pub clid=0")
	a.OnPacket("notifyjoinstreamrequest id=autre clid=7")
	a.mu.Lock()
	a.pubPeers["c7"] = 7
	a.joinReqs["r7"] = joinReq{viewer: protocol.Viewer{ClientID: 7}}
	a.joinOrder = []string{"r7"}
	a.joinLook["r7"] = joinReq{viewer: protocol.Viewer{ClientID: 7}}
	a.mu.Unlock()
	a.OnPacket("notifyjoinstreamrequest id=st-pub clid=7 is_remove=1")
	a.mu.Lock()
	a.pubPeers["c8"] = 8
	a.joinReqs["r9"] = joinReq{viewer: protocol.Viewer{ClientID: 9}}
	a.pubAccess = 1
	a.pubViewerLimit = 1
	a.pubPeers["c10"] = 10
	a.mu.Unlock()
	a.OnPacket("notifyjoinstreamrequest id=st-pub clid=8 msg=x is_remove=0")
	a.OnPacket("notifyjoinstreamrequest id=st-pub clid=9 msg=x is_remove=0")
	a.OnPacket("notifyjoinstreamrequest id=st-pub clid=11 msg=x is_remove=0")
	deadline := time.Now().Add(2 * time.Second)
	for fs.countLines("respondjoinstreamrequest ") == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if fs.countLines("respondjoinstreamrequest ") == 0 {
		t.Fatal("refus automatique non envoye")
	}
	if joinDecision(1, 0, 5) != joinAccept || joinDecision(2, 0, 0) != joinPending ||
		joinDecision(1, 1, 1) != joinDeny {
		t.Fatal("joinDecision incorrect")
	}
	a.mu.Lock()
	if id, ok := a.joinReqsByViewerLocked(9); !ok || id != "r9" {
		t.Fatalf("joinReqsByViewerLocked joinReqs = %q %v", id, ok)
	}
	delete(a.joinReqs, "r9")
	a.joinLook["rx"] = joinReq{viewer: protocol.Viewer{ClientID: 21}}
	a.joinLook["ry"] = joinReq{viewer: protocol.Viewer{ClientID: 22}}
	if id, ok := a.joinReqsByViewerLocked(22); !ok || id != "ry" {
		t.Fatalf("joinReqsByViewerLocked joinLook = %q %v", id, ok)
	}
	if _, ok := a.joinReqsByViewerLocked(999); ok {
		t.Fatal("joinReqsByViewerLocked doit renvoyer false")
	}
	a.mu.Unlock()

	// Signalisation de visionnage.
	a.mu.Lock()
	a.viewStreamID = "st-vsig"
	a.viewPeer = 5
	a.mu.Unlock()
	a.OnPacket(`notifystreamsignaling id=st-vsig clid=5 json={"cmd":"iceCandidate","args":{"sdp":"c","mid":"0","mLine":0}}`)
	a.OnPacket(`notifystreamsignaling id=st-vsig clid=5 json={"cmd":"offer","args":{"offer":"v=0"}}`)
	// Client de flux parti et fin de visionnage.
	a.mu.Lock()
	a.viewStreamID = "st-vleft"
	a.viewPeer = 1
	a.mu.Unlock()
	a.OnPacket("notifystreamclientleft id=st-vleft clid=1")
	a.OnPacket("notifystreamclientleft id=st-vleft clid=0")
	a.mu.Lock()
	if a.viewStreamID != "" || a.viewPeer != 0 {
		t.Fatal("etat visionnage conserve apres depart")
	}
	a.mu.Unlock()

	// Callback refus avec message fourni.
	ch := make(chan watchResult, 1)
	a.mu.Lock()
	a.watchWait["st-msg"] = ch
	a.mu.Unlock()
	a.OnPacket("notifyrespondjoinstreamrequest id=st-msg clid=5 decision=0 msg=occup\xc3\xa9")
	if res := <-ch; res.err == nil || !strings.Contains(res.err.Error(), "occup\xc3\xa9") {
		t.Fatalf("refus avec message = %+v", res)
	}
}

func TestCoverAppActionsAndSnapshot(t *testing.T) {
	a, _ := newTestApp(t)
	a.OnPacket("notifycliententerview clid=5 client_nickname=Bob")
	a.OnPacket("notifystreamstarted id=st-a clid=5 name=Live type=2 bitrate=1 accessibility=1 mode=1 viewer_limit=0 viewer=2 audio=1")
	a.OnPacket("notifystreamstarted id=st-b clid=6 name=Autre type=2 bitrate=1 accessibility=1 mode=1 viewer_limit=0 viewer=0 audio=1")
	snap := a.Snapshot()
	if len(snap.Streams) != 2 {
		t.Fatalf("snapshot streams = %+v", snap.Streams)
	}
	labels := map[string]string{}
	for _, st := range snap.Streams {
		labels[st.Name] = st.Label
	}
	if !strings.Contains(labels["Live"], "Live - Bob (2)") {
		t.Fatalf("label Live = %q", labels["Live"])
	}
	if !strings.Contains(labels["Autre"], "client 6") {
		t.Fatalf("fallback streamer = %q", labels["Autre"])
	}
	a.WithFrame(func(*media.Frame) {})
	_ = a.VideoInfo()

	// OnWatch/OnLeave sur une session non connectee : pas de goroutine WebRTC.
	idle := New(Options{Logger: testNativeLogger(), Preferences: config.Default(), Send: func(string) int { return 0 }})
	t.Cleanup(idle.Close)
	idle.AttachUI(&coverNotifier{})
	idle.OnWatch("absent")
	idle.OnLeave()

	// OnShare connecte : le partage echoue proprement si l'envoi TS6 echoue.
	share := New(Options{Logger: testNativeLogger(), Preferences: config.Default(), Send: func(string) int { return 1 }})
	t.Cleanup(share.Close)
	share.OnConnected(1)
	share.OnShare(media.PublishOptions{Name: "  un   nom  ", Source: media.CaptureSource{Kind: "screen"}})
	deadline := time.Now().Add(2 * time.Second)
	for share.Snapshot().PublishStatus == "Demarrage..." && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	share.OnStopShare()
	share.OnTogglePause()
	share.OnSetSound(false)

	// OnUpdateStream connecte : valeurs bornees et erreurs de mise a jour locales.
	upd := newReplyTestApp(t)
	upd.OnConnected(1)
	upd.mu.Lock()
	upd.pubStreamID = "st-upd"
	upd.mu.Unlock()
	upd.OnUpdateStream(protocol.UpdatePublishPayload{
		Name: "  ", Accessibility: 9, ViewerLimit: -2, Bitrate: -5, FPS: 121, Resolution: "720p",
	})
	upd.mu.Lock()
	acc, limit := upd.pubAccess, upd.pubViewerLimit
	upd.mu.Unlock()
	if acc != 1 || limit != 0 {
		t.Fatalf("bornes update = %d/%d", acc, limit)
	}
	failUpd := New(Options{Logger: testNativeLogger(), Preferences: config.Default(), Send: func(string) int { return 2 }})
	t.Cleanup(failUpd.Close)
	failUpd.OnConnected(1)
	failUpd.mu.Lock()
	failUpd.pubStreamID = "st-fail"
	failUpd.mu.Unlock()
	failUpd.OnUpdateStream(protocol.UpdatePublishPayload{Name: "ok", Accessibility: 2, ViewerLimit: 1, Bitrate: 1000})

	// Acceptation d'une demande locale.
	accApp := newReplyTestApp(t)
	accApp.OnConnected(1)
	accApp.mu.Lock()
	accApp.pubStreamID = "st-acc"
	accApp.joinReqs["r1"] = joinReq{streamID: "st-acc", viewer: protocol.Viewer{ClientID: 7, Nickname: "Bob"}}
	accApp.joinOrder = []string{"r1"}
	accApp.mu.Unlock()
	accApp.OnAccept("r1")
	accApp.mu.Lock()
	if len(accApp.joinReqs) != 0 || len(accApp.joinOrder) != 0 {
		t.Fatal("demande non retiree apres acceptation")
	}
	accApp.mu.Unlock()
}

func newReplyTestApp(t *testing.T) *App {
	t.Helper()
	var app *App
	app = New(Options{
		Logger:      testNativeLogger(),
		Preferences: config.Default(),
		Send: func(line string) int {
			rc := rcOf(t, line)
			app.OnPacket("error id=0 msg=ok return_code=" + rc)
			return 0
		},
	})
	t.Cleanup(app.Close)
	return app
}
