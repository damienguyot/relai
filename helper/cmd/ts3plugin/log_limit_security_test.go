package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPluginLogFileIsBounded(t *testing.T) {
	saveCmdGlobals(t)
	dir := t.TempDir()
	debugEnabled = false
	verboseLogging.Store(false)
	setupLogger(dir)
	if logFile == nil {
		t.Fatal("plugin.log non ouvert")
	}
	t.Cleanup(func() {
		if logFile != nil {
			_ = logFile.Close()
			logFile = nil
		}
	})
	line := strings.Repeat("x", 1<<20)
	for range 5 {
		logger.Info("rx", "line", line)
	}
	data, err := os.ReadFile(filepath.Join(dir, "plugin.log")) //nolint:gosec // plugin.log dans un dossier temporaire de test
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > 4<<20 {
		t.Fatalf("plugin.log non borne: %d octets > %d", len(data), 4<<20)
	}
	if len(data) == 0 {
		t.Fatal("plugin.log vide")
	}
}
