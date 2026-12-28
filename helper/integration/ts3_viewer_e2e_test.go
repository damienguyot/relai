//go:build ts3e2e

package integration

import (
	"context"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/honeybbq/teamspeak-go/client"
	"github.com/honeybbq/teamspeak-go/stream"
)

var decodedFramesRe = regexp.MustCompile(`\bin=(\d+)`)
var viewerConnectedRe = regexp.MustCompile(`msg="vue etat pc"[^\n]*state=connected`)

// ts6Client connecte un client qui s'annonce avec la version TeamSpeak 6 par
// defaut du SDK, utilise pour regarder et publier des flux.
func ts6Client(t *testing.T, addr, nick string) (*client.Client, *stream.Streams) {
	t.Helper()
	return streamClient(t, addr, nick)
}

func pluginLogDecodedFrames(log string) int {
	maxFrames := 0
	for _, m := range decodedFramesRe.FindAllStringSubmatch(log, -1) {
		n, _ := strconv.Atoi(m[1])
		if n > maxFrames {
			maxFrames = n
		}
	}
	return maxFrames
}

func snapshotHasVideoFrame(snap map[string]any) bool {
	for _, video := range snapshotEntries(snap, "videos") {
		if video["visible"] == true && video["hasFrame"] == true {
			return true
		}
	}
	return false
}

func snapshotHasStreamTab(snap map[string]any, name string) bool {
	for _, tab := range snapshotEntries(snap, "streamTabs") {
		if text, _ := tab["text"].(string); strings.Contains(text, name) {
			return true
		}
	}
	return false
}

// waitTS3ViewerActive attend que le plugin Relai dans le vrai client TS3 ait
// recu l'offre du publieur, connecte la session WebRTC, decode des trames et
// affiche l'image dans le widget Qt du flux demande.
func waitTS3ViewerActive(t *testing.T, client *e2eQtClient, logPath, streamName string) int {
	t.Helper()
	decoded := 0
	waitForCondition(t, 40*time.Second, "TS3 Relai visionne et affiche "+streamName, func() bool {
		log := readFileString(logPath)
		if !strings.Contains(log, "vue offre appliquee") || !strings.Contains(log, "vue answer") ||
			!viewerConnectedRe.MatchString(log) || !strings.Contains(log, "view=Lecture") {
			return false
		}
		decoded = pluginLogDecodedFrames(log)
		if decoded < 3 {
			return false
		}
		snap := client.snapshot(t)
		return snapshotHasVideoFrame(snap) && snapshotHasStreamTab(snap, streamName)
	})
	return decoded
}

func stageTS3ViewerWorkspace(t *testing.T, repoRoot, profile, watch string) (work, dataDir string) {
	t.Helper()
	work, dataDir = stageTS3Base(t, repoRoot, profile)
	writeStageFile(t, filepath.Join(dataDir, "test_e2e"), "1")
	writeStageFile(t, filepath.Join(dataDir, "test_auto_watch"), watch)
	writeStageFile(t, filepath.Join(dataDir, "test_exit_ms"), "180000")
	return work, dataDir
}

func TestRealTS3ViewerFlow(t *testing.T) {
	ts3Exe := requiredEnv(t, "RELAI_TEST_TS3_EXE")
	profile := requiredEnv(t, "RELAI_TEST_TS3_PROFILE")
	server := requiredEnv(t, "RELAI_TEST_SERVER")
	repoRoot := integrationRepoRoot(t)
	ffmpeg := filepath.Join(repoRoot, "dist", "relai", "relai", "ffmpeg.exe")
	if !fileExists(ffmpeg) {
		t.Fatal("ffmpeg.exe absent de dist\\relai (lancer scripts\\relai.bat build)")
	}
	const streamName = "TS6 vers TS3"
	work, dataDir := stageTS3ViewerWorkspace(t, repoRoot, profile, streamName)
	cmd := launchTS3(t, ts3Exe, work, ts3ServerURI(t, server, "relai-e2e-ts3-viewer"))
	logPath := filepath.Join(dataDir, "plugin.log")
	waitPluginReady(t, logPath)
	client := newE2eQtClient(dataDir)
	client.call(t, "ping", "", nil)
	client.call(t, "show_tab", "stream", nil)

	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	cl, st := ts6Client(t, server, "relai-e2e-ts6-publisher")
	defer func() {
		_ = st.Close(context.Background())
		_ = cl.Disconnect(context.Background())
	}()
	frames := generateVP8IVFFrames(t, ffmpeg)
	pub := startTS6PionPublisher(t, ctx, st, streamName, frames)
	waitForCondition(t, 15*time.Second, "demande de visionnage recue par le client TS6", func() bool {
		return pub.accepted.Load() >= 1 && pub.connected.Load() >= 1
	})
	decoded := waitTS3ViewerActive(t, client, logPath, streamName)
	saveScreenshot(t, client, dataDir, "viewer-ts3-video.png")

	if err := pub.stop(context.Background()); err != nil {
		t.Fatalf("arret du flux TS6: %v", err)
	}
	waitForCondition(t, 15*time.Second, "TS3 Relai ferme le visionnage apres arret du flux", func() bool {
		log := readFileString(logPath)
		return strings.Contains(log, "Le partage est termine") || !snapshotHasVideoFrame(client.snapshot(t))
	})
	verifyNoChildProcess(t, cmd.Pid(), "ffmpeg.exe")
	if errs := pub.errorsString(); errs != "" {
		t.Fatalf("erreurs publieur TS6: %s", errs)
	}
	t.Logf("TS3 spectateur valide: flux %q, %d trames decodees, image affichee dans Qt", streamName, decoded)
	closeTS3Gracefully(t, cmd, dataDir)
}
