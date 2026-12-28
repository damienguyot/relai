package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDevModeRequiresExplicitDevDirOrBuildTag(t *testing.T) {
	dir := t.TempDir()
	if got, want := devModeEnabled(dir), devBuildEnabled; got != want {
		t.Fatalf("devModeEnabled sans marqueur = %v, attendu %v", got, want)
	}
	if err := os.WriteFile(filepath.Join(dir, "dev_dir"), []byte("   \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, want := devModeEnabled(dir), devBuildEnabled; got != want {
		t.Fatalf("devModeEnabled marqueur vide = %v, attendu %v", got, want)
	}
	if err := os.WriteFile(filepath.Join(dir, "dev_dir"), []byte("C:\\dev\\relai\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !devModeEnabled(dir) {
		t.Fatal("devModeEnabled doit etre vrai avec un dev_dir non vide")
	}
}

func TestDevWatchRequiresPluginDirAndDevMode(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "dev_dir"), []byte("C:\\dev\\relai"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := devWatchEnabled(dir, ""); got {
		t.Fatal("devWatchEnabled sans pluginDir doit etre faux")
	}
	if got := devWatchEnabled(dir, `C:\plugins`); !got {
		t.Fatal("devWatchEnabled avec dev_dir doit etre vrai")
	}
	emptyDir := t.TempDir()
	if got := devWatchEnabled(emptyDir, `C:\plugins`); got != devBuildEnabled {
		t.Fatalf("devWatchEnabled sans dev_dir = %v, attendu %v", got, devBuildEnabled)
	}
}

func TestReloadQtOrdersUnloadThenInstallThenLoad(t *testing.T) {
	var order []string
	err := runReloadSteps(
		func() { order = append(order, "unload") },
		func() error { order = append(order, "install"); return nil },
		func() error { order = append(order, "load"); return nil },
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(order, ","); got != "unload,install,load" {
		t.Fatalf("ordre reload = %s", got)
	}

	order = nil
	loadErr := errors.New("load failed")
	err = runReloadSteps(
		func() { order = append(order, "unload") },
		func() error { order = append(order, "install"); return errors.New("copie impossible") },
		func() error { order = append(order, "load"); return loadErr },
	)
	if !errors.Is(err, loadErr) {
		t.Fatalf("erreur load = %v", err)
	}
	if got := strings.Join(order, ","); got != "unload,install,load" {
		t.Fatalf("ordre reload avec copie en erreur = %s", got)
	}
}

func TestFullUpdateScriptPollsImmediateAndCopiesAllBinaries(t *testing.T) {
	src := t.TempDir()
	for _, name := range []string{"relai.dll", "relai-qt.dll", "relai-audio.exe"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	script := fullUpdateScript(src)
	if strings.Contains(script, "Wait-Process") {
		t.Fatal("le script ne doit pas utiliser Wait-Process (delai de 30 s observe)")
	}
	for _, want := range []string{
		"Get-Process -Id $WaitPid",
		"relai.dll",
		"relai-qt.dll",
		"relai-audio.exe",
		"relai-video.dll",
		"ffmpeg.exe",
		"Get-ChildItem -LiteralPath $soundSourceDir -Filter '*.mp3' -File",
		"ts3-screenshare.dll",
		"ts6share.dll",
		"Start-Process -FilePath $Exe",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("script update sans %q", want)
		}
	}
}

func TestLoadTestHooksOnlyInDevMode(t *testing.T) {
	saved := hooks
	t.Cleanup(func() { hooks = saved })
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "test_connect_cmd"), []byte("connect_cmd\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test_auto_share"), []byte("screen\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test_auto_watch"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	loadTestHooks(dir)
	if devBuildEnabled {
		if hooks.connectCmd != "connect_cmd" || hooks.autoShare != "screen" || hooks.autoWatch != "1" {
			t.Fatalf("hooks dev attendus avec build tag, obtenu %+v", hooks)
		}
	} else if hooks != (testHooks{}) {
		t.Fatalf("hooks de test actifs sans dev_dir ni build tag: %+v", hooks)
	}

	if err := os.WriteFile(filepath.Join(dir, "dev_dir"), []byte(`C:\dev\relai`), 0o600); err != nil {
		t.Fatal(err)
	}
	loadTestHooks(dir)
	if hooks.connectCmd != "connect_cmd" || hooks.autoShare != "screen" || hooks.autoWatch != "1" {
		t.Fatalf("hooks dev non charges avec dev_dir: %+v", hooks)
	}
}
