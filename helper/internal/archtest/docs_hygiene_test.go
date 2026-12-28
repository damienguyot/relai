package archtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func docsTextFiles(t *testing.T) map[string]string {
	t.Helper()
	root := repoRoot(t)
	files := map[string]string{}
	add := func(rel string) {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
		if err != nil {
			t.Fatalf("lecture %s: %v", rel, err)
		}
		files[rel] = string(data)
	}
	for _, rel := range []string{"README.md", "CHANGELOG.md"} {
		add(rel)
	}
	docsDir := filepath.Join(root, "docs")
	err := filepath.WalkDir(docsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		add(filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// Les docs ne doivent pas conserver de notes de processus internes d'agents.
func TestDocsFreeOfInternalAgentNotes(t *testing.T) {
	re := regexp.MustCompile(`(?i)sous-agent\b|subagent\b|\breviewer\b|pilotee par l'agent|\bpar l'agent\b`)
	for name, text := range docsTextFiles(t) {
		if loc := re.FindStringIndex(text); loc != nil {
			t.Errorf("%s: note de processus interne %q", name, text[loc[0]:loc[1]])
		}
	}
}

// La documentation publique ne doit pas renvoyer vers docs/dev/, ignore par
// Git et absent du depot.
func TestPublicDocsDoNotReferenceInternalDocs(t *testing.T) {
	for name, text := range docsTextFiles(t) {
		if strings.HasPrefix(name, "docs/dev/") {
			continue
		}
		if loc := strings.Index(text, "docs/dev"); loc >= 0 {
			start := loc - 40
			if start < 0 {
				start = 0
			}
			end := loc + 60
			if end > len(text) {
				end = len(text)
			}
			t.Errorf("%s: reference interne docs/dev dans %q", name, text[start:end])
		}
	}
}

func TestVersionMetadataSynchronized(t *testing.T) {
	root := repoRoot(t)
	versionGo, err := os.ReadFile(filepath.Join(root, "helper", "cmd", "ts3plugin", "version.go")) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`pluginVersion\s*=\s*"([^"]+)"`).FindSubmatch(versionGo)
	if len(m) < 2 {
		t.Fatal("pluginVersion introuvable")
	}
	version := string(m[1])
	pluginC, err := os.ReadFile(filepath.Join(root, "helper", "cmd", "ts3plugin", "plugin.c")) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`ts3plugin_name(void)`,
		`return "Relai v` + version + `";`,
		`ts3plugin_version(void)`,
		`return "` + version + `";`,
		`"Ouvrir le repo GitHub"`,
		`"Vérifier les mises à jour"`,
	} {
		if !strings.Contains(string(pluginC), want) {
			t.Errorf("plugin.c ne contient pas %q", want)
		}
	}
	if strings.Contains(string(pluginC), "ouvrir la regie") || strings.Contains(string(pluginC), "masquer la regie") {
		t.Error("plugin.c ne doit plus exposer les entrees ouvrir/masquer la regie")
	}
	cmake, err := os.ReadFile(filepath.Join(root, "CMakeLists.txt")) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cmake), "project(relai VERSION "+version+" ") {
		t.Errorf("CMakeLists.txt ne porte pas la version %s", version)
	}
	changelog, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md")) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(changelog), "## "+version+" ") {
		t.Errorf("CHANGELOG.md ne contient pas la section %s", version)
	}
}

// Les docs ne doivent plus citer les anciens symboles C du shim renommes en
// relai_* (le CHANGELOG garde l'historique).
func TestDocsDoNotReferenceRemovedTs6ShimSymbols(t *testing.T) {
	re := regexp.MustCompile(`\bts6_(?:native_send|hook_install|hook_uninstall|log_error|client_lib_version)\b`)
	for name, text := range docsTextFiles(t) {
		if name == "CHANGELOG.md" {
			continue
		}
		if loc := re.FindStringIndex(text); loc != nil {
			t.Errorf("%s: symbole C obsolete %q (utiliser relai_*)", name, text[loc[0]:loc[1]])
		}
	}
}
