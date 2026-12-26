package archtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func docsTextFiles(t *testing.T) map[string]string {
	t.Helper()
	root := repoRoot(t)
	files := map[string]string{}
	add := func(rel string) {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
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
