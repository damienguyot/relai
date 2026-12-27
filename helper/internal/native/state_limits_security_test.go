package native

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"relai/helper/internal/config"
	"relai/helper/internal/protocol"
)

const (
	testMaxStreams          = 256
	testMaxClients          = 2048
	testMaxPendingJoinReqs  = 256
	testMaxStreamNameBytes  = 512
	testMaxNicknameBytes    = 256
	testMaxJoinMessageBytes = 1024
)

func TestServerNotificationsStreamAndJoinStateIsBounded(t *testing.T) {
	a, _ := newTestApp(t)
	streamName := strings.Repeat("A", 4096)
	for i := range testMaxStreams * 4 {
		a.OnPacket(fmt.Sprintf("notifystreaminfo id=st-%d clid=7 name=%s type=2 accessibility=1 mode=1 viewer_limit=0 audio=1", i, streamName))
	}
	a.mu.Lock()
	streamCount := len(a.streams)
	maxName := 0
	for _, st := range a.streams {
		if len(st.Name) > maxName {
			maxName = len(st.Name)
		}
	}
	a.mu.Unlock()
	if streamCount > testMaxStreams {
		t.Fatalf("streams=%d > %d", streamCount, testMaxStreams)
	}
	if maxName > testMaxStreamNameBytes {
		t.Fatalf("nom de flux non borne: %d > %d", maxName, testMaxStreamNameBytes)
	}

	host := mediaHost{app: a}
	if _, err := host.PublishStart(protocol.PublishPayload{Name: "Demo", Accessibility: 2}); err != nil {
		t.Fatal(err)
	}
	msg := strings.Repeat("M", 4096)
	for i := 1; i <= testMaxPendingJoinReqs*2; i++ {
		a.OnPacket(fmt.Sprintf("notifyjoinstreamrequest id=st-1 clid=%d msg=%s is_remove=0", i, msg))
	}
	a.mu.Lock()
	reqs, order, look := len(a.joinReqs), len(a.joinOrder), len(a.joinLook)
	maxMsg := 0
	for _, jr := range a.joinReqs {
		if len(jr.message) > maxMsg {
			maxMsg = len(jr.message)
		}
	}
	a.mu.Unlock()
	if reqs > testMaxPendingJoinReqs || order > testMaxPendingJoinReqs || look > testMaxPendingJoinReqs {
		t.Fatalf("demandes de visionnage non bornees: reqs=%d order=%d look=%d", reqs, order, look)
	}
	if maxMsg > testMaxJoinMessageBytes {
		t.Fatalf("message de demande non borne: %d > %d", maxMsg, testMaxJoinMessageBytes)
	}
}

func TestServerNotificationsClientAndDiscoveryStateIsBounded(t *testing.T) {
	gate := make(chan struct{})
	a := New(Options{
		Logger:      testNativeLogger(),
		Preferences: config.Default(),
		Send: func(string) int {
			<-gate
			return 3
		},
	})
	t.Cleanup(a.Close)
	a.OnConnected(1)
	nick := strings.Repeat("N", 1024)
	for i := 2; i <= testMaxClients*2; i++ {
		a.OnPacket(fmt.Sprintf("notifycliententerview clid=%d client_nickname=%s client_is_streaming=1", i, nick))
	}
	a.mu.Lock()
	clients, streaming, asked := len(a.clients), len(a.streaming), len(a.asked)
	maxNick := 0
	for _, n := range a.clients {
		if len(n) > maxNick {
			maxNick = len(n)
		}
	}
	a.mu.Unlock()
	close(gate)
	if clients > testMaxClients {
		t.Fatalf("clients=%d > %d", clients, testMaxClients)
	}
	if streaming > testMaxClients {
		t.Fatalf("streaming=%d > %d", streaming, testMaxClients)
	}
	if asked > testMaxClients {
		t.Fatalf("asked=%d > %d", asked, testMaxClients)
	}
	if maxNick > testMaxNicknameBytes {
		t.Fatalf("pseudo non borne: %d > %d", maxNick, testMaxNicknameBytes)
	}
	// Laisse les commandes de decouverte en echec se terminer.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		pending := len(a.pending)
		a.mu.Unlock()
		if pending == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
}
