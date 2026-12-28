package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readPluginLog(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // plugin.log dans un dossier temporaire de test
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func waitPluginLog(t *testing.T, path, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil && strings.Contains(string(data), want) { //nolint:gosec // plugin.log dans un dossier temporaire de test
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("journal sans %q", want)
}

func TestStreamLoggingFiltersLevels(t *testing.T) {
	saveCmdGlobals(t)
	dir := t.TempDir()
	debugEnabled = false
	setStreamLogging(false)
	setupLogger(dir)
	path := filepath.Join(dir, "plugin.log")
	t.Cleanup(func() {
		if logFile != nil {
			_ = logFile.Close()
		}
	})
	logger.Debug("debug_hidden")
	logger.Info("info_visible")
	logger.Warn("warn_hidden")
	logger.Error("error_visible")
	logger.With("extra", "v").WithGroup("grp").Info("grouped_visible")
	text := readPluginLog(t, path)
	for _, want := range []string{"level=INFO msg=info_visible", "level=ERROR msg=error_visible", "msg=grouped_visible"} {
		if !strings.Contains(text, want) {
			t.Fatalf("journal sans %q: %s", want, text)
		}
	}
	for _, banned := range []string{"debug_hidden", "warn_hidden"} {
		if strings.Contains(text, banned) {
			t.Fatalf("journal ne doit pas contenir %q hors Logging: %s", banned, text)
		}
	}
	if !strings.Contains(text, "time=") {
		t.Fatalf("journal sans horodatage time=: %s", text)
	}

	setStreamLogging(true)
	logger.Debug("debug_visible")
	logger.Info("info_verbose")
	logger.Warn("warn_visible")
	logger.Error("error_verbose")
	text = readPluginLog(t, path)
	for _, want := range []string{
		"level=DEBUG msg=debug_visible",
		"level=INFO msg=info_verbose",
		"level=WARN msg=warn_visible",
		"level=ERROR msg=error_verbose",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("mode Logging sans %q: %s", want, text)
		}
	}
}

func TestStreamLoggingWorkerRxAndTxLines(t *testing.T) {
	saveCmdGlobals(t)
	dir := t.TempDir()
	debugEnabled = false
	setStreamLogging(false)
	setupLogger(dir)
	path := filepath.Join(dir, "plugin.log")
	t.Cleanup(func() {
		if logFile != nil {
			_ = logFile.Close()
		}
	})
	router = nil
	events = make(chan event, 16)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		worker(stop)
		close(done)
	}()
	events <- event{kind: evPacket, line: "dummy_timerevent"}
	events <- event{kind: evPacket, line: "generic_stream_line"}
	waitPluginLog(t, path, "msg=rx line=generic_stream_line")
	if text := readPluginLog(t, path); strings.Contains(text, "dummy_timerevent") {
		t.Fatalf("ligne rx generique journalisee hors Logging: %s", text)
	}

	setStreamLogging(true)
	events <- event{kind: evPacket, line: "generic_rx_verbose"}
	waitPluginLog(t, path, "level=INFO msg=rx line=generic_rx_verbose")
	events <- event{kind: evPacket, line: "dummy_timerevent"}
	// Laisse le worker traiter l'evenement puis verifie que le heartbeat TS3
	// reste exclu du journal meme en mode Logging.
	events <- event{kind: evPacket, line: "after_dummy_probe"}
	waitPluginLog(t, path, "level=INFO msg=rx line=after_dummy_probe")
	if text := readPluginLog(t, path); strings.Contains(text, "dummy_timerevent") {
		t.Fatalf("dummy_timerevent ne doit jamais etre journalise: %s", text)
	}
	if rc := sendLineOn(0, "generic_tx"); rc != -1 {
		t.Fatalf("sendLineOn sans session = %d", rc)
	}
	waitPluginLog(t, path, "level=INFO msg=tx line=generic_tx")
	close(stop)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker ne s'arrete pas")
	}
	setStreamLogging(false)
}

func TestQtCommandsToggleStreamLogging(t *testing.T) {
	saveCmdGlobals(t)
	logger = testCmdLogger()
	debugEnabled = false
	setStreamLogging(false)
	router = newHostRouter(t.TempDir())
	defer func() {
		router.closeAll()
		setStreamLogging(false)
	}()
	if got := qtCommand("update_stream", `{"debug":true}`); got != "{}" {
		t.Fatalf("update_stream debug=true: %q", got)
	}
	if !streamLoggingActive() {
		t.Fatal("update_stream debug=true doit activer le journal verbeux")
	}
	if got := qtCommand("update_stream", `{"debug":false}`); got != "{}" {
		t.Fatalf("update_stream debug=false: %q", got)
	}
	if streamLoggingActive() {
		t.Fatal("update_stream debug=false doit couper le journal verbeux")
	}
	share := `{"name":"Test","source":{"kind":"screen"},"debug":true}`
	if got := qtCommand("share", share); got != "{}" {
		t.Fatalf("share: %q", got)
	}
	if !streamLoggingActive() {
		t.Fatal("share avec Logging doit activer le journal verbeux")
	}
	if got := qtCommand("stop_share", `{}`); got != "{}" {
		t.Fatalf("stop_share: %q", got)
	}
	if streamLoggingActive() {
		t.Fatal("stop_share doit couper le journal verbeux")
	}
}
