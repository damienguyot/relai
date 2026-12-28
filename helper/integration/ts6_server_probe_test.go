//go:build ts3e2e

package integration

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestTS6ServerReady(t *testing.T) {
	addr := strings.TrimSpace(os.Getenv("RELAI_TEST_SERVER"))
	if addr == "" {
		t.Fatal("RELAI_TEST_SERVER non defini")
	}
	cl, st := ts3VersionClient(t, addr, "relai-ready")
	defer func() { _ = cl.Disconnect(context.Background()) }()
	if !st.Supported() {
		t.Fatal("STREAM_P2P non annonce par le serveur TS6")
	}
	t.Logf("serveur TS6 pret sur %s", addr)
}
