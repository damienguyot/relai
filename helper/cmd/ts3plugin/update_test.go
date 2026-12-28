package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"relai/helper/internal/config"
	"relai/helper/internal/native"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func withUpdateTransport(t *testing.T, fn roundTripFunc) {
	t.Helper()
	saved := updateHTTPClient
	updateHTTPClient = &http.Client{Transport: fn}
	t.Cleanup(func() { updateHTTPClient = saved })
}

func httpResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func mustReleaseTag(t *testing.T, raw string) releaseTag {
	t.Helper()
	tag, ok := parseReleaseTag(raw)
	if !ok {
		t.Fatalf("tag refuse: %q", raw)
	}
	return tag
}

func buildUpdateZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func validUpdateZip(t *testing.T) []byte {
	t.Helper()
	return buildUpdateZip(t, map[string]string{
		"relai.dll":                 "fake-dll",
		"relai-qt.dll":              "fake-qt",
		"relai/relai-audio.exe":     "fake-audio",
		"relai/ffmpeg.exe":          "fake-ffmpeg",
		"relai/relai-video.dll":     "fake-video",
		"relai/stream-starting.mp3": "fake-mp3",
	})
}

func TestParseReleaseTagAndVersionOrder(t *testing.T) {
	for _, raw := range []string{"v1.1.0-ts3.6.2", "v12.34.56-ts6.0.0", "v0.0.1-ts3.6.2"} {
		if _, ok := parseReleaseTag(raw); !ok {
			t.Errorf("tag valide refuse: %q", raw)
		}
	}
	for _, raw := range []string{
		"", "1.1.0-ts3.6.2", "v1.1-ts3.6.2", "v1.1.0-ts3.6", "v1.1.0", "v1.1.0-ts3.6.2-extra",
		"v1.1.0-ts3.6.x", "v1.1.0-ts3.6.2.1", "v-1.1.0-ts3.6.2", "v1234567.0.0-ts3.6.2",
	} {
		if _, ok := parseReleaseTag(raw); ok {
			t.Errorf("tag invalide accepte: %q", raw)
		}
	}
	a := mustReleaseTag(t, "v1.10.0-ts3.6.2")
	b := mustReleaseTag(t, "v1.9.9-ts3.6.2")
	if !a.plugin.greater(b.plugin) || b.plugin.greater(a.plugin) || a.plugin.equal(b.plugin) {
		t.Fatal("comparaison de versions incorrecte")
	}
}

func TestEvaluateUpdateChecksTSVersionThenPlugin(t *testing.T) {
	current, _ := parseVersionNumber("1.2.0")
	localTS, _ := parseVersionNumber("3.6.2")
	cases := []struct {
		tag  string
		want updateStatus
	}{
		{"v1.3.0-ts3.6.2", updateAvailable},
		{"v1.2.0-ts3.6.2", updateUpToDate},
		{"v1.0.9-ts3.6.2", updateUpToDate},
		{"v1.3.0-ts3.6.3", updateIncompatibleTS},
		{"v1.10.0-ts3.6.2", updateAvailable},
	}
	for _, tc := range cases {
		got := evaluateUpdate(current, localTS, mustReleaseTag(t, tc.tag))
		if got.Status != tc.want {
			t.Errorf("tag %s: statut %v, attendu %v", tc.tag, got.Status, tc.want)
		}
	}
}

func TestHardcodedGitHubURLs(t *testing.T) {
	if relaiGitHubRepoURL != "https://github.com/damienguyot/relai" {
		t.Fatalf("URL du depot = %q", relaiGitHubRepoURL)
	}
	if relaiGitHubLatestReleaseURL != "https://api.github.com/repos/damienguyot/relai/releases/latest" {
		t.Fatalf("URL API = %q", relaiGitHubLatestReleaseURL)
	}
	tag := mustReleaseTag(t, "v1.3.0-ts3.6.2")
	want := "https://github.com/damienguyot/relai/releases/download/v1.3.0-ts3.6.2/relai.zip"
	if got := releaseAssetURL(tag, "relai.zip"); got != want {
		t.Fatalf("URL archive = %q, attendu %q", got, want)
	}
}

