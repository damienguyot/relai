package native

import (
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"relai/helper/internal/config"
	"relai/helper/internal/protocol"
)

var rcRe = regexp.MustCompile(`return_code=(\d+)`)

type fakeServer struct {
	t     *testing.T
	mu    sync.Mutex
	app   *App
	lines []string
}

func newRawTestApp(t *testing.T) (*App, *fakeServer) {
	t.Helper()
	fs := &fakeServer{t: t}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := New(Options{
		Logger:      logger,
		Preferences: config.Default(),
		Send: func(line string) int {
			fs.mu.Lock()
			fs.lines = append(fs.lines, line)
			fs.mu.Unlock()
			fs.handle(line)
			return 0
		},
	})
	fs.app = a
	t.Cleanup(a.Close)
	return a, fs
}

func newTestApp(t *testing.T) (*App, *fakeServer) {
	t.Helper()
	a, fs := newRawTestApp(t)
	a.OnConnected(1)
	return a, fs
}

func rcOf(t *testing.T, line string) string {
	m := rcRe.FindStringSubmatch(line)
	if m == nil {
		t.Fatalf("return_code absent: %q", line)
	}
	return m[1]
}

func (fs *fakeServer) handle(line string) {
	a := fs.app
	rc := rcOf(fs.t, line)
	switch {
	case strings.HasPrefix(line, "setupstream "):
		a.OnPacket("notifystreamstarted id=st-1 clid=1 name=demo type=2 bitrate=800000 accessibility=1 mode=1 viewer_limit=0 audio=0 return_code=" + rc +
			"\nerror id=0 msg=ok return_code=" + rc)
	case strings.HasPrefix(line, "stopstream "):
		a.OnPacket("error id=0 msg=ok return_code=" + rc)
	case strings.HasPrefix(line, "joinstreamrequest "):
		if strings.Contains(line, "is_remove=1") {
			a.OnPacket("error id=0 msg=ok return_code=" + rc)
			return
		}
		a.OnPacket("error id=0 msg=ok return_code=" + rc)
		go a.OnPacket("notifyrespondjoinstreamrequest id=st-2 clid=5 decision=1 offer=v=0mock msg=ok")
	case strings.HasPrefix(line, "respondjoinstreamrequest "):
		a.OnPacket("error id=0 msg=ok return_code=" + rc)
	case strings.HasPrefix(line, "streamsignaling "):
		a.OnPacket("error id=0 msg=ok return_code=" + rc)
	case strings.HasPrefix(line, "requeststreaminfo "):
		clid := "5"
		for _, f := range strings.Fields(line) {
			if v, ok := strings.CutPrefix(f, "clid="); ok {
				clid = v
			}
		}
		id, name := "st-2", "Remote"
		if clid != "5" {
			id, name = "st-"+clid, "Flux"+clid
		}
		a.OnPacket("notifystreaminfo id=" + id + " clid=" + clid + " name=" + name +
			" type=2 bitrate=500000 accessibility=1 mode=1 viewer_limit=0 viewer=0 audio=1 return_code=" + rc +
			"\nerror id=0 msg=ok return_code=" + rc)
	default:
		a.OnPacket("error id=0 msg=ok return_code=" + rc)
	}
}

func (fs *fakeServer) hasLine(prefix string) string {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	for _, l := range fs.lines {
		if strings.HasPrefix(l, prefix) {
			return l
		}
	}
	return ""
}

