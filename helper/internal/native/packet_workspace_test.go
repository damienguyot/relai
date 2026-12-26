package native

import (
	"testing"
	"time"
)

func TestPendingNotificationNoteSurvivesWorkspaceReuse(t *testing.T) {
	a := New(Options{})
	defer a.Close()
	pending := &pendingCmd{waitNote: "notifystreaminfo", ch: make(chan cmdResult, 1)}
	a.mu.Lock()
	a.pending[7] = pending
	a.mu.Unlock()

	a.OnPacket("notifystreaminfo id=stream-a name=FluxA return_code=7")
	// Un second paquet reutilise l'espace de travail et ecrase ses maps.
	a.OnPacket("notifystreaminfo id=stream-b name=FluxB return_code=9")
	a.OnPacket("error id=0 msg=ok return_code=7")

	select {
	case res := <-pending.ch:
		if res.err != nil || len(res.notes) != 1 {
			t.Fatalf("resultat = %+v", res)
		}
		note := res.notes[0]
		if note["id"] != "stream-a" || note["name"] != "FluxA" || note["return_code"] != "7" {
			t.Fatalf("note corrompue par la reutilisation de l'espace de travail: %+v", note)
		}
	case <-time.After(time.Second):
		t.Fatal("note de notification non delivree")
	}
}

func TestBatchedRecordsDoNotLeakAcrossPackets(t *testing.T) {
	a := New(Options{})
	defer a.Close()
	a.OnPacket("notifycliententerview clid=30 client_nickname=old client_is_streaming=0")
	a.OnPacket("notifycliententerview clid=31 client_nickname=new client_is_streaming=0|" +
		"clid=32 client_nickname=other")
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.clients[30] != "old" || a.clients[31] != "new" || a.clients[32] != "other" {
		t.Fatalf("clients = %+v", a.clients)
	}
	for _, clid := range []uint16{30, 31, 32} {
		if a.streaming[clid] {
			t.Fatalf("client %d marque streaming par heritage errone", clid)
		}
	}
	if len(a.streams) != 0 || len(a.asked) != 0 {
		t.Fatalf("etat residuel streams=%v asked=%v", a.streams, a.asked)
	}
}

func TestPacketWorkspaceClearsLinesOnRelease(t *testing.T) {
	a := &App{parserPool: make(chan *packetWorkspace, 1)}
	ws := newPacketWorkspace()
	ws.lines = splitLinesInto("notifyclientupdated clid=25 client_nickname=alpha", ws.lines[:0])
	if len(ws.lines) == 0 {
		t.Fatal("aucune ligne decoupee")
	}
	a.releasePacketWorkspace(ws)
	backing := ws.lines[:cap(ws.lines)]
	for i, line := range backing {
		if line != "" {
			t.Fatalf("ligne %d non effacee avant retour au pool: %q", i, line)
		}
	}
}

func TestParseLineIntoClearsDestination(t *testing.T) {
	dst := map[string]string{"stale": "1", "id": "old"}
	name, params := parseLineInto(dst, "notifyclientupdated id=25 clid=25")
	if name != "notifyclientupdated" || params["id"] != "25" || params["clid"] != "25" {
		t.Fatalf("parseLineInto = %q %+v", name, params)
	}
	if _, stale := params["stale"]; stale {
		t.Fatalf("champ obsolete conserve: %+v", params)
	}
	if name, params := parseLineInto(dst, ""); name != "" || len(params) != 0 {
		t.Fatalf("ligne vide = %q %+v", name, params)
	}
	rp := parseParamsInto(nil, "clid=32 name=Test")
	if rp["clid"] != "32" || rp["name"] != "Test" {
		t.Fatalf("parseParamsInto = %+v", rp)
	}
}
