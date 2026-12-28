//go:build ts3e2e

package integration

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/honeybbq/teamspeak-go/stream"
)

type e2eQtClient struct {
	dir  string
	next int
}

func newE2eQtClient(dataDir string) *e2eQtClient {
	return &e2eQtClient{dir: filepath.Join(dataDir, "e2e")}
}

func (c *e2eQtClient) call(t *testing.T, action, target string, extra map[string]any) map[string]any {
	t.Helper()
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	c.next++
	id := strconv.Itoa(c.next)
	req := map[string]any{"id": id, "action": action, "target": target}
	for k, v := range extra {
		req[k] = v
	}
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	reqPath := filepath.Join(c.dir, "request.json")
	tmpPath := filepath.Join(c.dir, "request.tmp")
	if err := os.WriteFile(tmpPath, body, 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(reqPath)
	if err := os.Rename(tmpPath, reqPath); err != nil {
		t.Fatal(err)
	}
	respPath := filepath.Join(c.dir, "response.json")
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(respPath)
		if err == nil && len(data) > 0 {
			var resp map[string]any
			if json.Unmarshal(data, &resp) == nil && resp["id"] == id {
				_ = os.Remove(respPath)
				if ok, _ := resp["ok"].(bool); !ok {
					t.Fatalf("commande Qt %s(%s) refusee: %v", action, target, resp["error"])
				}
				data, _ := resp["data"].(map[string]any)
				return data
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timeout commande Qt %s(%s)", action, target)
	return nil
}

func (c *e2eQtClient) snapshot(t *testing.T) map[string]any {
	t.Helper()
	return c.call(t, "snapshot", "", nil)
}

func snapshotEntries(snapshot map[string]any, key string) []map[string]any {
	raw, _ := snapshot[key].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, entry := range raw {
		if o, ok := entry.(map[string]any); ok {
			out = append(out, o)
		}
	}
	return out
}

func snapshotFind(snapshot map[string]any, key, name string) map[string]any {
	for _, entry := range snapshotEntries(snapshot, key) {
		if entry["name"] == name {
			return entry
		}
	}
	return nil
}

func stageTS3UIWorkspace(t *testing.T, repoRoot, profile string) (work, dataDir string) {
	t.Helper()
	work, dataDir = stageTS3Base(t, repoRoot, profile)
	writeStageFile(t, filepath.Join(dataDir, "config.json"), `{
  "shareAudio": false,
  "excludeTeamSpeak": true,
  "volume": 100,
  "language": "fr",
  "showUpdateAlert": true,
  "playStreamStartSound": false,
  "playStreamStopSound": false,
  "streamStartSoundFile": "stream-starting.mp3",
  "streamStopSoundFile": "stream-stopped.mp3"
}
`)
	writeStageFile(t, filepath.Join(dataDir, "test_e2e"), "1")
	writeStageFile(t, filepath.Join(dataDir, "test_exit_ms"), "180000")
	return work, dataDir
}

func waitPluginReady(t *testing.T, logPath string) {
	t.Helper()
	waitForCondition(t, 60*time.Second, "plugin TS3 charge, Qt actif et session connectee", func() bool {
		log := readFileString(logPath)
		return strings.Contains(log, "module Qt charge") && strings.Contains(log, "hook installed=1") &&
			strings.Contains(log, "ts3 connected")
	})
}

func saveScreenshot(t *testing.T, client *e2eQtClient, dataDir, name string) {
	t.Helper()
	data := client.call(t, "screenshot", "", nil)
	src, _ := data["path"].(string)
	if src == "" {
		t.Fatal("capture Qt sans chemin")
	}
	artifacts := strings.TrimSpace(os.Getenv("RELAI_TEST_ARTIFACTS_DIR"))
	if artifacts == "" {
		return
	}
	dst := filepath.Join(artifacts, name)
	if err := os.MkdirAll(artifacts, 0o755); err != nil {
		t.Fatal(err)
	}
	img, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("lecture capture %s: %v", src, err)
	}
	if err := os.WriteFile(dst, img, 0o600); err != nil {
		t.Fatalf("ecriture capture %s: %v", dst, err)
	}
}

func closeTS3Gracefully(t *testing.T, proc *ts3Proc, dataDir string) {
	t.Helper()
	pid := proc.Pid()
	writeStageFile(t, filepath.Join(dataDir, "test_quit"), "1")
	deadline := time.Now().Add(15 * time.Second)
	for processAlive(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("TeamSpeak 3 (pid %d) ne s'est pas ferme apres le marqueur test_quit", pid)
		}
		time.Sleep(100 * time.Millisecond)
	}
	waitForCondition(t, 8*time.Second, "arret propre journalise", func() bool {
		pluginLog := readFileString(filepath.Join(dataDir, "plugin.log"))
		qtLog := readFileString(filepath.Join(dataDir, "qt.log"))
		return strings.Contains(pluginLog, "plugin arret") && strings.Contains(qtLog, "shutdown termine")
	})
	if code, err := proc.ExitCode(); err != nil {
		t.Fatalf("code de sortie TS3: %v", err)
	} else if code != 0 {
		t.Fatalf("TS3 a quitte avec le code 0x%X", code)
	}
	verifyNoChildProcess(t, pid, "ffmpeg.exe")
}

func TestRealTS3UISmokeAndOptions(t *testing.T) {
	ts3Exe := requiredEnv(t, "RELAI_TEST_TS3_EXE")
	profile := requiredEnv(t, "RELAI_TEST_TS3_PROFILE")
	server := requiredEnv(t, "RELAI_TEST_SERVER")
	repoRoot := integrationRepoRoot(t)
	work, dataDir := stageTS3UIWorkspace(t, repoRoot, profile)
	cmd := launchTS3(t, ts3Exe, work, ts3ServerURI(t, server, "relai-e2e-ui-smoke"))
	logPath := filepath.Join(dataDir, "plugin.log")
	waitPluginReady(t, logPath)
	client := newE2eQtClient(dataDir)
	if data := client.call(t, "ping", "", nil); data["active"] != true {
		t.Fatalf("pont E2E Qt inactif: %v", data)
	}
	waitForCondition(t, 20*time.Second, "onglet Stream versionne", func() bool {
		snap := client.snapshot(t)
		tabs := snapshotEntries(snap, "tabs")
		return len(tabs) >= 2 && tabs[1]["text"] == "Stream (Relai v1.2.0)"
	})
	snap := client.snapshot(t)
	tabs := snapshotEntries(snap, "tabs")
	if len(tabs) < 2 || tabs[0]["text"] != "Informations" || tabs[1]["text"] != "Stream (Relai v1.2.0)" {
		t.Fatalf("onglets inattendus: %v", tabs)
	}
	saveScreenshot(t, client, dataDir, "ui-smoke-main.png")

	client.call(t, "show_tab", "stream", nil)
	client.call(t, "click", "relaiOptionsButton", nil)
	waitForCondition(t, 10*time.Second, "dialogue reglages ouvert", func() bool {
		chk := snapshotFind(client.snapshot(t), "checks", "relaiShowUpdateAlert")
		return chk != nil && chk["checked"] == true
	})
	snap = client.snapshot(t)
	chk := snapshotFind(snap, "checks", "relaiShowUpdateAlert")
	if chk == nil || chk["text"] != "Afficher l'alerte de nouvelle mise à jour" {
		t.Fatalf("toggle alerte attendu: %v", chk)
	}
	saveScreenshot(t, client, dataDir, "ui-smoke-options.png")
	client.call(t, "check", "relaiShowUpdateAlert", map[string]any{"value": false})
	client.call(t, "click", "relaiOptionsSave", nil)
	waitForCondition(t, 10*time.Second, "preference showUpdateAlert persistee", func() bool {
		raw, err := os.ReadFile(filepath.Join(dataDir, "config.json"))
		return err == nil && strings.Contains(string(raw), `"showUpdateAlert": false`)
	})
	waitForCondition(t, 10*time.Second, "dialogue reglages ferme", func() bool {
		return snapshotFind(client.snapshot(t), "checks", "relaiShowUpdateAlert") == nil
	})
	closeTS3Gracefully(t, cmd, dataDir)
}

func TestRealTS3UIPublishFlow(t *testing.T) {
	ts3Exe := requiredEnv(t, "RELAI_TEST_TS3_EXE")
	profile := requiredEnv(t, "RELAI_TEST_TS3_PROFILE")
	server := requiredEnv(t, "RELAI_TEST_SERVER")
	repoRoot := integrationRepoRoot(t)
	ffmpeg := filepath.Join(repoRoot, "dist", "relai", "relai", "ffmpeg.exe")
	work, dataDir := stageTS3UIWorkspace(t, repoRoot, profile)
	cmd := launchTS3(t, ts3Exe, work, ts3ServerURI(t, server, "relai-e2e-ui-publish"))
	logPath := filepath.Join(dataDir, "plugin.log")
	waitPluginReady(t, logPath)
	client := newE2eQtClient(dataDir)
	client.call(t, "ping", "", nil)
	client.call(t, "show_tab", "stream", nil)
	client.call(t, "click", "relaiShareButton", nil)
	waitForCondition(t, 20*time.Second, "dialogue de partage ouvert", func() bool {
		return snapshotFind(client.snapshot(t), "buttons", "relaiShareNext") != nil
	})
	client.call(t, "set_text", "relaiShareName", map[string]any{"value": "UI E2E"})
	saveScreenshot(t, client, dataDir, "ui-publish-share-source.png")
	client.call(t, "click", "relaiShareNext", nil)
	waitForCondition(t, 10*time.Second, "etape reglages du partage", func() bool {
		return snapshotFind(client.snapshot(t), "buttons", "relaiShareLaunch") != nil
	})
	client.call(t, "click", "relaiShareLaunch", nil)
	waitForCondition(t, 20*time.Second, "dialogue de partage ferme", func() bool {
		return snapshotFind(client.snapshot(t), "buttons", "relaiShareLaunch") == nil
	})
	waitForCondition(t, 30*time.Second, "bouton arreter visible", func() bool {
		btn := snapshotFind(client.snapshot(t), "buttons", "relaiStopButton")
		return btn != nil && btn["enabled"] == true
	})

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cl, viewSt := ts3VersionClient(t, server, "relai-e2e-ui-viewer")
	defer func() {
		_ = viewSt.Close(context.Background())
		_ = cl.Disconnect(context.Background())
	}()
	var info stream.Info
	waitForCondition(t, 30*time.Second, "flux UI visible par le spectateur Go", func() bool {
		for _, item := range viewSt.List() {
			if item.Name == "UI E2E" {
				info = item
				return true
			}
		}
		return false
	})
	view, err := viewSt.Watch(ctx, info.ID, stream.WatchOptions{Message: "relai-ui-e2e"})
	if err != nil {
		t.Fatalf("Watch flux UI: %v\nplugin.log:\n%s", err, tailString(readFileString(logPath), 4000))
	}
	defer func() { _ = view.Leave(context.Background()) }()
	viewer := attachTS3Viewer(t, ctx, view)
	var frame []byte
	select {
	case frame = <-viewer.frames:
	case err := <-viewer.errCh:
		t.Fatalf("track video UI: %v", err)
	case <-ctx.Done():
		t.Fatalf("aucune trame VP8 recue du flux UI (paquets=%d)\nplugin.log:\n%s",
			viewer.packets.Load(), tailString(readFileString(logPath), 4000))
	}
	w, h := decodeVP8IVF(t, ffmpeg, frame)
	if w <= 0 || h <= 0 || viewer.packets.Load() == 0 {
		t.Fatalf("flux UI invalide: %dx%d paquets=%d", w, h, viewer.packets.Load())
	}
	saveScreenshot(t, client, dataDir, "ui-publish-live.png")

	client.call(t, "click", "relaiStopButton", nil)
	waitForCondition(t, 20*time.Second, "flux UI retire de la liste TS6", func() bool {
		for _, item := range viewSt.List() {
			if item.Name == "UI E2E" {
				return false
			}
		}
		return true
	})
	t.Logf("UI publish valide: flux %q, %d paquets VP8, image %dx%d", info.Name, viewer.packets.Load(), w, h)
	closeTS3Gracefully(t, cmd, dataDir)
}
