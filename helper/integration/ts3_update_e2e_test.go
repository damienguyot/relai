//go:build ts3e2e

package integration

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	updateE2ETag           = "v1.3.0-ts3.6.2"
	updateE2EMarkerRel     = "relai/update-e2e-marker.txt"
	updateE2EMarkerContent = "relai-local-update-package"
)

type simulatedUpdateServer struct {
	mu        sync.Mutex
	requests  []string
	userAgent string
	accept    string
	tag       string
	zipData   []byte
	checksum  string
}

func newSimulatedUpdateServer(t *testing.T, tag string, zipData []byte) (*httptest.Server, *simulatedUpdateServer) {
	t.Helper()
	sum := sha256.Sum256(zipData)
	state := &simulatedUpdateServer{
		tag:      tag,
		zipData:  zipData,
		checksum: hex.EncodeToString(sum[:]),
	}
	latestPath := "/repos/damienguyot/relai/releases/latest"
	shaPath := "/releases/download/" + tag + "/relai.zip.sha256"
	zipPath := "/releases/download/" + tag + "/relai.zip"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		state.requests = append(state.requests, r.Method+" "+r.URL.Path)
		if r.URL.Path == latestPath {
			state.userAgent = r.Header.Get("User-Agent")
			state.accept = r.Header.Get("Accept")
		}
		state.mu.Unlock()
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		switch r.URL.Path {
		case latestPath:
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, fmt.Sprintf(`{"tag_name":%q}`, tag))
		case shaPath:
			_, _ = fmt.Fprintf(w, "%s  relai.zip\n", state.checksum)
		case zipPath:
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(state.zipData)
		default:
			http.NotFound(w, r)
		}
	}))
	return srv, state
}

