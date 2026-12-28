package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"relai/helper/internal/native"
)

func TestResolvePluginDataDirOverride(t *testing.T) {
	base := t.TempDir()
	t.Setenv("APPDATA", base)
	pluginDir := t.TempDir()
	dataDir, err := ensurePluginDataDir(pluginDir)
	if err != nil {
		t.Fatalf("resolution par defaut: %v", err)
	}
	wantDefault := filepath.Join(base, "relai")
	if dataDir != wantDefault {
		t.Fatalf("dataDir par defaut = %q, attendu %q", dataDir, wantDefault)
	}

	override := filepath.Join(t.TempDir(), "relai-data")
	if err := os.WriteFile(filepath.Join(pluginDir, markerTestDataDir), []byte(override+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dataDir, err = ensurePluginDataDir(pluginDir)
	if err != nil {
		t.Fatalf("resolution avec marqueur: %v", err)
	}
	if dataDir != override {
		t.Fatalf("dataDir surcharge = %q, attendu %q", dataDir, override)
	}
	if st, err := os.Stat(override); err != nil || !st.IsDir() {
		t.Fatalf("dossier de donnees non cree: %v", err)
	}
}

func TestResolvePluginDataDirRejectsRelativeOverride(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	pluginDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(pluginDir, markerTestDataDir), []byte("relatif\\data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ensurePluginDataDir(pluginDir); err == nil {
		t.Fatal("test_data_dir relatif doit etre refuse")
	}
}

func TestAudioTestMarkersEnableShareAndPlayback(t *testing.T) {
	saved := hooks
	t.Cleanup(func() { hooks = saved })
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, markerDevDir), []byte(t.TempDir()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, markerTestNoAudio), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, markerTestAudioPlayback), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, markerTestShareAudio), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RELAI_TEST_NO_AUDIO", "1")
	loadTestHooks(dir)
	if got := os.Getenv("RELAI_TEST_NO_AUDIO"); got != "0" {
		t.Fatalf("sortie audio attendue active: RELAI_TEST_NO_AUDIO=%q", got)
	}
	if !hooks.audioPlayback || !hooks.shareAudio {
		t.Fatalf("marqueurs audio non charges: %+v", hooks)
	}
}

func TestAutoWatchMarkerSelectsStreamByName(t *testing.T) {
	saved := hooks
	t.Cleanup(func() { hooks = saved })
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, markerDevDir), []byte(t.TempDir()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, markerTestAutoWatch), []byte("Flux TS6\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	loadTestHooks(dir)
	streams := []native.StreamItem{
		{ID: "self", Name: "Partage d'ecran"},
		{ID: "target", Name: "Flux TS6 E2E"},
	}
	target, ok := hooks.autoWatchTarget(streams)
	if !ok || target.ID != "target" {
		t.Fatalf("cible auto watch = %+v ok=%v, attendu target", target, ok)
	}
	if _, ok := hooks.autoWatchTarget([]native.StreamItem{{ID: "self", Name: "Partage d'ecran"}}); ok {
		t.Fatal("aucun flux ne doit correspondre au filtre")
	}
}

