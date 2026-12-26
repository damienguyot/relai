package native

import (
	"io"
	"log/slog"
	"strings"
	"testing"

	"relai/helper/internal/config"
	"relai/helper/internal/protocol"
)

func testPublishPayload(name string, access, limit int) protocol.PublishPayload {
	return protocol.PublishPayload{Name: name, Source: "screen", Bitrate: 800000, Accessibility: access, ViewerLimit: limit}
}

func testUpdatePayload(access, limit, bitrate int) protocol.UpdatePublishPayload {
	return protocol.UpdatePublishPayload{Name: "Nouveau  nom", Accessibility: access, ViewerLimit: limit, Bitrate: bitrate}
}

func TestSnapshotCarriesSelfClientID(t *testing.T) {
	a, _ := newTestApp(t)
	a.OnConnected(46)
	if snap := a.Snapshot(); snap.SelfClientID != 46 {
		t.Fatalf("selfClientId snapshot = %d, attendu 46", snap.SelfClientID)
	}
}

func TestSnapshotStreamItemExposesName(t *testing.T) {
	a, _ := newTestApp(t)
	a.OnPacket("notifystreaminfo id=st-n clid=7 name=Mon\\sflux type=2 bitrate=500000 accessibility=1 mode=1 viewer_limit=0 viewer=0 audio=1")
	snap := a.Snapshot()
	if len(snap.Streams) != 1 || snap.Streams[0].Name != "Mon flux" {
		t.Fatalf("streams = %+v", snap.Streams)
	}
}

func TestOnStreamStartedCallbackOnlyForNewRemoteStream(t *testing.T) {
	started := 0
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := New(Options{Logger: logger, Preferences: config.Default(), OnStreamStarted: func() { started++ }})
	t.Cleanup(a.Close)
	a.OnConnected(1)

	a.OnPacket("notifystreamstarted id=remote-1 clid=5 name=Live type=2 bitrate=500000 accessibility=1 mode=1 viewer_limit=0 audio=1 return_code=1")
	if started != 1 {
		t.Fatalf("started = %d, attendu 1", started)
	}
	// Les mises a jour du meme flux ne rejouent pas le son.
	a.OnPacket("notifystreaminfo id=remote-1 clid=5 name=Live2 type=2 bitrate=500000 accessibility=1 mode=1 viewer_limit=0 viewer=0 audio=1")
	if started != 1 {
		t.Fatalf("started apres info = %d", started)
	}
	a.OnPacket("notifystreamstarted id=remote-2 clid=6 name=Autre type=2 bitrate=500000 accessibility=1 mode=1 viewer_limit=0 audio=1")
	if started != 2 {
		t.Fatalf("started apres second flux = %d, attendu 2", started)
	}
	// Le flux local ne declenche pas le son via la notification brute ;
	// il est joue une seule fois dans callPublishStart apres confirmation.
	a.OnPacket("notifystreamstarted id=self-1 clid=1 name=Moi type=2 bitrate=500000 accessibility=1 mode=1 viewer_limit=0 audio=1")
	if started != 2 {
		t.Fatalf("flux local a declenche le son: %d", started)
	}
	// Un flux termine puis relance rejoue le son.
	a.OnPacket("notifystreamstopped id=remote-1 reason=0")
	a.OnPacket("notifystreamstarted id=remote-1 clid=5 name=Live type=2 bitrate=500000 accessibility=1 mode=1 viewer_limit=0 audio=1")
	if started != 3 {
		t.Fatalf("relance started = %d, attendu 3", started)
	}
}

func TestOnStreamStartedFiresAfterConfirmedLocalPublish(t *testing.T) {
	started := 0
	a, fs := newTestApp(t)
	a.mu.Lock()
	a.onStreamStarted = func() { started++ }
	a.mu.Unlock()
	if _, err := a.callPublishStart(testPublishPayload("Mon flux", 1, 0)); err != nil {
		t.Fatal(err)
	}
	if started != 1 {
		t.Fatalf("callback apres confirmation = %d, attendu 1", started)
	}
	if line := fs.hasLine("setupstream "); line == "" {
		t.Fatal("setupstream non envoye")
	}
	a.OnPacket("notifystreamstopped id=st-1 reason=0")
	// Hors connexion, setupstream echoue et le son ne doit pas etre joue.
	a.OnDisconnected()
	if _, err := a.callPublishStart(testPublishPayload("Mon flux", 1, 0)); err == nil {
		t.Fatal("publishStart sans connexion doit echouer")
	}
	if started != 1 {
		t.Fatalf("callback apres echec = %d, attendu 1", started)
	}
}

