package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"relai/helper/internal/config"
	"relai/helper/internal/native"
)

func benchmarkQtSnapshot() native.Snapshot {
	return native.Snapshot{
		Connected: true,
		Streams: []native.StreamItem{
			{ID: "s1", Label: "OC | Reverse screenshare TS6 pour TS3 - streamer1", ClientID: 25, Streamer: "streamer1"},
			{ID: "s2", Label: "Partage d'ecran - streamer2", ClientID: 24, Streamer: "streamer2"},
		},
		Requests: []native.RequestItem{
			{ID: "r1", Label: "viewer1 demande a voir : hello"},
		},
		ViewingID:     "s1",
		ViewName:      "OC | Reverse screenshare TS6 pour TS3",
		ViewStatus:    "Lecture",
		PublishActive: true,
		PublishStatus: "En direct (avec son)",
	}
}

func benchmarkQtState() qtState {
	return stateFromSnapshot(benchmarkQtSnapshot(), config.Config{ShareAudio: true, ExcludeTeamSpeak: true, Volume: 75})
}

func BenchmarkQtStateJSON(b *testing.B) {
	st := benchmarkQtState()
	b.ReportAllocs()
	for range b.N {
		data, err := json.Marshal(st)
		if err != nil {
			b.Fatal(err)
		}
		benchSinkJSON = data
	}
}

func BenchmarkQtStateBuildAndJSON(b *testing.B) {
	snap := benchmarkQtSnapshot()
	prefs := config.Config{ShareAudio: true, ExcludeTeamSpeak: true, Volume: 75}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		data, err := json.Marshal(stateFromSnapshot(snap, prefs))
		if err != nil {
			b.Fatal(err)
		}
		benchSinkJSON = data
	}
}

var benchSinkJSON []byte

// benchClientEnterPayload reproduit un paquet TS3 groupe notifycliententerview
// de n clients (un seul prefixe de commande, champs omis herites).
func benchClientEnterPayload(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		if i > 1 {
			b.WriteByte('|')
		}
		fmt.Fprintf(&b, "clid=%d client_nickname=user%d", i, i)
		if i == 1 {
			b.WriteString(" client_is_streaming=0")
		}
	}
	return "notifycliententerview " + b.String()
}

// benchStateNotifier reproduit le cout Go de pushQtState (Snapshot + etat Qt +
// JSON) sans appel C, pour mesurer l'effet d'une coalescence des notifications.
type benchStateNotifier struct {
	app   *native.App
	prefs config.Config
	count int
}

func (n *benchStateNotifier) Notify() {
	n.count++
	data, err := json.Marshal(stateFromSnapshot(n.app.Snapshot(), n.prefs))
	if err == nil {
		benchSinkJSON = data
	}
}

func (n *benchStateNotifier) NotifyFrame() {}

func BenchmarkOnPacketBatchedClientEnter(b *testing.B) {
	payload := benchClientEnterPayload(50)
	a := native.New(native.Options{})
	defer a.Close()
	ui := &benchStateNotifier{app: a, prefs: config.Config{ShareAudio: true, ExcludeTeamSpeak: true, Volume: 75}}
	a.AttachUI(ui)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		a.OnPacket(payload)
	}
	b.StopTimer()
	if ui.count == 0 {
		b.Fatal("aucune notification")
	}
}