func TestCheckForUpdateQueriesGitHub(t *testing.T) {
	var seenURL, seenUA, seenAccept string
	withUpdateTransport(t, func(r *http.Request) (*http.Response, error) {
		seenURL = r.URL.String()
		seenUA = r.Header.Get("User-Agent")
		seenAccept = r.Header.Get("Accept")
		return httpResponse(http.StatusOK, `{"tag_name":"v1.3.0-ts3.6.2","draft":false,"prerelease":false}`), nil
	})
	result, err := checkForUpdate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != updateAvailable || result.Latest.plugin.String() != "1.3.0" || result.Latest.ts.String() != "3.6.2" {
		t.Fatalf("resultat = %+v", result)
	}
	if seenURL != relaiGitHubLatestReleaseURL || !strings.HasPrefix(seenUA, "Relai/") || seenAccept == "" {
		t.Fatalf("requete GitHub = url=%q ua=%q accept=%q", seenURL, seenUA, seenAccept)
	}
}

func TestCheckForUpdateRejectsBadResponses(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"http", http.StatusNotFound, `{}`},
		{"json", http.StatusOK, `{not json`},
		{"tag", http.StatusOK, `{"tag_name":"v1.2.0"}`},
		{"trop gros", http.StatusOK, strings.Repeat("x", maxReleaseJSONBytes+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withUpdateTransport(t, func(*http.Request) (*http.Response, error) {
				return httpResponse(tc.status, tc.body), nil
			})
			if _, err := checkForUpdate(context.Background()); err == nil {
				t.Fatal("erreur attendue")
			}
		})
	}
}

type countingNotifier struct {
	count atomic.Int32
}

func (n *countingNotifier) Notify()      { n.count.Add(1) }
func (n *countingNotifier) NotifyFrame() {}

func TestUpdateAlertStateAndPreference(t *testing.T) {
	r := newHostRouter(t.TempDir())
	ui := &countingNotifier{}
	r.attachUI(ui)
	ui.count.Store(0)
	r.applyUpdateAlertResult(updateCheckResult{Status: updateAvailable, Latest: mustReleaseTag(t, "v1.3.0-ts3.6.2")})
	if got := r.updateVersionForState(); got != "1.3.0" {
		t.Fatalf("version d'alerte = %q", got)
	}
	if ui.count.Load() != 1 {
		t.Fatalf("notifications = %d", ui.count.Load())
	}
	st := stateFromSnapshot(native.Snapshot{}, config.Default(), r.updateVersionForState())
	if st.PluginVersion != pluginVersion || !st.ShowUpdateAlert || st.UpdateVersion != "1.3.0" {
		t.Fatalf("etat Qt = %+v", st)
	}
	off := false
	r.setOptionsWithSound(false, true, nil, nil, nil, nil, nil, &off)
	if prefs := r.preferences(); prefs.ShowUpdateAlert {
		t.Fatalf("preference desactivee non persistee: %+v", prefs)
	}
	if got := r.updateVersionForState(); got != "" {
		t.Fatalf("alerte encore exposee apres desactivation: %q", got)
	}
	if loaded, err := config.Load(r.dataDir); err != nil || loaded.ShowUpdateAlert {
		t.Fatalf("config rechargee = %+v err=%v", loaded, err)
	}
	st = stateFromSnapshot(native.Snapshot{}, r.preferences(), "")
	if st.ShowUpdateAlert {
		t.Fatal("showUpdateAlert doit etre faux dans l'etat")
	}
	r.closeAll()
}