func buildLocalUpdatePackage(t *testing.T, distDir, extraName, extraContent string) []byte {
	t.Helper()
	for _, rel := range []string{
		"relai.dll", "relai-qt.dll", "relai/relai-audio.exe", "relai/ffmpeg.exe", "relai/relai-video.dll",
	} {
		if !fileExists(filepath.Join(distDir, filepath.FromSlash(rel))) {
			t.Fatalf("fichier %s absent de dist\\relai (lancer scripts\\relai.bat build)", rel)
		}
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name string, data []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	err := filepath.WalkDir(distDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(distDir, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		add(filepath.ToSlash(rel), data)
		return nil
	})
	if err != nil {
		t.Fatalf("construction du package local: %v", err)
	}
	add(extraName, []byte(extraContent))
	if err := zw.Close(); err != nil {
		t.Fatalf("fermeture du package local: %v", err)
	}
	return buf.Bytes()
}

func TestRealTS3UIUpdateFlow(t *testing.T) {
	ts3Exe := requiredEnv(t, "RELAI_TEST_TS3_EXE")
	profile := requiredEnv(t, "RELAI_TEST_TS3_PROFILE")
	server := requiredEnv(t, "RELAI_TEST_SERVER")
	repoRoot := integrationRepoRoot(t)
	distDir := filepath.Join(repoRoot, "dist", "relai")
	zipData := buildLocalUpdatePackage(t, distDir, updateE2EMarkerRel, updateE2EMarkerContent)
	updateSrv, state := newSimulatedUpdateServer(t, updateE2ETag, zipData)
	defer updateSrv.Close()

	work, dataDir := stageTS3UIWorkspace(t, repoRoot, profile)
	writeStageFile(t, filepath.Join(dataDir, "test_update_base_url"), updateSrv.URL)
	writeStageFile(t, filepath.Join(dataDir, "test_update_auto_confirm"), "1")
	writeStageFile(t, filepath.Join(dataDir, "test_update_no_relaunch"), "1")
	cmd := launchTS3(t, ts3Exe, work, ts3ServerURI(t, server, "relai-e2e-ui-update"))
	logPath := filepath.Join(dataDir, "plugin.log")
	waitPluginReady(t, logPath)
	client := newE2eQtClient(dataDir)
	if data := client.call(t, "ping", "", nil); data["active"] != true {
		t.Fatalf("pont E2E Qt inactif: %v", data)
	}

	wantAlert := "Stream (Relai v1.2.1 - Mise à jour disponible sur GitHub (v1.3.0))"
	waitForCondition(t, 30*time.Second, "alerte de mise a jour visible dans l'onglet Stream", func() bool {
		tabs := snapshotEntries(client.snapshot(t), "tabs")
		return len(tabs) >= 2 && tabs[1]["text"] == wantAlert
	})
	saveScreenshot(t, client, dataDir, "ui-update-alert.png")

	writeStageFile(t, filepath.Join(dataDir, "test_update_check"), "1")
	if !waitProcessExit(cmd.Pid(), 45*time.Second) {
		t.Fatalf("TS3 ne s'est pas ferme apres lancement de l'installateur\nplugin.log:\n%s\nupdate.log:\n%s",
			tailString(readFileString(logPath), 3000),
			tailString(readFileString(filepath.Join(dataDir, "update.log")), 2000))
	}

	if code, err := cmd.ExitCode(); err != nil {
		t.Fatalf("code de sortie TS3: %v", err)
	} else if code != 0 {
		t.Fatalf("TS3 a quitte avec le code 0x%X", code)
	}

	pluginDir := filepath.Join(work, "appdata", "TS3Client", "plugins")
	markerPath := filepath.Join(pluginDir, filepath.FromSlash(updateE2EMarkerRel))
	updateLogPath := filepath.Join(dataDir, "update.log")
	copied := false
	copyDeadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(copyDeadline) {
		data, err := os.ReadFile(markerPath)
		if err == nil && string(data) == updateE2EMarkerContent &&
			strings.Contains(readFileString(updateLogPath), "mise a jour copiee") {
			copied = true
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !copied {
		markerErr := "absent"
		if _, err := os.Stat(markerPath); err != nil {
			markerErr = err.Error()
		}
		t.Fatalf("package local non copie dans %s (marqueur: %s)\nplugin.log:\n%s\nupdate.log:\n%s",
			pluginDir, markerErr, tailString(readFileString(logPath), 4000),
			tailString(readFileString(updateLogPath), 4000))
	}
	waitForCondition(t, 10*time.Second, "dossier de staging supprime par l'installateur", func() bool {
		stages, _ := filepath.Glob(filepath.Join(dataDir, "update-stage-*"))
		return len(stages) == 0
	})
	waitForCondition(t, 8*time.Second, "arret propre journalise apres mise a jour", func() bool {
		return strings.Contains(readFileString(logPath), "plugin arret") &&
			strings.Contains(readFileString(filepath.Join(dataDir, "qt.log")), "shutdown termine")
	})
	if _, err := os.Stat(filepath.Join(dataDir, "install_update.ps1")); err != nil {
		t.Fatalf("script d'installation absent: %v", err)
	}

	pluginLog := readFileString(logPath)
	for _, want := range []string{
		"verification mise a jour demandee par marqueur",
		"test update dialog",
		"confirm=true",
		"mise a jour Relai preparee",
	} {
		if !strings.Contains(pluginLog, want) {
			t.Fatalf("plugin.log sans %q:\n%s", want, tailString(pluginLog, 3000))
		}
	}

	state.mu.Lock()
	requests := append([]string(nil), state.requests...)
	userAgent := state.userAgent
	accept := state.accept
	state.mu.Unlock()
	wantRequests := []string{
		"GET /repos/damienguyot/relai/releases/latest",
		"GET /repos/damienguyot/relai/releases/latest",
		"GET /releases/download/" + updateE2ETag + "/relai.zip.sha256",
		"GET /releases/download/" + updateE2ETag + "/relai.zip",
	}
	if strings.Join(requests, "\n") != strings.Join(wantRequests, "\n") {
		t.Fatalf("requetes HTTP inattendues:\nobtenu: %v\nattendu: %v", requests, wantRequests)
	}
	if !strings.HasPrefix(userAgent, "Relai/") || !strings.Contains(accept, "application/vnd.github+json") {
		t.Fatalf("entetes HTTP inattendus: UA=%q Accept=%q", userAgent, accept)
	}
	t.Logf("mise a jour E2E validee: alerte v1.3.0, package local verifie (sha256, zip, copie), arret propre")
}
