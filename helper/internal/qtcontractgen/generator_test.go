package qtcontractgen

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func repoRootForTest(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func TestGenerateDeterministicAndCheckDetectsDrift(t *testing.T) {
	srcRoot := repoRootForTest(t)
	root := t.TempDir()
	schemaDst := filepath.Join(root, "docs", "contracts", "qt-bridge.json")
	if err := os.MkdirAll(filepath.Dir(schemaDst), 0o755); err != nil { //nolint:gosec // permissions de dossier temporaire de test
		t.Fatal(err)
	}
	schemaSrc := filepath.Join(srcRoot, "docs", "contracts", "qt-bridge.json")
	data, err := os.ReadFile(schemaSrc) //nolint:gosec // schema lu depuis le depot dans un test
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(schemaDst, data, 0o644); err != nil { //nolint:gosec // permissions de fichier temporaire de test
		t.Fatal(err)
	}
	first, err := Generate(root)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Generate(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 3 || len(second) != len(first) {
		t.Fatalf("fichiers generes = %d/%d, attendu 3", len(first), len(second))
	}
	for i := range first {
		if first[i].RelPath != second[i].RelPath || !bytes.Equal(first[i].Content, second[i].Content) {
			t.Fatalf("generation non deterministe pour %s", first[i].RelPath)
		}
		if len(first[i].Content) == 0 {
			t.Fatalf("fichier genere vide: %s", first[i].RelPath)
		}
	}
	if err := Write(root); err != nil {
		t.Fatal(err)
	}
	stale, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) != 0 {
		t.Fatalf("fichiers stale apres Write: %v", stale)
	}
	target := filepath.Join(root, filepath.FromSlash(first[0].RelPath))
	if err := os.WriteFile(target, []byte("// derive\n"), 0o644); err != nil { //nolint:gosec // permissions de fichier temporaire de test
		t.Fatal(err)
	}
	stale, err = Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) != 1 || stale[0] != first[0].RelPath {
		t.Fatalf("derive non detectee: %v", stale)
	}
}