func (fs *fakeServer) countLines(prefix string) int {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	n := 0
	for _, l := range fs.lines {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

func TestParseAndEscape(t *testing.T) {
	line := buildCommand("setupstream", [2]string{"name", "ecran a|b"})
	if line != `setupstream name=ecran\sa\pb` {
		t.Fatalf("build = %q", line)
	}
	name, params := parseLine(line)
	if name != "setupstream" || params["name"] != "ecran a|b" {
		t.Fatalf("parse = %q %+v", name, params)
	}
}

func TestSnapshotStreamExposesAccessibility(t *testing.T) {
	a, _ := newTestApp(t)
	a.OnPacket("notifystreaminfo id=st-pub clid=25 name=Demo type=2 bitrate=500000 accessibility=2 mode=1 viewer_limit=0 viewer=0 audio=1")
	snap := a.Snapshot()
	if len(snap.Streams) != 1 {
		t.Fatalf("streams = %+v", snap.Streams)
	}
	st := snap.Streams[0]
	if st.ID != "st-pub" || st.ClientID != 25 || st.Accessibility != 2 {
		t.Fatalf("flux snapshot = %+v", st)
	}
}

func TestPublishWatchAcceptFlow(t *testing.T) {
	a, fs := newTestApp(t)
	a.OnPacket("notifystreaminfo id=st-2 clid=5 name=Remote type=2 bitrate=500000 accessibility=1 mode=1 viewer_limit=0 viewer=0 audio=1")
	host := mediaHost{app: a}

	pd, err := host.PublishStart(protocol.PublishPayload{Name: "demo", Source: "screen", Bitrate: 800000, Accessibility: 3, Audio: false})
	if err != nil || pd.Stream.ID != "st-1" {
		t.Fatalf("publishStart: %+v err=%v", pd, err)
	}

	wd, err := host.Watch(protocol.WatchPayload{ID: "st-2"})
	if err != nil || wd.Offer != "v=0mock" {
		t.Fatalf("watch: %+v err=%v", wd, err)
	}

	a.OnPacket("notifyjoinstreamrequest id=st-1 clid=9 msg=salut is_remove=0")
	a.mu.Lock()
	if len(a.joinReqs) != 1 {
		a.mu.Unlock()
		t.Fatalf("demande non enregistree")
	}
	a.mu.Unlock()
	snap := a.Snapshot()
	if len(snap.Requests) != 1 {
		t.Fatalf("requests snapshot = %+v", snap.Requests)
	}
	reqID := snap.Requests[0].ID
	if _, err := host.AcceptRequest(protocol.AcceptPayload{RequestID: reqID, Offer: "v=0mock"}); err != nil {
		t.Fatalf("acceptRequest: %v", err)
	}
	line := fs.hasLine("respondjoinstreamrequest")
	if line == "" || !strings.Contains(line, "decision=1") || !strings.Contains(line, "offer=") {
		t.Fatalf("reponse d'acceptation absente: %q", line)
	}
}

func TestJoinDecisionMatchesClientVisibility(t *testing.T) {
	cases := []struct {
		name    string
		access  int
		limit   int
		viewers int
		want    joinAction
	}{
		{"public", 1, 0, 3, joinAccept},
		{"public sous limite", 1, 2, 1, joinAccept},
		{"public limite atteinte", 1, 2, 2, joinDeny},
		{"contacts manuel", 2, 0, 0, joinPending},
		{"prive manuel", 3, 0, 0, joinPending},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := joinDecision(tc.access, tc.limit, tc.viewers); got != tc.want {
				t.Fatalf("joinDecision(%d,%d,%d) = %v, attendu %v", tc.access, tc.limit, tc.viewers, got, tc.want)
			}
		})
	}
}

func TestPublicStreamAutoAcceptsWithoutPanel(t *testing.T) {
	a, fs := newTestApp(t)
	if _, err := (mediaHost{app: a}).PublishStart(protocol.PublishPayload{Name: "demo", Accessibility: 1}); err != nil {
		t.Fatalf("publishStart: %v", err)
	}
	a.OnPacket("notifyjoinstreamrequest id=st-1 clid=9 msg=salut is_remove=0")
	a.mu.Lock()
	queued := len(a.joinReqs)
	a.mu.Unlock()
	if queued != 0 {
		t.Fatalf("demande publique en attente dans le panneau: %d", queued)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && fs.hasLine("respondjoinstreamrequest") == "" {
		time.Sleep(10 * time.Millisecond)
	}
	if fs.hasLine("respondjoinstreamrequest") == "" {
		t.Fatalf("aucune reponse envoyee pour la demande publique")
	}
}

func TestContactsStreamKeepsJoinRequestPending(t *testing.T) {
	a, _ := newTestApp(t)
	if _, err := (mediaHost{app: a}).PublishStart(protocol.PublishPayload{Name: "demo", Accessibility: 2}); err != nil {
		t.Fatalf("publishStart: %v", err)
	}
	a.OnPacket("notifyjoinstreamrequest id=st-1 clid=9 msg=salut is_remove=0")
	a.mu.Lock()
	queued := len(a.joinReqs)
	a.mu.Unlock()
	if queued != 1 {
		t.Fatalf("demande Contacts en attente = %d, attendu 1", queued)
	}
}
