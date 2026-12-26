package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMarkerHelpers(t *testing.T) {
	if got := markerPath("", markerDebug); got != "" {
		t.Fatalf("markerPath vide = %q", got)
	}
	if hasMarker("", markerDebug) || readMarker("", markerDebug) != "" {
		t.Fatal("marqueur sans dossier doit etre absent")
	}
	dir := t.TempDir()
	if hasMarker(dir, markerDebug) || readMarker(dir, markerDebug) != "" {
		t.Fatal("marqueur absent detecte")
	}
	if err := os.WriteFile(markerPath(dir, markerDebug), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !hasMarker(dir, markerDebug) || readMarker(dir, markerDebug) != "" {
		t.Fatal("marqueur vide mal detecte")
	}
	if err := os.WriteFile(markerPath(dir, markerDevDir), []byte("  C:\\src\\relai \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readMarker(dir, markerDevDir); got != `C:\src\relai` {
		t.Fatalf("readMarker = %q", got)
	}
}

func TestInitPluginRuntimeOwnsDataDirAndDebugFlag(t *testing.T) {
	oldDir, oldDebug := appDataDir, debugEnabled
	t.Cleanup(func() {
		appDataDir = oldDir
		debugEnabled = oldDebug
	})
	dir := t.TempDir()
	initPluginRuntime(dir)
	if appDataDir != dir || debugEnabled {
		t.Fatalf("runtime init sans marqueur: dir=%q debug=%v", appDataDir, debugEnabled)
	}
	if err := os.WriteFile(filepath.Join(dir, markerDebug), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	initPluginRuntime(dir)
	if !debugEnabled {
		t.Fatal("runtime init doit activer debugEnabled avec le marqueur debug")
	}
	r := newHostRouter(dir)
	if !r.debug {
		t.Fatal("newHostRouter doit lire le meme marqueur debug")
	}
}
