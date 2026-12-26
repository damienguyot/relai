package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCover2NormalizeAllBlankICEURLsFallsBack(t *testing.T) {
	c := Config{
		Volume: -7,
		ICEServers: []ICEServer{
			{URLs: []string{"   ", ""}, Username: "  "},
			{Username: "vide"},
		},
	}
	c.Normalize()
	if c.Volume != 0 {
		t.Fatalf("volume = %d, attendu 0", c.Volume)
	}
	if !reflect.DeepEqual(c.ICEServers, DefaultICEServers()) {
		t.Fatalf("ICE = %+v, attendu les serveurs par defaut", c.ICEServers)
	}
}

func TestCover2NormalizeCleanICEsIsNoop(t *testing.T) {
	in := []ICEServer{
		{URLs: []string{"stun:stun.example.org:3478"}, Username: "u", Credential: "p"},
	}
	c := Config{Volume: 50, ICEServers: append([]ICEServer(nil), in...)}
	c.Normalize()
	if c.Volume != 50 || !reflect.DeepEqual(c.ICEServers, in) {
		t.Fatalf("config propre modifiee: %+v", c)
	}
}

func TestCover2LoadReadErrorOnDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, FileName), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir)
	if err == nil {
		t.Fatal("Load sur un dossier doit echouer")
	}
	if !reflect.DeepEqual(cfg, Default()) {
		t.Fatalf("config retournee en erreur = %+v", cfg)
	}
}

func TestCover2LoadWrongJSONType(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(`{"volume":"beaucoup"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("type JSON invalide doit echouer")
	}
}

func TestCover2SaveErrors(t *testing.T) {
	cfg := Config{Volume: 20}

	t.Run("mkdir", func(t *testing.T) {
		base := t.TempDir()
		blocker := filepath.Join(base, "fichier")
		if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := Save(filepath.Join(blocker, "sous"), cfg); err == nil {
			t.Fatal("MkdirAll doit echouer sous un fichier")
		}
	})

	t.Run("tmp write", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, FileName+".tmp"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := Save(dir, cfg); err == nil {
			t.Fatal("ecriture du temporaire doit echouer")
		}
		if _, err := os.Stat(filepath.Join(dir, FileName)); !os.IsNotExist(err) {
			t.Fatalf("config.json ne doit pas etre cree: %v", err)
		}
	})

	t.Run("rename and cleanup", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, FileName)
		if err := os.Mkdir(target, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(target, "garde"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := Save(dir, cfg); err == nil {
			t.Fatal("renommage vers un dossier doit echouer")
		}
		if _, err := os.Stat(filepath.Join(dir, FileName+".tmp")); !os.IsNotExist(err) {
			t.Fatalf("temporaire non nettoye apres echec: %v", err)
		}
	})
}
