package appdirs

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// couvre le repli quand le dossier courant ne peut pas etre cree : une
// jonction Windows pendante fait echouer MkdirAll tout en restant invisible
// de os.Stat.
func mkdirJunction(t *testing.T, link, target string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("jonction NTFS specifique a Windows")
	}
	out, err := runCmd("cmd.exe", "/c", "mklink", "/J", link, target)
	if err != nil {
		t.Skipf("mklink /J indisponible: %v (%s)", err, out)
	}
}

func TestResolveDataDirSuccessAndError(t *testing.T) {
	if runtime.GOOS == "windows" {
		base := t.TempDir()
		t.Setenv("AppData", base)
		got, err := ResolveDataDir()
		if err != nil {
			t.Fatalf("ResolveDataDir: %v", err)
		}
		want := filepath.Join(base, DataDirName)
		if got != want {
			t.Fatalf("ResolveDataDir = %q, attendu %q", got, want)
		}

		t.Setenv("AppData", "")
		if _, err := ResolveDataDir(); err == nil {
			t.Fatal("ResolveDataDir sans AppData doit echouer")
		}
		return
	}
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	got, err := ResolveDataDir()
	if err != nil {
		t.Fatalf("ResolveDataDir: %v", err)
	}
	if got != filepath.Join(base, DataDirName) {
		t.Fatalf("ResolveDataDir = %q", got)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	if _, err := ResolveDataDir(); err == nil {
		t.Fatal("ResolveDataDir sans HOME/XDG doit echouer")
	}
}

func TestDataDirAndLegacyDirsWhenUserConfigUnavailable(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Setenv("XDG_CONFIG_HOME", "")
		t.Setenv("HOME", "")
	} else {
		t.Setenv("AppData", "")
	}
	if got := DataDir(); got != "" {
		t.Fatalf("DataDir sans dossier utilisateur = %q", got)
	}
	if got := LegacyDataDirs(); got != nil {
		t.Fatalf("LegacyDataDirs sans dossier utilisateur = %v", got)
	}
}

func TestResolveDataDirFallsBackWhenCreateImpossible(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("jonction NTFS specifique a Windows")
	}
	base := t.TempDir()
	legacy := filepath.Join(base, LegacyDataDirName)
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "config.json"), []byte(`{"volume":33}`), 0o600); err != nil {
		t.Fatal(err)
	}
	mkdirJunction(t, filepath.Join(base, DataDirName), filepath.Join(base, "cible-absente"))

	got := resolveDataDirIn(base)
	if got != legacy {
		t.Fatalf("resolveDataDirIn = %q, attendu repli %q", got, legacy)
	}
	data, err := os.ReadFile(filepath.Join(legacy, "config.json"))
	if err != nil || string(data) != `{"volume":33}` {
		t.Fatalf("config legacy modifiee: %q err=%v", data, err)
	}
}

func TestCopyLegacyFilesErrors(t *testing.T) {
	t.Run("mkdir impossible", func(t *testing.T) {
		base := t.TempDir()
		blocker := filepath.Join(base, "fichier")
		if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		src := filepath.Join(base, "src")
		if err := os.Mkdir(src, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := copyLegacyFiles(src, filepath.Join(blocker, "dst")); err == nil {
			t.Fatal("MkdirAll doit echouer")
		}
	})

	t.Run("readdir impossible", func(t *testing.T) {
		base := t.TempDir()
		if err := copyLegacyFiles(filepath.Join(base, "absent"), filepath.Join(base, "dst")); err == nil {
			t.Fatal("ReadDir doit echouer")
		}
	})

	if runtime.GOOS != "windows" {
		return
	}

	t.Run("readfile impossible", func(t *testing.T) {
		base := t.TempDir()
		src := filepath.Join(base, "src")
		dst := filepath.Join(base, "dst")
		if err := os.Mkdir(src, 0o700); err != nil {
			t.Fatal(err)
		}
		locked := filepath.Join(src, "config.json")
		if err := os.WriteFile(locked, []byte(`{"volume":1}`), 0o600); err != nil {
			t.Fatal(err)
		}
		p, err := windows.UTF16PtrFromString(locked)
		if err != nil {
			t.Fatal(err)
		}
		h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
		if err != nil {
			t.Skipf("verrou exclusif indisponible: %v", err)
		}
		defer func() { _ = windows.CloseHandle(h) }()
		if err := copyLegacyFiles(src, dst); err == nil {
			t.Fatal("ReadFile sur fichier verrouille doit echouer")
		}
	})

	t.Run("writefile impossible via jonction pendante", func(t *testing.T) {
		base := t.TempDir()
		src := filepath.Join(base, "src")
		dst := filepath.Join(base, "dst")
		if err := os.Mkdir(src, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(dst, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, "config.json"), []byte(`{"volume":1}`), 0o600); err != nil {
			t.Fatal(err)
		}
		mkdirJunction(t, filepath.Join(dst, "config.json"), filepath.Join(base, "absent"))
		if err := copyLegacyFiles(src, dst); err == nil {
			t.Fatal("WriteFile via jonction pendante doit echouer")
		}
	})
}

func TestCopyLegacySkipsSpecialEntries(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "src")
	dst := filepath.Join(base, "dst")
	if err := os.Mkdir(src, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "ok.txt"), []byte("contenu"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copyLegacyFiles(src, dst); err != nil {
		t.Fatalf("copie simple: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dst, "ok.txt"))
	if err != nil || string(data) != "contenu" {
		t.Fatalf("fichier copie = %q err=%v", data, err)
	}
	// Une seconde copie ne doit pas ecraser une destination existante.
	if err := os.WriteFile(filepath.Join(dst, "ok.txt"), []byte("recent"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copyLegacyFiles(src, dst); err != nil {
		t.Fatalf("seconde copie: %v", err)
	}
	data, err = os.ReadFile(filepath.Join(dst, "ok.txt"))
	if err != nil || string(data) != "recent" {
		t.Fatalf("destination ecrasee: %q err=%v", data, err)
	}
	if !strings.Contains(string(data), "recent") {
		t.Fatalf("contenu inattendu: %q", data)
	}
}
