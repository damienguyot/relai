package integration

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/honeybbq/teamspeak-go/client"
	"github.com/honeybbq/teamspeak-go/identity"
	"github.com/honeybbq/teamspeak-go/stream"
	"github.com/honeybbq/teamspeak-go/versions"
)

func streamClient(t *testing.T, addr, nick string, opts ...client.Option) (*client.Client, *stream.Streams) {
	t.Helper()
	ctx := context.Background()
	id, err := identity.Generate(ctx, 8)
	if err != nil {
		t.Fatalf("identite: %v", err)
	}
	cl, err := client.New(id, addr, nick, opts...)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	if err := cl.Connect(cctx); err != nil {
		t.Fatalf("connect %s: %v", nick, err)
	}
	if err := cl.WaitView(cctx); err != nil {
		t.Fatalf("waitview %s: %v", nick, err)
	}
	caps := cl.ServerCapabilities()
	t.Logf("%s: serveur=%q famille=%s extensions=%v", nick, caps.Version, caps.Family, caps.Extensions)
	st := stream.New(cl, stream.Options{})
	if !st.Supported() {
		t.Fatalf("%s: STREAM_P2P non annonce", nick)
	}
	return cl, st
}

func ts3VersionClient(t *testing.T, addr, nick string) (*client.Client, *stream.Streams) {
	t.Helper()
	return streamClient(t, addr, nick, client.WithVersion(versions.Windows_3_6_2_1695203293))
}

// TestProbeTS3VersionPublish verifie si le serveur TS6 accepte setupstream
// depuis une session qui s'annonce comme le client TS3 3.6.2 officiel.
func TestProbeTS3VersionPublish(t *testing.T) {
	addr := os.Getenv("RELAI_TEST_SERVER")
	if addr == "" {
		t.Skip("RELAI_TEST_SERVER non defini")
	}
	ctx := context.Background()
	cl, st := ts3VersionClient(t, addr, "ts3ver-probe")
	defer func() { _ = cl.Disconnect(context.Background()) }()
	src := stream.SourceScreen
	br := 800000
	acc := stream.AccessibilityPublic
	pctx, pcancel := context.WithTimeout(ctx, 15*time.Second)
	defer pcancel()
	pub, err := st.Publish(pctx, stream.PublishOptions{
		Source: &src, Bitrate: &br, Accessibility: &acc, Name: "probe ts3 3.6.2",
	})
	if err != nil {
		t.Fatalf("publish setupstream: %v", err)
	}
	t.Logf("PUBLISH OK id=%v", pub.ID())
	sctx, scancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer scancel()
	if err := pub.Stop(sctx, stream.StopOptions{}); err != nil {
		t.Logf("stop: %v", err)
	}
}

// TestProbeTS3VersionFullStreamFlow verifie le parcours complet entre deux
// sessions annoncees TS3 3.6.2 : publication, liste, demande, acceptation,
// offre/reponse SDP et signalisation.
func TestProbeTS3VersionFullStreamFlow(t *testing.T) {
	addr := os.Getenv("RELAI_TEST_SERVER")
	if addr == "" {
		t.Skip("RELAI_TEST_SERVER non defini")
	}
	ctx := context.Background()
	pubCl, pubSt := ts3VersionClient(t, addr, "ts3ver-pub")
	defer func() { _ = pubCl.Disconnect(context.Background()) }()
	viewCl, viewSt := ts3VersionClient(t, addr, "ts3ver-view")
	defer func() { _ = viewCl.Disconnect(context.Background()) }()

	pctx, pcancel := context.WithTimeout(ctx, 15*time.Second)
	defer pcancel()
	pub, err := pubSt.Publish(pctx, stream.PublishOptions{Name: "probe ts3 flow"})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	defer func() {
		sctx, scancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer scancel()
		_ = pub.Stop(sctx, stream.StopOptions{})
	}()

	deadline := time.Now().Add(10 * time.Second)
	for len(viewSt.List()) == 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	list := viewSt.List()
	if len(list) == 0 {
		t.Fatal("le spectateur TS3 3.6.2 ne voit pas le flux")
	}
	t.Logf("flux visible par le spectateur: %d (%q)", len(list), list[0].Name)

	reqCh := make(chan *stream.JoinRequest, 1)
	pub.OnRequest(func(jr *stream.JoinRequest) { reqCh <- jr })
	watchCh := make(chan struct {
		v   *stream.View
		err error
	}, 1)
	wctx, wcancel := context.WithTimeout(ctx, 15*time.Second)
	defer wcancel()
	go func() {
		v, werr := viewSt.Watch(wctx, list[0].ID, stream.WatchOptions{Message: "probe"})
		watchCh <- struct {
			v   *stream.View
			err error
		}{v, werr}
	}()

	var jr *stream.JoinRequest
	select {
	case jr = <-reqCh:
	case <-time.After(10 * time.Second):
		t.Fatal("demande de visionnage non recue par le diffuseur TS3 3.6.2")
	}
	const offer = "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\nm=audio 9 UDP/TLS/RTP/SAVPF 111\r\n"
	if _, err := jr.Accept(ctx, offer, stream.AcceptOptions{}); err != nil {
		t.Fatalf("accept: %v", err)
	}

	var watchRes struct {
		v   *stream.View
		err error
	}
	select {
	case watchRes = <-watchCh:
	case <-time.After(10 * time.Second):
		t.Fatal("Watch n'a pas abouti")
	}
	if watchRes.err != nil {
		t.Fatalf("watch: %v", watchRes.err)
	}
	if watchRes.v.Offer() != offer {
		t.Fatalf("offre SDP non relayee: %q", watchRes.v.Offer())
	}
	const answer = "v=0\r\no=- 2 2 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\nm=audio 9 UDP/TLS/RTP/SAVPF 111\r\n"
	if err := watchRes.v.Answer(ctx, answer, stream.SignalOptions{}); err != nil {
		t.Fatalf("answer: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	if len(pub.Viewers()) != 1 {
		t.Fatalf("spectateur non compte cote diffuseur: %d", len(pub.Viewers()))
	}
	if err := watchRes.v.Leave(ctx); err != nil {
		t.Logf("leave: %v", err)
	}
	t.Log("FULL FLOW TS3-VERSION OK")
}
