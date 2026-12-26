//go:build relaidev

package main

import "testing"

func TestDevBuildTagForcesDevMode(t *testing.T) {
	if !devBuildEnabled {
		t.Fatal("build tag relaidev doit activer devBuildEnabled")
	}
	dir := t.TempDir()
	if !devModeEnabled(dir) {
		t.Fatal("devModeEnabled doit etre vrai avec -tags relaidev sans dev_dir")
	}
	if !devWatchEnabled(dir, `C:\plugins`) {
		t.Fatal("devWatchEnabled doit etre vrai avec -tags relaidev")
	}
}
