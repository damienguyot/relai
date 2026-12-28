package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"relai/helper/internal/config"
	"relai/helper/internal/media"
)

const (
	streamStartAlias = "relai_stream_start"
	streamStopAlias  = "relai_stream_stop"
	streamStartSound = config.DefaultStreamStartSound
	streamStopSound  = config.DefaultStreamStopSound
	streamStartLabel = "demarrage"
	streamStopLabel  = "arret"
)

var (
	mciSendStringW = windows.NewLazySystemDLL("winmm.dll").NewProc("mciSendStringW")
	soundMu        sync.Mutex
)

func existingSoundFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func streamSoundDirs(pluginDir, dataDir, workDir string) []string {
	var dirs []string
	if pluginDir != "" {
		dirs = append(dirs,
			filepath.Join(pluginDir, "relai"),
			pluginDir,
		)
	}
	if dataDir != "" {
		dirs = append(dirs, dataDir)
	}
	if workDir != "" {
		dirs = append(dirs,
			filepath.Join(workDir, "assets"),
			filepath.Join(workDir, "relai"),
		)
	}
	return dirs
}

func streamSoundPathIn(fileName, customPath, pluginDir, dataDir, workDir string) string {
	dirs := streamSoundDirs(pluginDir, dataDir, workDir)
	if custom := strings.TrimSpace(customPath); custom != "" {
		if existingSoundFile(custom) {
			return custom
		}
		if filepath.Base(custom) == custom {
			for _, dir := range dirs {
				if p := filepath.Join(dir, custom); existingSoundFile(p) {
					return p
				}
			}
		}
	}
	for _, dir := range dirs {
		if p := filepath.Join(dir, fileName); existingSoundFile(p) {
			return p
		}
	}
	return ""
}

func streamSoundBankNames() []string {
	wd, _ := os.Getwd()
	seen := map[string]bool{}
	for _, dir := range streamSoundDirs(pluginDir, appDataDir, wd) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".mp3") {
				continue
			}
			seen[entry.Name()] = true
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func streamSoundPath(fileName, customPath string) string {
	wd, _ := os.Getwd()
	return streamSoundPathIn(fileName, customPath, pluginDir, appDataDir, wd)
}

func streamSoundOpenCommand(alias, path string) string {
	return fmt.Sprintf(`open "%s" type mpegvideo alias %s`, strings.ReplaceAll(path, `"`, ""), alias)
}

func mciSendString(cmd string) uintptr {
	ptr, err := windows.UTF16PtrFromString(cmd)
	if err != nil {
		return 1
	}
	r, _, _ := mciSendStringW.Call(uintptr(unsafe.Pointer(ptr)), 0, 0, 0) //nolint:gosec // appel Win32 mciSendStringW verifie, buffer local
	return r
}

var playStreamStartSound = playStreamStartedSound
var playStreamStopSound = playStreamStoppedSound
var sendMCICommand = mciSendString

func playStreamSoundFile(alias, fileName, label, customPath string) {
	if media.AudioOutputSilenced() {
		return
	}
	path := streamSoundPath(fileName, customPath)
	if path == "" {
		if logger != nil {
			logger.Warn("son " + label + " stream introuvable")
		}
		return
	}
	volume := mciVolumeMax
	db, hasDb := readStreamSoundVolumeDb()
	if hasDb {
		volume = mciVolumeFromDb(db)
	}
	soundMu.Lock()
	defer soundMu.Unlock()
	sendMCICommand("close " + alias)
	if rc := sendMCICommand(streamSoundOpenCommand(alias, path)); rc != 0 {
		if logger != nil {
			logger.Warn("ouverture son "+label+" stream", "rc", rc, "path", path)
		}
		return
	}
	if hasDb {
		if rc := sendMCICommand(streamSoundVolumeCommand(alias, volume)); rc != 0 {
			if logger != nil {
				logger.Warn("volume son "+label+" stream", "rc", rc, "db", db, "mci_volume", volume)
			}
		}
	}
	if logger != nil {
		logger.Debug("son "+label+" stream volume", "db", db, "has_db", hasDb, "mci_volume", volume)
	}
	if rc := sendMCICommand("play " + alias); rc != 0 {
		if logger != nil {
			logger.Warn("lecture son "+label+" stream", "rc", rc)
		}
	}
}

func playStreamStartedSound(customPath string) {
	playStreamSoundFile(streamStartAlias, streamStartSound, streamStartLabel, customPath)
}

func playStreamStoppedSound(customPath string) {
	playStreamSoundFile(streamStopAlias, streamStopSound, streamStopLabel, customPath)
}
