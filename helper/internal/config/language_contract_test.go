package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type languageNormalizationContract struct {
	Normalize []struct {
		In   string `json:"in"`
		Want string `json:"want"`
	} `json:"normalize"`
}

func TestNormalizeLanguageContract(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller")
	}
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "docs", "contracts", "language-normalization.json")
	raw, err := os.ReadFile(path) //nolint:gosec // chemin de test maitrise (dossier temporaire ou depot)
	if err != nil {
		t.Fatalf("contrat de langue introuvable: %v", err)
	}
	var contract languageNormalizationContract
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatalf("contrat de langue invalide: %v", err)
	}
	if len(contract.Normalize) < 10 {
		t.Fatalf("contrat de langue trop court: %d cas", len(contract.Normalize))
	}
	for _, tc := range contract.Normalize {
		if got := NormalizeLanguage(tc.In); got != tc.Want {
			t.Errorf("NormalizeLanguage(%q) = %q, attendu %q (contrat partage)", tc.In, got, tc.Want)
		}
	}
}
