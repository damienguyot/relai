package archtest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Le contrat de normalisation de langue doit rester un fichier partage lu par
// les tests Go et Qt, avec le script de test Qt qui l'expose.
func TestLanguageNormalizationContractShared(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "docs", "contracts", "language-normalization.json")) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
	if err != nil {
		t.Fatalf("contrat de langue absent: %v", err)
	}
	var doc struct {
		Normalize []struct {
			In   string `json:"in"`
			Want string `json:"want"`
		} `json:"normalize"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("contrat de langue invalide: %v", err)
	}
	if len(doc.Normalize) < 10 {
		t.Fatalf("contrat de langue trop court: %d cas", len(doc.Normalize))
	}
	for _, rel := range []string{
		"helper/internal/config/language_contract_test.go",
		"qt/i18n_test.cpp",
		"scripts/lib/relai.ps1",
	} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
		if err != nil {
			t.Fatalf("lecture %s: %v", rel, err)
		}
		if !strings.Contains(string(data), "language-normalization.json") {
			t.Errorf("%s ne reference pas docs/contracts/language-normalization.json", rel)
		}
	}
}
