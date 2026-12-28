package main

import (
	"os"
	"path/filepath"
	"testing"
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
	t.Cleanup(func() {
		appDataDir = oldDir
		requestTS3QuitFn = oldQuit
		forceExitFn = oldExit
	})
	dir := t.TempDir()
	appDataDir = dir
	calls := 0
	requestTS3QuitFn = func() { calls++ }
	exitCalls := 0
	forceExitFn = func(int) { exitCalls++ }
	devWatchTick()
	if calls != 0 || exitCalls != 0 {
		t.Fatalf("arrets demandes sans marqueur: quit=%d exit=%d", calls, exitCalls)
	}
	if err := os.WriteFile(filepath.Join(dir, markerTestQuit), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	devWatchTick()
	if calls != 1 || exitCalls != 0 {
		t.Fatalf("arret demande: quit=%d exit=%d", calls, exitCalls)
	}
	if _, err := os.Stat(filepath.Join(dir, markerTestQuit)); !os.IsNotExist(err) {
		t.Fatal("marqueur test_quit non supprime")
	}
	if err := os.WriteFile(filepath.Join(dir, markerTestForceExit), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	devWatchTick()
	if calls != 1 || exitCalls != 1 {
		t.Fatalf("arret force demande: quit=%d exit=%d", calls, exitCalls)
	}
	if _, err := os.Stat(filepath.Join(dir, markerTestForceExit)); !os.IsNotExist(err) {
		t.Fatal("marqueur test_force_exit non supprime")
	}
	devWatchTick()
	if calls != 1 || exitCalls != 1 {
		t.Fatalf("arrets demandes deux fois: quit=%d exit=%d", calls, exitCalls)
	}
}
