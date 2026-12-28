//go:build ts3e2e

package integration

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/honeybbq/teamspeak-go/stream"
)

func TestRealTS3TS6ClientWatchPublishFlow(t *testing.T) {
	ts3Exe := requiredEnv(t, "RELAI_TEST_TS3_EXE")
	profile := requiredEnv(t, "RELAI_TEST_TS3_PROFILE")
	server := requiredEnv(t, "RELAI_TEST_SERVER")
	repoRoot := integrationRepoRoot(t)
	ffmpeg := filepath.Join(repoRoot, "dist", "relai", "relai", "ffmpeg.exe")
	if !fileExists(ffmpeg) {
		t.Fatal("ffmpeg.exe absent de dist\\relai (lancer scripts\\relai.bat build)")
	}
	const streamName = "Flux TS6 client E2E"
	work, dataDir := stageTS3ViewerWorkspace(t, repoRoot, profile, streamName)
	writeStageFile(t, filepath.Join(dataDir, "test_auto_share"), "screen")
	cmd := launchTS3(t, ts3Exe, work, ts3ServerURI(t, server, "relai-e2e-dual-ts3"))
	logPath := filepath.Join(dataDir, "plugin.log")
	waitPluginReady(t, logPath)
	client := newE2eQtClient(dataDir)
	client.call(t, "ping", "", nil)
	client.call(t, "show_tab", "stream", nil)
	waitForCondition(t, 60*time.Second, "publication automatique TS3 active", func() bool {
		log := readFileString(logPath)
		return strings.Contains(log, "pub=true") && pluginLogFrames(log) >= 3
	})

	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	cl, st := ts6Client(t, server, "relai-e2e-ts6-dual")
	defer func() {
		_ = st.Close(context.Background())
		_ = cl.Disconnect(context.Background())
	}()
	var ts3StreamID stream.ID
	var ts3StreamName string
	waitForCondition(t, 25*time.Second, "flux TS3 visible par le client TS6", func() bool {
		for _, item := range st.List() {
			if item.Name == streamName {
				continue
			}
			ts3StreamID, ts3StreamName = item.ID, item.Name
			return true
		}
		return false
	})
	frames := generateVP8IVFFrames(t, ffmpeg)
	pub := startTS6PionPublisher(t, ctx, st, streamName, frames)
	view, err := st.Watch(ctx, ts3StreamID, stream.WatchOptions{Message: "relai-e2e-ts6-dual"})
	if err != nil {
		t.Fatalf("Watch flux TS3 par le client TS6: %v", err)
	}
	defer func() { _ = view.Leave(context.Background()) }()
	viewer := attachTS3Viewer(t, ctx, view)
	select {
	case frame := <-viewer.frames:
		if len(frame) == 0 {
			t.Fatal("trame VP8 vide du flux TS3")
		}
	case err := <-viewer.errCh:
		t.Fatalf("track video TS3: %v", err)
	case <-ctx.Done():
		t.Fatalf("aucune trame VP8 du flux TS3 (paquets=%d)", viewer.packets.Load())
	}
	packetsBefore := viewer.packets.Load()

	decoded := waitTS3ViewerActive(t, client, logPath, streamName)
	waitForCondition(t, 15*time.Second, "client TS6 toujours spectateur du flux TS3 pendant sa publication", func() bool {
		return pub.accepted.Load() >= 1 && pub.connected.Load() >= 1 && viewer.packets.Load() >= packetsBefore+20
	})
	outBefore := pluginLogFrames(readFileString(logPath))
	waitForCondition(t, 15*time.Second, "publication TS3 toujours active pendant le visionnage", func() bool {
		return pluginLogFrames(readFileString(logPath)) > outBefore
	})
	saveScreenshot(t, client, dataDir, "ts6-client-watch-publish.png")
	if errs := pub.errorsString(); errs != "" {
		t.Fatalf("erreurs publieur TS6: %s", errs)
	}
	t.Logf("flux bidirectionnel valide: client TS6 regarde TS3 (%q) et publie %q, TS3 visionne %q (%d trames decodees)",
		ts3StreamName, streamName, streamName, decoded)
	closeTS3Gracefully(t, cmd, dataDir)
}
