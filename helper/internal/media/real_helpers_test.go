//go:build real || real_audio || gpu

package media

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func realRepoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("racine depot: %v", err)
	}
	return root
}

func requireRealFile(t *testing.T, label, env string, candidates ...string) string {
	t.Helper()
	var paths []string
	if override := strings.TrimSpace(os.Getenv(env)); override != "" {
		paths = append(paths, override)
	} else {
		paths = append(paths, candidates...)
	}
	for _, p := range paths {
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		if st, err := os.Stat(abs); err == nil && !st.IsDir() {
			return abs
		}
	}
	t.Fatalf("%s requis introuvable (env %s ou %s)", label, env, strings.Join(candidates, ", "))
	return ""
}

func requireRealFFmpeg(t *testing.T) string {
	t.Helper()
	root := realRepoRoot(t)
	ff := requireRealFile(t, "ffmpeg.exe", "RELAI_TEST_FFMPEG",
		filepath.Join(root, "dist", "relai", "relai", "ffmpeg.exe"),
		filepath.Join(root, "helper", "bin", "ffmpeg.exe"),
	)
	if _, err := exec.Command(ff, "-hide_banner", "-version").CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg inutilisable (%s): %v", ff, err)
	}
	return ff
}

func requireRealAudioExe(t *testing.T) string {
	t.Helper()
	root := realRepoRoot(t)
	return requireRealFile(t, "relai-audio.exe", "RELAI_TEST_AUDIO_EXE",
		filepath.Join(root, "dist", "relai", "relai", "relai-audio.exe"),
		filepath.Join(root, "plugin", "audio", "build", "relai-audio.exe"),
		filepath.Join(root, "helper", "bin", "relai-audio.exe"),
	)
}

func requireRealNativeVideo(t *testing.T) string {
	t.Helper()
	root := realRepoRoot(t)
	dll := requireRealFile(t, "relai-video.dll", "RELAI_TEST_NATIVE_VIDEO",
		filepath.Join(root, "dist", "relai", "relai", "relai-video.dll"),
		filepath.Join(root, "helper", "bin", "relai-video.dll"),
	)
	t.Setenv("RELAI_TOOL_RELAI-VIDEO.DLL", dll)
	return dll
}
