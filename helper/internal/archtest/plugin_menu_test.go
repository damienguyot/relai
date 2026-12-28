package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPluginMenuDoesNotExposeLegacyFullUpdate(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "helper", "cmd", "ts3plugin", "plugin.c")) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, "Mettre à jour et redémarrer TS3") {
		t.Error("plugin.c expose encore l'entree de menu de mise a jour complete")
	}
	for _, want := range []string{"const char* texts[4]", "goTs3IsDevMode() ? 4 : 3"} {
		if !strings.Contains(text, want) {
			t.Errorf("plugin.c: menu TS3 attendu a 3 entrees + 1 entree dev (%q absent)", want)
		}
	}
}
