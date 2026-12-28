// Garde-fous CI et scripts executes par go test.
package archtest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Chaque appel call :label dans les scripts .bat doit avoir un label defini.
// Detecte les scripts corrompus (ex: fetch-deps.bat sans :ensure_relai_video).
func TestBatchCallTargetsExist(t *testing.T) {
	root := repoRoot(t)
	labelRe := regexp.MustCompile(`(?m)^:([A-Za-z0-9_]+)\s*$`)
	callRe := regexp.MustCompile(`(?mi)^\s*call\s+:([A-Za-z0-9_]+)`)
	for _, dir := range []string{"scripts", "packaging"} {
		files, err := filepath.Glob(filepath.Join(root, dir, "*.bat"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			data, err := os.ReadFile(path) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
			if err != nil {
				t.Fatal(err)
			}
			text := string(data)
			labels := map[string]bool{}
			for _, m := range labelRe.FindAllStringSubmatch(text, -1) {
				labels[m[1]] = true
			}
			for _, m := range callRe.FindAllStringSubmatch(text, -1) {
				if !labels[m[1]] {
					rel, _ := filepath.Rel(root, path)
					t.Errorf("%s: call :%s sans label defini", filepath.ToSlash(rel), m[1])
				}
			}
		}
	}
}

// Le preset CMake reference par la CI (RELAI_CMAKE_PRESET) doit exister en
// configure et en build dans CMakePresets.json.
func TestCIPresetDeclared(t *testing.T) {
	root := repoRoot(t)
	ci, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml")) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^\s*RELAI_CMAKE_PRESET:\s*([A-Za-z0-9_-]+)\s*$`).FindStringSubmatch(string(ci))
	if len(m) < 2 {
		t.Fatal("RELAI_CMAKE_PRESET absent de .github/workflows/ci.yml")
	}
	preset := m[1]
	raw, err := os.ReadFile(filepath.Join(root, "CMakePresets.json")) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		ConfigurePresets []struct {
			Name string `json:"name"`
		} `json:"configurePresets"`
		BuildPresets []struct {
			Name string `json:"name"`
		} `json:"buildPresets"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	foundConfigure := false
	for _, p := range doc.ConfigurePresets {
		if p.Name == preset {
			foundConfigure = true
		}
	}
	foundBuild := false
	for _, p := range doc.BuildPresets {
		if p.Name == preset {
			foundBuild = true
		}
	}
	if !foundConfigure || !foundBuild {
		t.Fatalf("preset CI %q manquant (configure=%v build=%v)", preset, foundConfigure, foundBuild)
	}
}

// L'artefact CI doit contenir tous les fichiers copies dans dist/relai par la
// cible CMake dist (scripts/relai.bat build), sans quoi install.bat echoue sur un artefact incomplet.
func TestCIArtifactIncludesRequiredFiles(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml")) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
	if err != nil {
		t.Fatal(err)
	}
	ci := string(raw)
	required := []string{
		"dist/relai/relai.dll",
		"dist/relai/relai-qt.dll",
		"dist/relai/relai/relai-audio.exe",
		"dist/relai/relai/ffmpeg.exe",
		"dist/relai/relai/relai-video.dll",
		"dist/relai/relai/stream-*.mp3",
		"dist/relai/install.bat",
		"dist/relai/README.txt",
	}
	for _, path := range required {
		if !strings.Contains(ci, path) {
			t.Errorf("artefact CI incomplet : %s absent de .github/workflows/ci.yml", path)
		}
	}
}
