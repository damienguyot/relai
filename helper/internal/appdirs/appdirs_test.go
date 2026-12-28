package appdirs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveDataDirUsesNewDirectoryWithoutLegacy(t *testing.T) {
	base := t.TempDir()
	got := resolveDataDirIn(base)
	want := filepath.Join(base, DataDirName)
	if got != want {
		t.Fatalf("resolveDataDirIn = %q, attendu %q", got, want)
	}
}

func TestResolveDataDirMigratesPreviousTS3ScreenshareFiles(t *testing.T) {
	base := t.TempDir()
	if LegacyDataDirName != "ts3-screenshare" {
		t.Fatalf("LegacyDataDirName = %q", LegacyDataDirName)
	}
	legacy := filepath.Join(base, LegacyDataDirName)
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "config.json"), []byte(`{"volume":42}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "dev_dir"), []byte(`C:\src\relai`), 0o600); err != nil {
		t.Fatal(err)
	}
	big := make([]byte, maxMigratedBytes+1)
	if err := os.WriteFile(filepath.Join(legacy, "plugin.log"), big, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(legacy, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}

	got := resolveDataDirIn(base)
	want := filepath.Join(base, DataDirName)
	if got != want {
		t.Fatalf("resolveDataDirIn = %q, attendu %q", got, want)
	}
	for _, name := range []string{"config.json", "dev_dir"} {
		data, err := os.ReadFile(filepath.Join(want, name)) //nolint:gosec // config.json dans un dossier temporaire de test
		if err != nil {
			t.Fatalf("fichier migre %s: %v", name, err)
		}
		if len(data) == 0 {
			t.Fatalf("fichier migre %s vide", name)
		}
	}
	if _, err := os.Stat(filepath.Join(want, "plugin.log")); !os.IsNotExist(err) {
		t.Fatalf("gros fichier migre ou erreur inattendue: %v", err)
	}
	if _, err := os.Stat(filepath.Join(want, "sub")); !os.IsNotExist(err) {
		t.Fatalf("sous-dossier migre ou erreur inattendue: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, "config.json")); err != nil {
		t.Fatalf("ancien dossier ne doit pas etre supprime: %v", err)
	}
}

func TestResolveDataDirMigratesOlderLegacyShareAsFallback(t *testing.T) {
	base := t.TempDir()
	older := filepath.Join(base, OlderLegacyDataDirName)
	if err := os.MkdirAll(older, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(older, "config.json"), []byte(`{"volume":30}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := resolveDataDirIn(base)
	want := filepath.Join(base, DataDirName)
	if got != want {
		t.Fatalf("resolveDataDirIn = %q, attendu %q", got, want)
	}
	data, err := os.ReadFile(filepath.Join(want, "config.json")) //nolint:gosec // config.json dans un dossier temporaire de test
	if err != nil || string(data) != `{"volume":30}` {
		t.Fatalf("migration TS6Share = %q err=%v", data, err)
	}

	// Le dossier ts3-screenshare plus recent est prioritaire sur TS6Share.
	base2 := t.TempDir()
	previous := filepath.Join(base2, LegacyDataDirName)
	older2 := filepath.Join(base2, OlderLegacyDataDirName)
	for _, dir := range []string{previous, older2} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(previous, "config.json"), []byte(`{"volume":70}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(older2, "config.json"), []byte(`{"volume":20}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := resolveDataDirIn(base2); got != filepath.Join(base2, DataDirName) {
		t.Fatalf("resolveDataDirIn = %q", got)
	}
	data, err = os.ReadFile(filepath.Join(base2, DataDirName, "config.json")) //nolint:gosec // config.json dans un dossier temporaire de test
	if err != nil || string(data) != `{"volume":70}` {
		t.Fatalf("priorite migration = %q err=%v", data, err)
	}
}

func TestResolveDataDirKeepsExistingNewDirectory(t *testing.T) {
	base := t.TempDir()
	legacy := filepath.Join(base, LegacyDataDirName)
	dir := filepath.Join(base, DataDirName)
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "config.json"), []byte(`{"volume":10}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"volume":80}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := resolveDataDirIn(base); got != dir {
		t.Fatalf("resolveDataDirIn = %q, attendu %q", got, dir)
	}
	data, err := os.ReadFile(filepath.Join(dir, "config.json")) //nolint:gosec // config.json dans un dossier temporaire de test
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"volume":80}` {
		t.Fatalf("config existante ecrasee: %s", data)
	}
}

func TestDataDirAndLegacyDirs(t *testing.T) {
	base := t.TempDir()
	t.Setenv("APPDATA", base)
	t.Setenv("XDG_CONFIG_HOME", base)
	if got, want := DataDir(), filepath.Join(base, DataDirName); got != want {
		t.Fatalf("DataDir = %q, attendu %q", got, want)
	}
	legacy := LegacyDataDirs()
	if len(legacy) != 2 || legacy[0] != filepath.Join(base, LegacyDataDirName) ||
		legacy[1] != filepath.Join(base, OlderLegacyDataDirName) {
		t.Fatalf("LegacyDataDirs = %v", legacy)
	}
	if names := LegacyDataDirNames(); len(names) != 2 || names[0] != LegacyDataDirName || names[1] != OlderLegacyDataDirName {
		t.Fatalf("LegacyDataDirNames = %v", names)
	}
}
