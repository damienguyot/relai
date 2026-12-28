package main

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	markerDebug                 = "debug"
	markerDevDir                = "dev_dir"
	markerDevQtReload           = "dev_qt_reload"
	markerDevUpdate             = "dev_update"
	markerQtProbe               = "qt_probe"
	markerQtShotDialogs         = "qt_shot_dialogs"
	markerTestConnectCmd        = "test_connect_cmd"
	markerTestAutoShare         = "test_auto_share"
	markerTestShareAudio        = "test_share_audio"
	markerTestAudioPlayback     = "test_audio_playback"
	markerTestAutoWatch         = "test_auto_watch"
	markerTestExitMs            = "test_exit_ms"
	markerTestNoAudio           = "test_no_audio"
	markerTestQuit              = "test_quit"
	markerTestForceExit         = "test_force_exit"
	markerTestUpdateBaseURL     = "test_update_base_url"
	markerTestUpdateAutoConfirm = "test_update_auto_confirm"
	markerTestUpdateNoRelaunch  = "test_update_no_relaunch"
	markerTestUpdateCheck       = "test_update_check"
	// markerTestDataDir est lu dans le dossier du plugin (a cote de relai.dll),
	// pas dans le dossier de donnees : il permet aux tests E2E d'isoler les
	// donnees Relai quand le client TS3 est lance via ShellExecute avec un
	// environnement utilisateur standard.
	markerTestDataDir = "test_data_dir"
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
	data, err := os.ReadFile(path) //nolint:gosec // marqueur lu dans le dossier de donnees Relai
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
