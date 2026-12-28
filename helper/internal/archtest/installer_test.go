package archtest

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func installerTestZip(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{
		"relai.dll",
		"relai-qt.dll",
		"relai/relai-audio.exe",
		"relai/ffmpeg.exe",
		"relai/relai-video.dll",
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("fake " + name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func runInstallRelease(t *testing.T, script, zipPath, dest, hash string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	args := []string{
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-File", script,
		"-ZipPath", zipPath,
		"-Destination", dest,
		"-ExpectedSha256", hash,
	}
	cmd := exec.CommandContext(ctx, "powershell.exe", args...) //nolint:gosec // commande de test locale avec arguments maitrises
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// L'installateur doit refuser une archive dont l'empreinte SHA256 ne
// correspond pas, accepter une empreinte valide (insensible a la casse) et
// refuser un format d'empreinte invalide.
func TestReleaseInstallerVerifiesSha256(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("installateur Windows")
	}
	script := filepath.Join(repoRoot(t), "scripts", "install-release.ps1")
	archive := installerTestZip(t)
	sum := sha256.Sum256(archive)
	hexSum := hex.EncodeToString(sum[:])

	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "relai.zip")
	if err := os.WriteFile(zipPath, archive, 0o600); err != nil {
		t.Fatal(err)
	}

	badDest := filepath.Join(tmp, "bad")
	out, err := runInstallRelease(t, script, zipPath, badDest, strings.Repeat("0", 64))
	if err == nil {
		t.Fatalf("empreinte incorrecte acceptee:\n%s", out)
	}
	if !strings.Contains(out, "SHA256") {
		t.Errorf("echec sans mention SHA256:\n%s", out)
	}
	if _, statErr := os.Stat(filepath.Join(badDest, "relai.dll")); statErr == nil {
		t.Errorf("installation effectuee malgre une empreinte incorrecte")
	}

	okDest := filepath.Join(tmp, "ok")
	out, err = runInstallRelease(t, script, zipPath, okDest, strings.ToUpper(hexSum))
	if err != nil {
		t.Fatalf("installation valide refusee: %v\n%s", err, out)
	}
	for _, rel := range []string{
		"relai.dll",
		"relai-qt.dll",
		"relai/relai-audio.exe",
		"relai/ffmpeg.exe",
		"relai/relai-video.dll",
	} {
		if _, err := os.Stat(filepath.Join(okDest, filepath.FromSlash(rel))); err != nil {
			t.Errorf("fichier installe manquant %s: %v", rel, err)
		}
	}

	out, err = runInstallRelease(t, script, zipPath, filepath.Join(tmp, "badfmt"), "pas-un-sha256")
	if err == nil {
		t.Fatalf("format d'empreinte invalide accepte:\n%s", out)
	}
}