func TestStartupUpdateCheckStoresResultAndHonorsPreference(t *testing.T) {
	withUpdateTransport(t, func(*http.Request) (*http.Response, error) {
		return httpResponse(http.StatusOK, `{"tag_name":"v1.3.0-ts3.6.2"}`), nil
	})
	r := newHostRouter(t.TempDir())
	t.Cleanup(r.closeAll)
	r.startStartupUpdateCheck()
	deadline := time.Now().Add(time.Second)
	for r.updateVersionForState() == "" && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := r.updateVersionForState(); got != "1.3.0" {
		t.Fatalf("resultat demarrage = %q", got)
	}

	var calls atomic.Int32
	withUpdateTransport(t, func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return httpResponse(http.StatusOK, `{"tag_name":"v1.3.0-ts3.6.2"}`), nil
	})
	r2 := newHostRouter(t.TempDir())
	t.Cleanup(r2.closeAll)
	off := false
	r2.setOptionsWithSound(false, true, nil, nil, nil, nil, nil, &off)
	r2.startStartupUpdateCheck()
	time.Sleep(40 * time.Millisecond)
	if calls.Load() != 0 {
		t.Fatalf("check lance malgre l'alerte desactivee: %d", calls.Load())
	}
}

func TestManualUpdateCheckInstallsAfterConfirmation(t *testing.T) {
	zipData := validUpdateZip(t)
	sum := sha256.Sum256(zipData)
	checksum := hex.EncodeToString(sum[:])
	tag := "v1.3.0-ts3.6.2"
	withUpdateTransport(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case relaiGitHubLatestReleaseURL:
			return httpResponse(http.StatusOK, `{"tag_name":"`+tag+`"}`), nil
		case relaiGitHubDownloadBaseURL + "/" + tag + "/relai.zip.sha256":
			return httpResponse(http.StatusOK, checksum+"  relai.zip\n"), nil
		case relaiGitHubDownloadBaseURL + "/" + tag + "/relai.zip":
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(zipData))}, nil
		default:
			t.Fatalf("URL inattendue: %s", r.URL)
			return nil, nil
		}
	})

	savedApp, savedPlugin := appDataDir, pluginDir
	savedStarter, savedQuit, savedDelay := commandStarter, requestTS3QuitFn, fullUpdateDelay
	savedDialog := updateDialogFunc
	t.Cleanup(func() {
		appDataDir, pluginDir = savedApp, savedPlugin
		commandStarter, requestTS3QuitFn, fullUpdateDelay = savedStarter, savedQuit, savedDelay
		updateDialogFunc = savedDialog
	})
	appDataDir = t.TempDir()
	pluginDir = t.TempDir()
	fullUpdateDelay = 0
	var startedCmd *exec.Cmd
	commandStarter = func(cmd *exec.Cmd) error {
		startedCmd = cmd
		return nil
	}
	quit := 0
	requestTS3QuitFn = func() { quit++ }
	var dialogTexts []string
	updateDialogFunc = func(title, text string, confirm bool) bool {
		dialogTexts = append(dialogTexts, title+"|"+text)
		return confirm
	}
	r := newHostRouter(t.TempDir())
	defer r.closeAll()
	r.runManualUpdateCheck()
	if len(dialogTexts) != 1 || !strings.Contains(dialogTexts[0], "TeamSpeak doit redémarrer") {
		t.Fatalf("dialogues = %v", dialogTexts)
	}
	if startedCmd == nil || quit != 1 {
		t.Fatalf("installation non lancee: cmd=%v quit=%d", startedCmd, quit)
	}
	if startedCmd.SysProcAttr == nil || startedCmd.SysProcAttr.CreationFlags != 0x08000000 {
		t.Fatalf("lancement PowerShell doit utiliser CREATE_NO_WINDOW: %+v", startedCmd.SysProcAttr)
	}
	if _, err := os.Stat(filepath.Join(appDataDir, "install_update.ps1")); err != nil {
		t.Fatalf("script d'installation absent: %v", err)
	}
	args := strings.Join(startedCmd.Args, " ")
	if !strings.Contains(args, pluginDir) || !strings.Contains(args, "update-stage-") {
		t.Fatalf("arguments du script = %q", args)
	}
	if r.updateVersionForState() != "1.3.0" {
		t.Fatalf("etat d'alerte apres verification manuelle = %q", r.updateVersionForState())
	}
	stages, _ := filepath.Glob(filepath.Join(appDataDir, "update-stage-*"))
	if len(stages) != 1 {
		t.Fatalf("dossier de staging = %v", stages)
	}
}

