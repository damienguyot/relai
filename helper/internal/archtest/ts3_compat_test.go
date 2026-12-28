package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Les constantes binaires internes de TS3 (RVA, prologues, offsets) doivent
// rester dans la table de compatibilite unique, pas dans le code des hooks.
func TestTS3CompatTableOwnsBinaryConstants(t *testing.T) {
	root := repoRoot(t)
	tablePath := filepath.Join(root, "helper", "cmd", "ts3plugin", "ts3_compat.c")
	tableData, err := os.ReadFile(tablePath) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
	if err != nil {
		t.Fatal(err)
	}
	table := string(tableData)
	for _, want := range []string{"3.6.2", "1695203293", "0x614080", "0x63d2c0", "0x2335f0"} {
		if !strings.Contains(strings.ToLower(table), want) {
			t.Errorf("table de compatibilite TS3 sans %q", want)
		}
	}
	receivers := map[string][]string{
		"helper/cmd/ts3plugin/plugin.c": {
			"0x614080", "0x63d2c0", "0xd6f73c", "0xd9d480", "0xd7073a", "0xd70740",
		},
		"qt/toolbar_actions.h": {
			"0x2335f0", "0x3a0", "kRebuildToolbarRva", "kMainWindowToolBarOffset", "kDefaultAwayButtonId",
		},
		"qt/toolbar_actions.cpp": {
			"0x2335f0", "0x3a0", "kRebuildToolbarRva", "kMainWindowToolBarOffset", "kDefaultAwayButtonId",
		},
	}
	for rel, banned := range receivers {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
		if err != nil {
			t.Fatal(err)
		}
		lower := strings.ToLower(string(data))
		for _, token := range banned {
			if strings.Contains(lower, token) {
				t.Errorf("%s: constante binaire TS3 %q hors table de compatibilite", rel, token)
			}
		}
	}
	for _, rel := range []string{"helper/cmd/ts3plugin/plugin.c", "qt/toolbar_actions.cpp"} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "ts3_compat_find_version") {
			t.Errorf("%s: selection du profil TS3 hors table (ts3_compat_find_version absent)", rel)
		}
	}
}
