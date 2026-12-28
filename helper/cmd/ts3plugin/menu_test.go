package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMenuIgnoresRemovedFullUpdateEntry(t *testing.T) {
	oldAppDataDir := appDataDir
	oldStartFullUpdate := startFullUpdateFn
	t.Cleanup(func() {
		appDataDir = oldAppDataDir
		startFullUpdateFn = oldStartFullUpdate
	})
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, markerDevDir), []byte(t.TempDir()), 0o600); err != nil {
		t.Fatal(err)
	}
	appDataDir = dir
	called := make(chan struct{}, 1)
	startFullUpdateFn = func() { called <- struct{}{} }

	goTs3OnMenu(5)
	select {
	case <-called:
		t.Fatal("l'entree de menu 5 ne doit plus lancer de mise a jour complete")
	case <-time.After(50 * time.Millisecond):
	}
}