func TestManualUpdateCheckCancelledClosesPopup(t *testing.T) {
	withUpdateTransport(t, func(*http.Request) (*http.Response, error) {
		return httpResponse(http.StatusOK, `{"tag_name":"v1.3.0-ts3.6.2"}`), nil
	})
	savedDialog := updateDialogFunc
	savedStarter := commandStarter
	t.Cleanup(func() {
		updateDialogFunc = savedDialog
		commandStarter = savedStarter
	})
	var confirm bool
	updateDialogFunc = func(_, _ string, yesNo bool) bool {
		confirm = yesNo
		return false
	}
	commandStarter = func(*exec.Cmd) error {
		t.Fatal("installation ne doit pas demarrer sans confirmation")
		return nil
	}
	r := newHostRouter(t.TempDir())
	defer r.closeAll()
	r.runManualUpdateCheck()
	if !confirm {
		t.Fatal("popup de confirmation attendue")
	}
}

func TestManualUpdateCheckReportsUpToDateAndIncompatible(t *testing.T) {
	for _, tc := range []struct {
		tag        string
		wantInText string
	}{
		{"v1.2.0-ts3.6.2", "à jour"},
		{"v1.3.0-ts3.6.3", "incompatible"},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			withUpdateTransport(t, func(*http.Request) (*http.Response, error) {
				return httpResponse(http.StatusOK, `{"tag_name":"`+tc.tag+`"}`), nil
			})
			savedDialog := updateDialogFunc
			t.Cleanup(func() { updateDialogFunc = savedDialog })
			var gotConfirm bool
			var gotText string
			updateDialogFunc = func(_, text string, confirm bool) bool {
				gotText = text
				gotConfirm = confirm
				return false
			}
			r := newHostRouter(t.TempDir())
			defer r.closeAll()
			r.runManualUpdateCheck()
			if gotConfirm || !strings.Contains(gotText, tc.wantInText) {
				t.Fatalf("dialogue confirm=%v texte=%q", gotConfirm, gotText)
			}
		})
	}
}

func TestApplyReleaseUpdateRejectsBadChecksum(t *testing.T) {
	zipData := validUpdateZip(t)
	withUpdateTransport(t, func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.String(), ".sha256") {
			return httpResponse(http.StatusOK, strings.Repeat("0", 64)+"  relai.zip\n"), nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(zipData))}, nil
	})
	savedApp, savedPlugin, savedStarter := appDataDir, pluginDir, commandStarter
	t.Cleanup(func() { appDataDir, pluginDir, commandStarter = savedApp, savedPlugin, savedStarter })
	appDataDir = t.TempDir()
	pluginDir = t.TempDir()
	commandStarter = func(*exec.Cmd) error {
		t.Fatal("installation ne doit pas demarrer avec un mauvais checksum")
		return nil
	}
	err := applyReleaseUpdate(context.Background(), mustReleaseTag(t, "v1.3.0-ts3.6.2"))
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("erreur checksum attendue: %v", err)
	}
	if entries, _ := os.ReadDir(appDataDir); len(entries) != 0 {
		t.Fatalf("fichiers temporaires laisses: %v", entries)
	}
}

