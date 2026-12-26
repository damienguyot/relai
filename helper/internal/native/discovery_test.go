package native

import (
	"testing"
	"time"
)

func waitSnapshotStream(t *testing.T, a *App, id string) Snapshot {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		snap := a.Snapshot()
		for _, st := range snap.Streams {
			if st.ID == id {
				return snap
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("flux %s absent du snapshot: %+v", id, snap.Streams)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Ligne notifycliententerview batchee telle qu'envoyee par TS6 : le second
// enregistrement (non streaming) ne doit pas ecraser le drapeau du premier.
func TestBatchedClientEnterDiscoversExistingStream(t *testing.T) {
	a, fs := newTestApp(t)
	a.OnPacket("notifycliententerview cfid=0 ctid=54 reasonid=2 clid=30 client_nickname=Alice " +
		"client_is_recording=0 client_is_streaming=1 client_transport=classic|" +
		"clid=34 client_nickname=Bob client_is_recording=0 client_is_streaming=0 client_transport=classic")
	snap := waitSnapshotStream(t, a, "st-30")
	if len(snap.Streams) != 1 {
		t.Fatalf("streams=%+v", snap.Streams)
	}
	st := snap.Streams[0]
	if st.ClientID != 30 || st.Streamer != "Alice" || st.Label != "Flux30 - Alice" {
		t.Fatalf("flux=%+v", st)
	}
	if line := fs.hasLine("requeststreaminfo clid=30 "); line == "" {
		t.Fatal("requeststreaminfo clid=30 non envoye")
	}
	if line := fs.hasLine("requeststreaminfo clid=34 "); line != "" {
		t.Fatalf("requeststreaminfo envoye pour un client non streaming: %q", line)
	}
	a.mu.Lock()
	nick34, streaming34 := a.clients[34], a.streaming[34]
	a.mu.Unlock()
	if nick34 != "Bob" || streaming34 {
		t.Fatalf("client 34: nick=%q streaming=%v", nick34, streaming34)
	}
}

func TestBatchedClientEnterDiscoversSecondStreamingRecord(t *testing.T) {
	a, fs := newTestApp(t)
	a.OnPacket("notifycliententerview cfid=0 ctid=54 reasonid=2 clid=40 client_nickname=Bob " +
		"client_is_streaming=0|clid=41 client_nickname=Alice client_is_streaming=1")
	snap := waitSnapshotStream(t, a, "st-41")
	if len(snap.Streams) != 1 || snap.Streams[0].Streamer != "Alice" {
		t.Fatalf("streams=%+v", snap.Streams)
	}
	if line := fs.hasLine("requeststreaminfo clid=41 "); line == "" {
		t.Fatal("requeststreaminfo clid=41 non envoye")
	}
	if line := fs.hasLine("requeststreaminfo clid=40 "); line != "" {
		t.Fatalf("requeststreaminfo envoye pour Bob: %q", line)
	}
}

func TestConnectedRescansPreconnectStreamingClients(t *testing.T) {
	a, fs := newRawTestApp(t)
	a.OnPacket("notifycliententerview cfid=0 ctid=54 reasonid=2 clid=30 client_nickname=Alice " +
		"client_is_streaming=1|clid=34 client_nickname=Bob client_is_streaming=0")
	if line := fs.hasLine("requeststreaminfo "); line != "" {
		t.Fatalf("requete envoyee avant connexion: %q", line)
	}
	a.OnConnected(35)
	snap := waitSnapshotStream(t, a, "st-30")
	if len(snap.Streams) != 1 || snap.Streams[0].Streamer != "Alice" {
		t.Fatalf("streams=%+v", snap.Streams)
	}
	if line := fs.hasLine("requeststreaminfo clid=30 "); line == "" {
		t.Fatal("requeststreaminfo clid=30 non envoye apres connexion")
	}
	a.mu.Lock()
	nick34 := a.clients[34]
	a.mu.Unlock()
	if nick34 != "Bob" {
		t.Fatalf("client 34 perdu a la connexion: %q", nick34)
	}
}

func TestBatchedStreamInfoAddsEveryStream(t *testing.T) {
	a, _ := newTestApp(t)
	a.OnPacket("notifystreaminfo return_code=5 clid=7 id=st-a name=Un type=2 accessibility=1 " +
		"mode=1 viewer_limit=0 viewer=0 audio=1|id=st-b name=Deux type=2 accessibility=1 " +
		"mode=1 viewer_limit=0 viewer=0 audio=1")
	snap := a.Snapshot()
	if len(snap.Streams) != 2 {
		t.Fatalf("streams=%+v", snap.Streams)
	}
	ids := map[string]uint16{}
	for _, st := range snap.Streams {
		ids[st.ID] = st.ClientID
	}
	if ids["st-a"] != 7 || ids["st-b"] != 7 {
		t.Fatalf("ids/clientIds=%v", ids)
	}
}

func TestStreamingClearedThenRestartedRediscovers(t *testing.T) {
	a, fs := newTestApp(t)
	a.OnPacket("notifycliententerview clid=30 client_nickname=Alice client_is_streaming=1")
	waitSnapshotStream(t, a, "st-30")
	a.OnPacket("notifyclientupdated clid=30 client_is_streaming=0")
	if snap := a.Snapshot(); len(snap.Streams) != 0 {
		t.Fatalf("flux restant apres arret: %+v", snap.Streams)
	}
	a.OnPacket("notifyclientupdated clid=30 client_is_streaming=1")
	waitSnapshotStream(t, a, "st-30")
	if n := fs.countLines("requeststreaminfo clid=30 "); n != 2 {
		t.Fatalf("requetes requeststreaminfo=%d, attendu 2", n)
	}
}
