package main

import (
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"relai/helper/internal/desktop"
	"relai/helper/internal/media"
	"relai/helper/internal/native"
)

// Hooks de test actives uniquement par des fichiers marqueurs dans
// %APPDATA%\relai (absents en usage normal). Ils ne font pas partie du
// chemin utilisateur : les garder ici isole main.go du code de diagnostic.
type testHooks struct {
	connectCmd    string
	autoShare     string
	autoWatch     string
	shareAudio    bool
	audioPlayback bool
}

// autoWatchTarget selectionne le flux a regarder : "1" (ou marqueur vide)
// prend le premier flux disponible, une autre valeur filtre sur le nom.
func (h testHooks) autoWatchTarget(streams []native.StreamItem) (native.StreamItem, bool) {
	for _, st := range streams {
		if h.autoWatch == "1" || strings.Contains(st.Name, h.autoWatch) {
			return st, true
		}
	}
	return native.StreamItem{}, false
}

var hooks testHooks

func loadTestHooks(dataDir string) {
	hooks = testHooks{}
	if !devModeEnabled(dataDir) {
		return
	}
	if hasMarker(dataDir, markerTestNoAudio) {
		_ = os.Setenv("RELAI_TEST_NO_AUDIO", "1")
	}
	if hasMarker(dataDir, markerTestAudioPlayback) {
		_ = os.Setenv("RELAI_TEST_NO_AUDIO", "0")
		hooks.audioPlayback = true
	}
	hooks.shareAudio = hasMarker(dataDir, markerTestShareAudio)
	applyTestUpdateBaseURL(dataDir)
	if hasMarker(dataDir, markerTestUpdateAutoConfirm) {
		updateDialogFunc = testUpdateDialog
	}
	hooks.connectCmd = readMarker(dataDir, markerTestConnectCmd)
	hooks.autoShare = readMarker(dataDir, markerTestAutoShare)
	if hasMarker(dataDir, markerTestAutoWatch) {
		hooks.autoWatch = readMarker(dataDir, markerTestAutoWatch)
		if hooks.autoWatch == "" {
			hooks.autoWatch = "1"
		}
	}
	if ms, err := strconv.Atoi(readMarker(dataDir, markerTestExitMs)); err == nil && ms >= 2000 && ms <= 180000 {
		time.AfterFunc(time.Duration(ms)*time.Millisecond, func() { os.Exit(0) })
	}
}

// applyTestUpdateBaseURL redirige les appels de mise a jour vers un serveur
// HTTP local simule (tests E2E uniquement, mode dev actif).
func applyTestUpdateBaseURL(dataDir string) {
	raw := strings.TrimRight(readMarker(dataDir, markerTestUpdateBaseURL), "/")
	if raw == "" {
		return
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Path != "" {
		if logger != nil {
			logger.Warn("test_update_base_url ignore", "url", raw)
		}
		return
	}
	updateLatestReleaseURL = raw + "/repos/damienguyot/relai/releases/latest"
	updateDownloadBaseURL = raw + "/releases/download"
}

func testUpdateDialog(title, _ string, confirm bool) bool {
	if logger != nil {
		logger.Info("test update dialog", "title", title, "confirm", confirm)
	}
	return true
}

// onSessionConnected applique les hooks de test a une session TS6 connectee.
func (h testHooks) onSessionConnected(session uintptr, s *pluginSession) {
	if s == nil {
		return
	}
	if h.connectCmd != "" {
		rc := sendLineOn(session, h.connectCmd)
		if logger != nil {
			logger.Info("test connect cmd sent", "rc", rc)
		}
	}
	if h.audioPlayback {
		s.app.OnSetSound(true)
	}
	if h.autoWatch != "" {
		a := s.app
		go func() {
			for range 240 {
				time.Sleep(500 * time.Millisecond)
				snap := a.Snapshot()
				if snap.ViewingID != "" {
					continue
				}
				if target, ok := h.autoWatchTarget(snap.Streams); ok {
					if logger != nil {
						logger.Info("test auto watch", "id", target.ID, "label", target.Label)
					}
					a.OnWatch(target.ID)
					return
				}
			}
		}()
	}
	if h.autoShare != "" {
		a := s.app
		src := h.autoShare
		time.AfterFunc(1500*time.Millisecond, func() {
			a.OnShare(media.PublishOptions{Source: desktop.EnrichCaptureSource(media.CaptureSource{Kind: src, Title: ""}), FPS: 30, Resolution: "source", Accessibility: 1, MasterVolume: 100, AudioMode: "all", Audio: h.shareAudio})
		})
		go func() {
			for range 180 {
				time.Sleep(time.Second)
				snap := a.Snapshot()
				if logger != nil {
					logger.Info("tick", "pub", snap.PublishActive, "status", snap.PublishStatus, "out", snap.FramesOut, "streams", len(snap.Streams), "view", snap.ViewStatus, "in", snap.FramesIn)
				}
			}
		}()
	} else if h.autoWatch != "" {
		a := s.app
		go func() {
			for range 180 {
				time.Sleep(time.Second)
				snap := a.Snapshot()
				if logger != nil {
					logger.Info("tick", "streams", len(snap.Streams), "view", snap.ViewStatus, "in", snap.FramesIn)
				}
			}
		}()
	}
}
