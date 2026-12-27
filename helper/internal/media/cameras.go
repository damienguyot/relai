package media

import (
	"context"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const maxCameraDevices = 32

var cameraListTimeout = 4 * time.Second

// cameraDeviceName retourne le nom DirectShow d'une source camera (champ Name,
// repli Title pour compatibilite).
func cameraDeviceName(src CaptureSource) string {
	if name := strings.TrimSpace(src.Name); name != "" {
		return name
	}
	return strings.TrimSpace(src.Title)
}

// ListCameras enumere les cameras video DirectShow detectees par ffmpeg.
// Retourne une liste vide si ffmpeg est absent, sans support dshow ou en erreur.
func ListCameras(ffmpeg string) []string {
	if strings.TrimSpace(ffmpeg) == "" {
		return []string{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), cameraListTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "info",
		"-f", "dshow", "-list_devices", "true", "-i", "dummy")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, _ := cmd.CombinedOutput()
	return parseDShowDevices(string(out))
}

// parseDShowDevices extrait les noms des peripheriques video des lignes
// emises par `ffmpeg -f dshow -list_devices true -i dummy`. Gere l'ancien
// format (en-tetes DirectShow video/audio devices) et le format recent avec
// suffixe `(video)` / `(audio)` ; ignore les lignes Alternative name.
func parseDShowDevices(output string) []string {
	devices := make([]string, 0)
	seen := map[string]bool{}
	section := ""
	normalized := strings.ReplaceAll(output, "\r\n", "\n")
	for _, raw := range strings.Split(normalized, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		lowered := strings.ToLower(line)
		if strings.Contains(lowered, "alternative name") {
			continue
		}
		if strings.Contains(lowered, "directshow video devices") {
			section = "video"
			continue
		}
		if strings.Contains(lowered, "directshow audio devices") {
			section = "audio"
			continue
		}
		kind := section
		if open := strings.LastIndexByte(lowered, '('); open >= 0 {
			if close := strings.LastIndexByte(lowered, ')'); close > open {
				types := lowered[open+1 : close]
				switch {
				case strings.Contains(types, "video"):
					kind = "video"
				case strings.Contains(types, "audio"):
					kind = "audio"
				case strings.Contains(types, "none"):
					continue
				}
			}
		}
		if kind != "video" {
			continue
		}
		q1 := strings.IndexByte(line, '"')
		if q1 < 0 {
			continue
		}
		rest := line[q1+1:]
		q2 := strings.IndexByte(rest, '"')
		if q2 < 0 {
			continue
		}
		name := strings.TrimSpace(rest[:q2])
		if name == "" || strings.HasPrefix(name, "@device") || seen[name] {
			continue
		}
		seen[name] = true
		devices = append(devices, name)
		if len(devices) >= maxCameraDevices {
			break
		}
	}
	return devices
}
