//go:build ts3e2e

package integration

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func listChildPIDs(t *testing.T, parentPID int, image string) []int {
	t.Helper()
	script := fmt.Sprintf(`$p = Get-CimInstance Win32_Process -Filter "Name='%s'" | Where-Object { $_.ParentProcessId -eq %d }; foreach ($x in @($p)) { if ($x) { Write-Output $x.ProcessId } }`, image, parentPID)
	out, err := exec.Command("powershell.exe", "-NoProfile", "-Command", script).Output()
	if err != nil {
		t.Fatalf("liste processus enfants %s: %v", image, err)
	}
	var pids []int
	for _, line := range strings.Fields(string(out)) {
		if pid, err := strconv.Atoi(strings.TrimSpace(line)); err == nil && pid > 0 {
			pids = append(pids, pid)
		}
	}
	return pids
}

func killRemainingChildren(parentPID int) {
	for _, image := range []string{"ffmpeg.exe", "relai-audio.exe"} {
		script := fmt.Sprintf(`$p = Get-CimInstance Win32_Process -Filter "Name='%s'" | Where-Object { $_.ParentProcessId -eq %d }; foreach ($x in @($p)) { if ($x) { taskkill /F /PID $x.ProcessId *> $null } }`, image, parentPID)
		_ = exec.Command("powershell.exe", "-NoProfile", "-Command", script).Run()
	}
}

func TestRealTS3PluginQtReload(t *testing.T) {
	ts3Exe := requiredEnv(t, "RELAI_TEST_TS3_EXE")
	profile := requiredEnv(t, "RELAI_TEST_TS3_PROFILE")
	server := requiredEnv(t, "RELAI_TEST_SERVER")
	repoRoot := integrationRepoRoot(t)
	work, dataDir := stageTS3UIWorkspace(t, repoRoot, profile)
	cmd := launchTS3(t, ts3Exe, work, ts3ServerURI(t, server, "relai-e2e-qt-reload"))
	logPath := filepath.Join(dataDir, "plugin.log")
	waitPluginReady(t, logPath)
	client := newE2eQtClient(dataDir)
	if data := client.call(t, "ping", "", nil); data["active"] != true {
		t.Fatalf("pont E2E Qt inactif avant rechargement: %v", data)
	}
	if n := strings.Count(readFileString(logPath), "module Qt charge"); n != 1 {
		t.Fatalf("chargements Qt avant rechargement = %d, attendu 1", n)
	}
	writeStageFile(t, filepath.Join(dataDir, "dev_qt_reload"), "1")
	waitForCondition(t, 30*time.Second, "module Qt recharge a chaud", func() bool {
		log := readFileString(logPath)
		return strings.Count(log, "module Qt charge") >= 2 && strings.Contains(log, "rechargement Qt demande par marqueur")
	})
	waitForCondition(t, 20*time.Second, "pont E2E actif apres rechargement", func() bool {
		data := client.call(t, "ping", "", nil)
		return data["active"] == true
	})
	waitForCondition(t, 20*time.Second, "onglet Stream reinjecte apres rechargement", func() bool {
		tabs := snapshotEntries(client.snapshot(t), "tabs")
		return len(tabs) >= 2 && strings.HasPrefix(fmt.Sprint(tabs[1]["text"]), "Stream (Relai")
	})
	log := readFileString(logPath)
	if strings.Contains(log, `level=WARN msg="rechargement Qt"`) {
		t.Fatalf("rechargement Qt en erreur:\n%s", tailString(log, 3000))
	}
	saveScreenshot(t, client, dataDir, "lifecycle-qt-reload.png")
	closeTS3Gracefully(t, cmd, dataDir)
	t.Log("cycle de vie Qt valide: rechargement a chaud, pont E2E et onglet Stream operationnels")
}