func TestOnStreamStoppedCallbackRemoteAndLocal(t *testing.T) {
	stopped := 0
	a, _ := newTestApp(t)
	a.mu.Lock()
	a.onStreamStoppedCB = func() { stopped++ }
	a.mu.Unlock()

	a.OnPacket("notifystreamstarted id=remote-1 clid=5 name=Live type=2 bitrate=500000 accessibility=1 mode=1 viewer_limit=0 audio=1")
	a.OnPacket("notifystreamstopped id=remote-1 reason=0")
	if stopped != 1 {
		t.Fatalf("stopped notification = %d, attendu 1", stopped)
	}
	// Une seconde notification du meme flux ou un flux inconnu ne rejoue pas le son.
	a.OnPacket("notifystreamstopped id=remote-1 reason=0")
	a.OnPacket("notifystreamstopped id=inconnu reason=0")
	if stopped != 1 {
		t.Fatalf("doublon/inconnu stopped = %d", stopped)
	}
	// client_is_streaming=0 retire le flux distant et declenche le son une fois.
	a.OnPacket("notifystreamstarted id=remote-2 clid=6 name=Autre type=2 bitrate=500000 accessibility=1 mode=1 viewer_limit=0 audio=1")
	a.OnPacket("notifyclientupdated clid=6 client_is_streaming=0")
	if stopped != 2 {
		t.Fatalf("stopped client_is_streaming=0 = %d, attendu 2", stopped)
	}
	a.OnPacket("notifyclientupdated clid=6 client_is_streaming=0")
	if stopped != 2 {
		t.Fatalf("stopped client_is_streaming=0 repete = %d", stopped)
	}
	// Depart d'un client streameur.
	a.OnPacket("notifycliententerview clid=7 client_nickname=Bob client_is_streaming=1")
	a.OnPacket("notifystreamstarted id=remote-3 clid=7 name=BobLive type=2 bitrate=500000 accessibility=1 mode=1 viewer_limit=0 audio=1")
	a.OnPacket("notifyclientleftview clid=7 reasonid=8")
	if stopped != 3 {
		t.Fatalf("stopped depart client = %d, attendu 3", stopped)
	}

	// Notre propre partage : le son d'arret est joue une seule fois a l'arret confirme.
	local, _ := newTestApp(t)
	local.mu.Lock()
	local.onStreamStoppedCB = func() { stopped++ }
	local.mu.Unlock()
	if _, err := local.callPublishStart(testPublishPayload("Mon flux", 1, 0)); err != nil {
		t.Fatal(err)
	}
	if err := local.callPublishStop(); err != nil {
		t.Fatal(err)
	}
	if stopped != 4 {
		t.Fatalf("stopped apres arret local = %d, attendu 4", stopped)
	}
	local.OnPacket("notifystreamstopped id=st-1 reason=0")
	if stopped != 4 {
		t.Fatalf("doublon notifystreamstopped apres arret local = %d", stopped)
	}
	// Arret annonce par le serveur sans callPublishStop.
	local2, _ := newTestApp(t)
	local2.mu.Lock()
	local2.onStreamStoppedCB = func() { stopped++ }
	local2.mu.Unlock()
	if _, err := local2.callPublishStart(testPublishPayload("Fin serveur", 1, 0)); err != nil {
		t.Fatal(err)
	}
	local2.OnPacket("notifystreamstopped id=st-1 reason=0")
	if stopped != 5 {
		t.Fatalf("stopped fin serveur = %d, attendu 5", stopped)
	}
}

func TestOnUpdateStreamAnnouncesAndUpdatesAccess(t *testing.T) {
	a, fs := newTestApp(t)
	if _, err := (mediaHost{app: a}).PublishStart(testPublishPayload("Demo", 1, 0)); err != nil {
		t.Fatal(err)
	}
	a.OnUpdateStream(testUpdatePayload(2, 5, 1200000))
	line := fs.hasLine("updatestream ")
	if !strings.Contains(line, "id=st-1") || !strings.Contains(line, "name=Nouveau\\snom") ||
		!strings.Contains(line, "accessibility=2") || !strings.Contains(line, "viewer_limit=5") ||
		!strings.Contains(line, "bitrate=1200000") {
		t.Fatalf("ligne updatestream = %q", line)
	}
	a.mu.Lock()
	acc, limit := a.pubAccess, a.pubViewerLimit
	a.mu.Unlock()
	if acc != 2 || limit != 5 {
		t.Fatalf("acces=%d limite=%d", acc, limit)
	}
	// Sans publication active, aucune commande n'est envoyee.
	before := fs.countLines("updatestream ")
	a.OnPacket("notifystreamstopped id=st-1 reason=0")
	a.OnUpdateStream(testUpdatePayload(3, 1, 900000))
	if got := fs.countLines("updatestream "); got != before {
		t.Fatalf("updatestream envoye sans partage: %d -> %d", before, got)
	}
}

func TestSnapshotPublishViewers(t *testing.T) {
	a, _ := newTestApp(t)
	if _, err := (mediaHost{app: a}).PublishStart(testPublishPayload("Demo", 1, 0)); err != nil {
		t.Fatal(err)
	}
	a.OnPacket("notifycliententerview clid=8 client_nickname=Alice")
	a.mu.Lock()
	a.pubPeers["c8"] = 8
	a.pubPeers["c9"] = 9
	a.mu.Unlock()
	snap := a.Snapshot()
	if len(snap.PublishViewers) != 2 || snap.PublishViewers[0] != "Alice" || snap.PublishViewers[1] != "client 9" {
		t.Fatalf("viewers = %+v", snap.PublishViewers)
	}
}

func TestOnUpdateStreamIgnoresWithoutPublish(t *testing.T) {
	a, fs := newTestApp(t)
	a.OnUpdateStream(testUpdatePayload(2, 3, 1000000))
	if got := fs.countLines("updatestream "); got != 0 {
		t.Fatalf("updatestream envoye sans flux: %d", got)
	}
}