func TestExtractUpdateZipValidatesPathsAndLayout(t *testing.T) {
	root := t.TempDir()
	stage := filepath.Join(root, "stage")
	if err := os.MkdirAll(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(root, "valid.zip")
	if err := os.WriteFile(zipPath, validUpdateZip(t), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := extractUpdateZip(zipPath, stage, defaultUpdateZipLimits); err != nil {
		t.Fatalf("archive valide refusee: %v", err)
	}
	if err := validateUpdateStage(stage); err != nil {
		t.Fatalf("stage valide refuse: %v", err)
	}

	for _, bad := range []string{"../evil.txt", "/abs.txt", "relai/../../evil.txt", `relai\..\evil.txt`, "C:/evil.txt", "a\x00b"} {
		badZip := filepath.Join(root, "bad.zip")
		if err := os.WriteFile(badZip, buildUpdateZip(t, map[string]string{bad: "x"}), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := extractUpdateZip(badZip, filepath.Join(root, "bad-stage"), defaultUpdateZipLimits); err == nil {
			t.Errorf("entree dangereuse acceptee: %q", bad)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "evil.txt")); err == nil {
		t.Fatal("fichier ecrit hors du dossier de staging")
	}

	limited := filepath.Join(root, "limited-stage")
	zipPath2 := filepath.Join(root, "valid2.zip")
	if err := os.WriteFile(zipPath2, validUpdateZip(t), 0o600); err != nil {
		t.Fatal(err)
	}
	limits := updateZipLimits{maxEntries: 1, maxFileBytes: 1024, maxTotalBytes: 1024}
	if err := extractUpdateZip(zipPath2, limited, limits); err == nil {
		t.Fatal("limite de nombre d'entrees ignoree")
	}
}

func TestExtractUpdateZipAcceptsWindowsSeparators(t *testing.T) {
	root := t.TempDir()
	stage := filepath.Join(root, "stage")
	zipPath := filepath.Join(root, "windows.zip")
	zipData := buildUpdateZip(t, map[string]string{
		"relai.dll":                 "fake-dll",
		"relai-qt.dll":              "fake-qt",
		`relai\relai-audio.exe`:     "fake-audio",
		`relai\ffmpeg.exe`:          "fake-ffmpeg",
		`relai\relai-video.dll`:     "fake-video",
		`relai\stream-starting.mp3`: "fake-mp3",
	})
	if err := os.WriteFile(zipPath, zipData, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := extractUpdateZip(zipPath, stage, defaultUpdateZipLimits); err != nil {
		t.Fatalf("archive a separateurs Windows refusee: %v", err)
	}
	if err := validateUpdateStage(stage); err != nil {
		t.Fatalf("stage Windows refuse: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(stage, "relai", "ffmpeg.exe")) //nolint:gosec // fichier temporaire du harnais de test
	if err != nil || string(data) != "fake-ffmpeg" {
		t.Fatalf("contenu extrait = %q err=%v", data, err)
	}
}

func TestExtractUpdateZipRejectsSymlinkAndMissingFiles(t *testing.T) {
	root := t.TempDir()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	hdr := &zip.FileHeader{Name: "relai.dll"}
	hdr.SetMode(os.ModeSymlink | 0o777)
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("target"))
	_ = zw.Close()
	zipPath := filepath.Join(root, "link.zip")
	if err := os.WriteFile(zipPath, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := extractUpdateZip(zipPath, filepath.Join(root, "stage"), defaultUpdateZipLimits); err == nil {
		t.Fatal("lien symbolique accepte")
	}
	shortZip := filepath.Join(root, "short.zip")
	if err := os.WriteFile(shortZip, buildUpdateZip(t, map[string]string{"relai.dll": "x"}), 0o600); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(root, "short-stage")
	if err := os.MkdirAll(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := extractUpdateZip(shortZip, stage, defaultUpdateZipLimits); err != nil {
		t.Fatal(err)
	}
	if err := validateUpdateStage(stage); err == nil {
		t.Fatal("fichiers requis manquants acceptes")
	}
}
