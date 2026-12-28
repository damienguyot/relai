//go:build ts3e2e

package integration

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// La sortie brutale laisse le client fantome cote serveur jusqu'au ping
// timeout (meme identite TS3). Le fichier zz_* garantit que ce test s'execute
// en dernier dans la suite, apres tous les autres tests qui utilisent le profil.
func TestRealTS3ForceExitCleansChildren(t *testing.T) {
	ts3Exe := requiredEnv(t, "RELAI_TEST_TS3_EXE")
	profile := requiredEnv(t, "RELAI_TEST_TS3_PROFILE")
	server := requiredEnv(t, "RELAI_TEST_SERVER")
	repoRoot := integrationRepoRoot(t)
	work, dataDir := stageTS3Workspace(t, repoRoot, profile)
	cmd := launchTS3(t, ts3Exe, work, ts3ServerURI(t, server, "relai-e2e-force-exit"))
	t.Cleanup(func() { killRemainingChildren(cmd.Pid()) })
	logPath := filepath.Join(dataDir, "plugin.log")
	waitPluginReady(t, logPath)
	waitForCondition(t, 60*time.Second, "publication TS3 active avant sortie brutale", func() bool {
		log := readFileString(logPath)
		return strings.Contains(log, "pub=true") && pluginLogFrames(log) >= 3
	})
	waitForCondition(t, 15*time.Second, "encodeur ffmpeg enfant de TS3", func() bool {
		return len(listChildPIDs(t, cmd.Pid(), "ffmpeg.exe")) > 0
	})
	writeStageFile(t, filepath.Join(dataDir, "test_force_exit"), "1")
	if !waitProcessExit(cmd.Pid(), 10*time.Second) {
		t.Fatal("TS3 toujours vivant apres le marqueur test_force_exit")
	}
	waitForCondition(t, 10*time.Second, "processus enfants termines apres sortie brutale TS3", func() bool {
		return len(listChildPIDs(t, cmd.Pid(), "ffmpeg.exe")) == 0 &&
			len(listChildPIDs(t, cmd.Pid(), "relai-audio.exe")) == 0
	})
	if strings.Contains(readFileString(logPath), "plugin arret") {
		t.Fatal("la sortie forcee ne doit pas passer par ts3plugin_shutdown")
	}
	t.Log("cycle de vie TS3 valide: aucun ffmpeg/relai-audio orphelin apres sortie brutale (test_force_exit)")
}
