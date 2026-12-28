package archtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"relai/helper/internal/qtcontractgen"
)

func readQtProductionFiles(t *testing.T) map[string]string {
	t.Helper()
	qtDir := filepath.Join(repoRoot(t), "qt")
	files := map[string]string{}
	err := filepath.WalkDir(qtDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".cpp") && !strings.HasSuffix(path, ".h") {
			return nil
		}
		name := d.Name()
		if strings.HasSuffix(name, "_test.cpp") || name == "perf_bench.cpp" {
			return nil
		}
		data, err := os.ReadFile(path) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
		if err != nil {
			return err
		}
		files[name] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func readQtProductionSources(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for _, src := range readQtProductionFiles(t) {
		b.WriteString(src)
		b.WriteByte('\n')
	}
	return b.String()
}

// Les fichiers de contrat generes doivent correspondre exactement au schema
// docs/contracts/qt-bridge.json et a internal/streamspec. C'est l'unique
// garde-fou de synchronisation Go/Qt (remplace les tests de correspondance de
// chaines ecrites a la main).
func TestGeneratedQtContractsUpToDate(t *testing.T) {
	stale, err := qtcontractgen.Check(repoRoot(t))
	if err != nil {
		t.Fatalf("verification contrats Qt: %v", err)
	}
	if len(stale) > 0 {
		t.Fatalf("fichiers generes obsoletes: %v (lancer scripts\\relai.bat contracts)", stale)
	}
}

// Aucune cle ni commande du contrat ne doit rester en litteral dans le code Qt
// de production : tout passe par qt_contract_generated.h.
func TestQtProductionUsesGeneratedContractSymbols(t *testing.T) {
	schema, err := qtcontractgen.LoadSchema(repoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	keys := schema.AllKeyNames()
	keyAlt := strings.Join(regexpQuoteAll(keys), "|")
	keyAccess := regexp.MustCompile(`\.(?:value|contains)\(\s*(?:QStringLiteral\()?"(?:` + keyAlt + `)"`)
	keyIndex := regexp.MustCompile(`\[\s*(?:QStringLiteral\()?"(?:` + keyAlt + `)"\s*\]`)
	cmdNames := make([]string, 0, len(schema.Commands))
	for _, c := range schema.Commands {
		cmdNames = append(cmdNames, c.Name)
	}
	cmdAlt := regexpQuoteAll(cmdNames)
	cmdCall := regexp.MustCompile(`(?:qtCommand|sendCommand)\(\s*(?:QStringLiteral\()?"(?:` + strings.Join(cmdAlt, "|") + `)"`)
	for name, src := range readQtProductionFiles(t) {
		if strings.HasSuffix(name, "_generated.h") {
			continue
		}
		if loc := keyAccess.FindStringIndex(src); loc != nil {
			t.Errorf("%s: cle de contrat en litteral %q (utiliser qt_contract_generated.h)", name, src[loc[0]:loc[1]])
		}
		if loc := keyIndex.FindStringIndex(src); loc != nil {
			t.Errorf("%s: cle de contrat en litteral %q (utiliser qt_contract_generated.h)", name, src[loc[0]:loc[1]])
		}
		if loc := cmdCall.FindStringIndex(src); loc != nil {
			t.Errorf("%s: commande en litteral %q (utiliser qt_contract_generated.h)", name, src[loc[0]:loc[1]])
		}
	}
}

func regexpQuoteAll(values []string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = regexp.QuoteMeta(v)
	}
	return out
}

// La liste des sources du module Qt dans CMakeLists.txt doit couvrir tous les
// .cpp de production (hors tests et benchmark dedie).
func TestQtBuildSourcesComplete(t *testing.T) {
	root := repoRoot(t)
	qtDir := filepath.Join(root, "qt")
	buildScript, err := os.ReadFile(filepath.Join(root, "CMakeLists.txt")) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	src := string(buildScript)
	start := strings.Index(src, "set(RELAI_QT_SOURCES")
	if start < 0 {
		t.Fatal("set(RELAI_QT_SOURCES) absent de CMakeLists.txt")
	}
	end := strings.Index(src[start:], ")")
	if end < 0 {
		t.Fatal("fin de set(RELAI_QT_SOURCES) introuvable")
	}
	for _, m := range regexp.MustCompile(`qt/([A-Za-z0-9_]+\.cpp)`).FindAllStringSubmatch(src[start:start+end], -1) {
		listed[m[1]] = true
	}
	entries, err := os.ReadDir(qtDir)
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".cpp") || strings.HasSuffix(name, "_test.cpp") || name == "perf_bench.cpp" {
			continue
		}
		expected[name] = true
		if !listed[name] {
			t.Errorf("qt/%s absent de la liste CMakeLists.txt", name)
		}
	}
	for name := range listed {
		if !expected[name] {
			t.Errorf("CMakeLists.txt reference %s qui n'est pas un source de production", name)
		}
	}
}

// Les conversions debit affiche (kbps) <-> protocole (bps) doivent passer par
// stream_options.h et ne pas etre recopiees dans les vues Qt.
func TestQtBitrateConversionHasSingleOwner(t *testing.T) {
	for name, src := range readQtProductionFiles(t) {
		if name == "stream_options.h" || name == "stream_options_generated.h" {
			continue
		}
		for _, token := range []string{"+ 500) / 1000", "value() * 1000"} {
			if strings.Contains(src, token) {
				t.Errorf("%s: conversion de debit locale %q interdite (proprietaire: stream_options.h)", name, token)
			}
		}
	}
}

var _ = readQtProductionSources
