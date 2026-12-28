package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompatibiliteTS3Table(t *testing.T) {
	if got := ts3CompatProfileCount(); got != 1 {
		t.Fatalf("profils de compatibilite TS3 = %d, attendu 1 (TS3 3.6.2)", got)
	}
	if got := ts3CompatRequiredVersion(); got != "3.6.2" {
		t.Fatalf("version TS3 requise = %q, attendu 3.6.2", got)
	} else if requiredTS3Version != got {
		t.Fatalf("requiredTS3Version = %q, table = %q", requiredTS3Version, got)
	}
	if got := ts3CompatRequiredLabel(); got != "3.6.2 [Stable]" {
		t.Fatalf("libelle TS3 requis = %q", got)
	}
	if !ts3CompatSupportsVersion("3.6.2 [Build: 1695203293]") {
		t.Fatal("build TS3 3.6.2 supporte absent de la table")
	}
}

func TestValidateTS3ClientVersion(t *testing.T) {
	for _, version := range []string{
		"3.6.2 [Stable]",
		"3.6.2 [Build: 1695203293]",
		"  3.6.2 [Stable]  ",
	} {
		if err := validateTS3ClientVersion(version); err != nil {
			t.Errorf("version %q refusee: %v", version, err)
		}
	}
	for _, version := range []string{
		"",
		"3.6.2",
		"3.6.1 [Stable]",
		"3.6.2 [Beta]",
		"3.6.2 [Build: 1695203292]",
		"3.6.3 [Build: 1695203293]",
		"3.5.6 [Build: 1695203293]",
	} {
		if err := validateTS3ClientVersion(version); err == nil {
			t.Errorf("version %q acceptee, attendu refus", version)
		}
	}
}

func TestReadTS3ClientLibVersionWithoutTS3API(t *testing.T) {
	if got := readTS3ClientLibVersion(); got != "" {
		t.Fatalf("version sans API TS3 = %q, attendu vide", got)
	}
}

func TestGoTs3InitRejectsUnsupportedTS3Version(t *testing.T) {
	saveCmdGlobals(t)
	oldProvider := ts3ClientVersionProvider
	t.Cleanup(func() { ts3ClientVersionProvider = oldProvider })
	ts3ClientVersionProvider = func() string { return "3.6.1 [Build: 1695203292]" }

	base := t.TempDir()
	t.Setenv("APPDATA", base)
	setQtActive(false)
	if rc := goTs3Init(); rc != 1 {
		t.Fatalf("goTs3Init version non supportee = %d, attendu 1", rc)
	}
	if inited || router != nil || events != nil || pluginStop != nil || qtIsActive() {
		t.Fatalf("initialisation partielle apres refus: inited=%v router=%v events=%v stop=%v qt=%v",
			inited, router, events, pluginStop, qtIsActive())
	}
	logData, err := os.ReadFile(filepath.Join(base, "relai", "plugin.log")) //nolint:gosec // plugin.log dans un dossier temporaire de test
	if err != nil {
		t.Fatalf("lire plugin.log: %v", err)
	}
	if !strings.Contains(string(logData), "version du client TS3 non supportee") ||
		!strings.Contains(string(logData), ts3CompatRequiredLabel()) {
		t.Fatalf("refus absent de plugin.log: %s", logData)
	}
}
