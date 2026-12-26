package main

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	markerDebug          = "debug"
	markerDevDir         = "dev_dir"
	markerDevQtReload    = "dev_qt_reload"
	markerDevUpdate      = "dev_update"
	markerQtProbe        = "qt_probe"
	markerQtShotDialogs  = "qt_shot_dialogs"
	markerTestConnectCmd = "test_connect_cmd"
	markerTestAutoShare  = "test_auto_share"
	markerTestAutoWatch  = "test_auto_watch"
	markerTestExitMs     = "test_exit_ms"
)

func markerPath(dataDir, name string) string {
	if dataDir == "" {
		return ""
	}
	return filepath.Join(dataDir, name)
}

func hasMarker(dataDir, name string) bool {
	path := markerPath(dataDir, name)
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

func readMarker(dataDir, name string) string {
	path := markerPath(dataDir, name)
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