func TestTestNoAudioMarkerSetsGuard(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, markerDevDir), []byte(t.TempDir()), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RELAI_TEST_NO_AUDIO", "0")
	loadTestHooks(dir)
	if got := os.Getenv("RELAI_TEST_NO_AUDIO"); got != "0" {
		t.Fatalf("sans marqueur test_no_audio: %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, markerTestNoAudio), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	loadTestHooks(dir)
	if got := os.Getenv("RELAI_TEST_NO_AUDIO"); got != "1" {
		t.Fatalf("avec marqueur test_no_audio: %q", got)
	}
}

func TestTestQuitMarkerRequestsShutdown(t *testing.T) {
	oldDir := appDataDir
	oldQuit := requestTS3QuitFn
	oldExit := forceExitFn
	oldManual := manualUpdateCheckFn
	t.Cleanup(func() {
		appDataDir = oldDir
		requestTS3QuitFn = oldQuit
		forceExitFn = oldExit
		manualUpdateCheckFn = oldManual
	})
	dir := t.TempDir()
	appDataDir = dir
	calls := 0
	requestTS3QuitFn = func() { calls++ }
	exitCalls := 0
	forceExitFn = func(int) { exitCalls++ }
	manualCalls := 0
	manualUpdateCheckFn = func() { manualCalls++ }
	devWatchTick()
	if calls != 0 || exitCalls != 0 || manualCalls != 0 {
		t.Fatalf("arrets demandes sans marqueur: quit=%d exit=%d update=%d", calls, exitCalls, manualCalls)
	}
	if err := os.WriteFile(filepath.Join(dir, markerTestQuit), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	devWatchTick()
	if calls != 1 || exitCalls != 0 || manualCalls != 0 {
		t.Fatalf("arret demande: quit=%d exit=%d update=%d", calls, exitCalls, manualCalls)
	}
	if _, err := os.Stat(filepath.Join(dir, markerTestQuit)); !os.IsNotExist(err) {
		t.Fatal("marqueur test_quit non supprime")
	}
	if err := os.WriteFile(filepath.Join(dir, markerTestForceExit), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	devWatchTick()
	if calls != 1 || exitCalls != 1 || manualCalls != 0 {
		t.Fatalf("arret force demande: quit=%d exit=%d update=%d", calls, exitCalls, manualCalls)
	}
	if _, err := os.Stat(filepath.Join(dir, markerTestForceExit)); !os.IsNotExist(err) {
		t.Fatal("marqueur test_force_exit non supprime")
	}
	if err := os.WriteFile(filepath.Join(dir, markerTestUpdateCheck), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	devWatchTick()
	if calls != 1 || exitCalls != 1 || manualCalls != 1 {
		t.Fatalf("verification mise a jour demandee: quit=%d exit=%d update=%d", calls, exitCalls, manualCalls)
	}
	if _, err := os.Stat(filepath.Join(dir, markerTestUpdateCheck)); !os.IsNotExist(err) {
		t.Fatal("marqueur test_update_check non supprime")
	}
	devWatchTick()
	if calls != 1 || exitCalls != 1 || manualCalls != 1 {
		t.Fatalf("arrets demandes deux fois: quit=%d exit=%d update=%d", calls, exitCalls, manualCalls)
	}
}

func TestUpdateTestHooksOverrideEndpointsDialogAndRelaunch(t *testing.T) {
	oldLatest, oldDownload := updateLatestReleaseURL, updateDownloadBaseURL
	oldDialog := updateDialogFunc
	oldApp, oldPlugin := appDataDir, pluginDir
	oldStarter, oldQuit, oldDelay := commandStarter, requestTS3QuitFn, fullUpdateDelay
	t.Cleanup(func() {
		updateLatestReleaseURL, updateDownloadBaseURL = oldLatest, oldDownload
		updateDialogFunc = oldDialog
		appDataDir, pluginDir = oldApp, oldPlugin
		commandStarter, requestTS3QuitFn, fullUpdateDelay = oldStarter, oldQuit, oldDelay
	})
	updateLatestReleaseURL, updateDownloadBaseURL = relaiGitHubLatestReleaseURL, relaiGitHubDownloadBaseURL

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, markerDevDir), []byte(t.TempDir()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, markerTestUpdateBaseURL), []byte("http://127.0.0.1:4567/path"), 0o600); err != nil {
		t.Fatal(err)
	}
	loadTestHooks(dir)
	if updateLatestReleaseURL != relaiGitHubLatestReleaseURL || updateDownloadBaseURL != relaiGitHubDownloadBaseURL {
		t.Fatalf("URL invalide acceptee: latest=%q download=%q", updateLatestReleaseURL, updateDownloadBaseURL)
	}
	if err := os.WriteFile(filepath.Join(dir, markerTestUpdateBaseURL), []byte("http://127.0.0.1:4567/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, markerTestUpdateAutoConfirm), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, markerTestUpdateNoRelaunch), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	loadTestHooks(dir)
	if updateLatestReleaseURL != "http://127.0.0.1:4567/repos/damienguyot/relai/releases/latest" ||
		updateDownloadBaseURL != "http://127.0.0.1:4567/releases/download" {
		t.Fatalf("URL surchargees: latest=%q download=%q", updateLatestReleaseURL, updateDownloadBaseURL)
	}
	if !updateDialogFunc("test", "texte", true) {
		t.Fatal("dialogue de test doit confirmer")
	}

	appDataDir = dir
	pluginDir = t.TempDir()
	fullUpdateDelay = 0
	requestTS3QuitFn = func() {}
	var started *exec.Cmd
	commandStarter = func(cmd *exec.Cmd) error {
		started = cmd
		return nil
	}
	if err := launchUpdateInstaller(t.TempDir()); err != nil {
		t.Fatalf("lancement installateur: %v", err)
	}
	if started == nil {
		t.Fatal("installateur non lance")
	}
	args := strings.Join(started.Args, " ")
	if !strings.Contains(args, "relai-e2e-relaunch-disabled") {
		t.Fatalf("relaunch non neutralise: %q", args)
	}
}
