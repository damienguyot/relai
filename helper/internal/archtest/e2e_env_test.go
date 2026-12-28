package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTs3E2EEnvironmentWiring(t *testing.T) {
	root := repoRoot(t)
	read := func(rel string) string {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) //nolint:gosec // lecture d un fichier du depot dans un test d architecture
		if err != nil {
			t.Fatalf("lecture %s: %v", rel, err)
		}
		return string(data)
	}
	example := read(".env.example")
	for _, key := range []string{"TS3_INSTALL_DIR=", "TS6_SERVER_MODE=", "TS3_TEST_SERVER=", "TS3_TEST_PORT="} {
		if !strings.Contains(example, key) {
			t.Errorf(".env.example doit contenir %s", key)
		}
	}
	if !strings.Contains(read(".gitignore"), ".env") {
		t.Error(".gitignore doit ignorer .env")
	}
	script := read("scripts/lib/ts3-e2e.ps1")
	for _, want := range []string{
		"runtime", "ts6-server-e2e", "ts3-e2e",
		"6.0.0-beta15.1", "D41405D50A00EBF574AD809C793264AD2D709DF4D904483AD01E9EBB36C2C190",
		"3.6.2", "EAB9E0C1A7134643E5F7116B7E0E58FAFFB20D6DB528F8B333D2C2B5D1AB68AE",
		"--accept-ts6-license", "mute_ts3_profile.py", "prepare_ts6_server_db.py", "RELAI_TEST_NO_AUDIO",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("scripts/lib/ts3-e2e.ps1 ne contient pas %q", want)
		}
	}
	relai := read("scripts/lib/relai.ps1")
	if !strings.Contains(relai, "'test-ts3'") {
		t.Error("scripts/lib/relai.ps1 doit exposer test-ts3")
	}
	doc := read("docs/DOCS-TS3-E2E.md")
	if strings.Contains(doc, "docs/dev") {
		t.Error("la documentation publique ne doit pas referencer docs/dev")
	}
	for _, want := range []string{"-localconfig", "-configname=", "test_data_dir", "test_quit", "test_force_exit", "test_no_audio", "test_audio_playback", "test_share_audio", "test_auto_watch", "prepare_ts6_server_db.py", "TestRealTS3UIUpdateFlow", "TestRealTS3ViewerFlow", "TestRealTS3TS6ClientWatchPublishFlow", "TestRealTS3AudioPublishFlow", "TestRealTS3AudioViewerPlayback", "TestRealTS3PluginQtReload", "TestRealTS3ForceExitCleansChildren", "TestRealTS3ServerClientVersionMatrix", "TestRealTS3ServerSessionRecoveryAfterDisconnect", "test_update_base_url", "muet"} {
		if !strings.Contains(doc, want) {
			t.Errorf("docs/DOCS-TS3-E2E.md doit documenter %q", want)
		}
	}
}
