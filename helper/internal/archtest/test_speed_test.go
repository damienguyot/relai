package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Les tests media ne doivent pas relancer le binaire de test instrumente
// -race comme faux processus : son demarrage coute environ 1 s par spawn.
// Le helper leger internal/testhelper/media est compile une fois par TestMain.
func TestMediaTestsUseLightweightHelper(t *testing.T) {
	dir := filepath.Join(helperRoot(t), "internal", "media")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, "_test.go") || name == "testhelper_test.go" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "os.Executable()") {
			t.Errorf("%s: utiliser testHelperExe(t) au lieu de os.Executable() (helper leger)", name)
		}
	}
}

// Le point d'entree unique doit compiler les tests Qt en une invocation CMake
// et les executer via CTest, sans recharger vcvars/MSBuild par test.
func TestRelaiCliUsesCtestAndCombinedQtBuild(t *testing.T) {
	root := repoRoot(t)
	scriptsDir := filepath.Join(root, "scripts")
	if _, err := os.Stat(filepath.Join(scriptsDir, "relai.bat")); err != nil {
		t.Fatalf("scripts\\relai.bat absent: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(scriptsDir, "lib", "relai.ps1")) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	for _, want := range []string{
		"ctest",
		"@('dialog-test', 'viewer-test', 'context-test', 'i18n-test', 'toolbar-test')",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("scripts/lib/relai.ps1 ne contient pas %q", want)
		}
	}
	cmake, err := os.ReadFile(filepath.Join(root, "CMakeLists.txt")) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cmake), "enable_testing()") ||
		!strings.Contains(string(cmake), "add_test(NAME ${target}") {
		t.Error("CMakeLists.txt doit enregistrer les tests Qt dans CTest")
	}
	for _, old := range []string{
		"check-all.bat", "test-qt-headless.bat", "test-qt-dialog.bat", "test-qt-viewer.bat",
		"test-qt-context.bat", "test-qt-i18n.bat", "test-qt-toolbar.bat",
	} {
		if _, err := os.Stat(filepath.Join(scriptsDir, old)); err == nil {
			t.Errorf("scripts/%s doit etre remplace par scripts/relai.bat", old)
		}
	}
}
