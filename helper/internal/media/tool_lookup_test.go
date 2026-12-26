package media

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindToolRelaiAndLegacyFallbacks(t *testing.T) {
	base := t.TempDir()
	t.Setenv("APPDATA", base)
	name := "relai_probe_tool.exe"
	suffix := "RELAI_PROBE_TOOL"
	for _, env := range []string{
		"RELAI_TOOL_" + suffix,
		"TS3_SCREENSHARE_TOOL_" + suffix,
		"TS6SHARE_TOOL_" + suffix,
		"RELAI_TOOL_DIR",
		"TS3_SCREENSHARE_TOOL_DIR",
		"TS6SHARE_TOOL_DIR",
	} {
		t.Setenv(env, "")
	}

	writeTool := func(dir string) string {
		t.Helper()
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	legacyOne := writeTool(filepath.Join(base, "ts3-screenshare"))
	legacyTwo := writeTool(filepath.Join(base, "TS6Share"))
	current := writeTool(filepath.Join(base, "relai"))

	if got := findTool(name); got != current {
		t.Fatalf("findTool = %q, attendu dossier courant %q", got, current)
	}
	if err := os.Remove(current); err != nil {
		t.Fatal(err)
	}
	if got := findTool(name); got != legacyOne {
		t.Fatalf("findTool = %q, attendu ts3-screenshare %q", got, legacyOne)
	}
	if err := os.Remove(legacyOne); err != nil {
		t.Fatal(err)
	}
	if got := findTool(name); got != legacyTwo {
		t.Fatalf("findTool = %q, attendu TS6Share %q", got, legacyTwo)
	}

	envTool := filepath.Join(base, "env-tool.exe")
	if err := os.WriteFile(envTool, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RELAI_TOOL_"+suffix, envTool)
	if got := findTool(name); got != envTool {
		t.Fatalf("findTool env RELAI = %q, attendu %q", got, envTool)
	}
	t.Setenv("RELAI_TOOL_"+suffix, "")
	t.Setenv("TS3_SCREENSHARE_TOOL_"+suffix, envTool)
	if got := findTool(name); got != envTool {
		t.Fatalf("findTool env TS3_SCREENSHARE = %q, attendu %q", got, envTool)
	}
	t.Setenv("TS3_SCREENSHARE_TOOL_"+suffix, "")
	t.Setenv("TS6SHARE_TOOL_"+suffix, envTool)
	if got := findTool(name); got != envTool {
		t.Fatalf("findTool env TS6SHARE = %q, attendu %q", got, envTool)
	}
}
