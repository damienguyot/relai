package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Compress-Archive sous Windows produit des entrees avec des antislashs, que
// l'extracteur de mise a jour refuse (chemins non portables). Le packaging doit
// creer des entrees ZIP avec des slashs et verifier leur format.
func TestReleasePackageUsesForwardSlashZipEntries(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", "lib", "relai.ps1")) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, "Compress-Archive") {
		t.Error("scripts/lib/relai.ps1: Compress-Archive reintroduit des chemins zip non portables")
	}
	for _, want := range []string{"CreateEntryFromFile", `.Replace('\', '/')`, "Chemin d'entree zip non portable"} {
		if !strings.Contains(text, want) {
			t.Errorf("scripts/lib/relai.ps1: garde-fou packaging absent (%q)", want)
		}
	}
}
