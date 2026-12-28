//go:build ts3e2e

package integration

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/honeybbq/teamspeak-go/client"
	"github.com/honeybbq/teamspeak-go/identity"
	"github.com/honeybbq/teamspeak-go/stream"
	"github.com/honeybbq/teamspeak-go/versions"
)

func listHasStream(st *stream.Streams, name string) bool {
	for _, item := range st.List() {
		if item.Name == name {
			return true
		}
	}
	return false
}

func TestRealTS3ServerClientVersionMatrix(t *testing.T) {
	server := requiredEnv(t, "RELAI_TEST_SERVER")
	viewerCl, viewerSt := ts6Client(t, server, "relai-compat-viewer")
	t.Cleanup(func() {
		_ = viewerSt.Close(context.Background())
		_ = viewerCl.Disconnect(context.Background())
	})
	caps := viewerCl.ServerCapabilities()
	if caps.Family != client.ServerFamilyTS6 {
		t.Fatalf("serveur TS6 attendu, famille=%s version=%q", caps.Family, caps.Version)
	}
	if !slices.Contains(caps.Extensions, "STREAM_P2P") {
		t.Fatalf("extension STREAM_P2P absente: %v", caps.Extensions)
	}

	cases := []struct {
		label string
		opts  []client.Option
	}{
		{"ts3-3.6.2-1690976575", []client.Option{client.WithVersion(versions.Windows_3_6_2_1690976575)}},
		{"ts3-3.6.2-1695203293", []client.Option{client.WithVersion(versions.Windows_3_6_2_1695203293)}},
		{"ts6-defaut", nil},
	}
	for _, tc := range cases {
		name := fmt.Sprintf("compat-%s-%d", tc.label, time.Now().UnixNano())
		cl, st := streamClient(t, server, "relai-"+tc.label, tc.opts...)
		if got := cl.ServerCapabilities().Family; got != client.ServerFamilyTS6 {
			t.Fatalf("%s: famille serveur = %s", tc.label, got)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		pub, err := st.Publish(ctx, stream.PublishOptions{Name: name, Audio: false})
		if err != nil {
			cancel()
			t.Fatalf("%s: Publish: %v", tc.label, err)
		}
		waitForCondition(t, 15*time.Second, tc.label+": flux visible par le spectateur TS6", func() bool {
			return listHasStream(viewerSt, name)
		})
		if err := pub.Stop(ctx, stream.StopOptions{}); err != nil {
			cancel()
			t.Fatalf("%s: Stop: %v", tc.label, err)
		}
		cancel()
		waitForCondition(t, 15*time.Second, tc.label+": flux retire apres Stop", func() bool {
			return !listHasStream(viewerSt, name)
		})
		_ = st.Close(context.Background())
		_ = cl.Disconnect(context.Background())
		t.Logf("compatibilite client %s validee sur %s", tc.label, caps.Version)
	}
}

func TestRealTS3ServerSessionRecoveryAfterDisconnect(t *testing.T) {
	server := requiredEnv(t, "RELAI_TEST_SERVER")
	viewerCl, viewerSt := ts6Client(t, server, "relai-recover-viewer")
	t.Cleanup(func() {
		_ = viewerSt.Close(context.Background())
		_ = viewerCl.Disconnect(context.Background())
	})
	ctx := context.Background()
	id, err := identity.Generate(ctx, 8)
	if err != nil {
		t.Fatal(err)
	}
	connect := func(nick string) (*client.Client, *stream.Streams) {
		cl, err := client.New(id, server, nick)
		if err != nil {
			t.Fatalf("client.New %s: %v", nick, err)
		}
		cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		if err := cl.Connect(cctx); err != nil {
			t.Fatalf("connect %s: %v", nick, err)
		}
		if err := cl.WaitView(cctx); err != nil {
			t.Fatalf("waitview %s: %v", nick, err)
		}
		st := stream.New(cl, stream.Options{})
		if !st.Supported() {
			t.Fatalf("%s: STREAM_P2P non annonce", nick)
		}
		return cl, st
	}
	firstCl, firstSt := connect("relai-recover-pub")
	firstName := fmt.Sprintf("recover-avant-%d", time.Now().UnixNano())
	pctx, pcancel := context.WithTimeout(ctx, 15*time.Second)
	firstPub, err := firstSt.Publish(pctx, stream.PublishOptions{Name: firstName})
	pcancel()
	if err != nil {
		t.Fatalf("Publish avant deconnexion: %v", err)
	}
	waitForCondition(t, 15*time.Second, "flux visible avant deconnexion", func() bool {
		return listHasStream(viewerSt, firstName)
	})
	_ = firstPub
	if err := firstCl.Disconnect(ctx); err != nil {
		t.Fatalf("Disconnect sans Stop: %v", err)
	}
	waitForCondition(t, 20*time.Second, "flux nettoye apres deconnexion du diffuseur", func() bool {
		return !listHasStream(viewerSt, firstName)
	})
	_ = firstSt.Close(ctx)

	secondCl, secondSt := connect("relai-recover-pub")
	t.Cleanup(func() {
		_ = secondSt.Close(context.Background())
		_ = secondCl.Disconnect(context.Background())
	})
	secondName := fmt.Sprintf("recover-apres-%d", time.Now().UnixNano())
	secondPub, err := secondSt.Publish(ctx, stream.PublishOptions{Name: secondName})
	if err != nil {
		t.Fatalf("Publish apres reconnexion: %v", err)
	}
	waitForCondition(t, 15*time.Second, "flux visible apres reconnexion meme identite", func() bool {
		return listHasStream(viewerSt, secondName)
	})
	if err := secondPub.Stop(ctx, stream.StopOptions{}); err != nil {
		t.Fatalf("Stop apres reconnexion: %v", err)
	}
	waitForCondition(t, 15*time.Second, "flux retire apres Stop", func() bool {
		return !listHasStream(viewerSt, secondName)
	})
	t.Logf("reprise serveur validee: flux %q nettoye, nouvelle session même identité publie %q", firstName, secondName)
}
