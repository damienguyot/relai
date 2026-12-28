package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type lifecycleNotifier struct {
	mu    sync.Mutex
	count int
}

func (n *lifecycleNotifier) Notify() {
	n.mu.Lock()
	n.count++
	n.mu.Unlock()
}

func (n *lifecycleNotifier) NotifyFrame() {}

func (n *lifecycleNotifier) Count() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.count
}

func TestGoTs3ShutdownClosesSessionsAndIsIdempotent(t *testing.T) {
	saveCmdGlobals(t)
	oldProvider := ts3ClientVersionProvider
	t.Cleanup(func() { ts3ClientVersionProvider = oldProvider })
	ts3ClientVersionProvider = func() string { return "3.6.2 [Build: 1695203293]" }
	base := t.TempDir()
	t.Setenv("APPDATA", base)
	pluginDir = ""
	router = nil
	events = nil
	pluginStop = nil
	inited = false
	setQtActive(false)

	if rc := goTs3Init(); rc != 0 {
		t.Fatalf("goTs3Init = %d, attendu 0", rc)
	}
	handleTabState(1, "lifecycle.example", 0x4242)
	deadline := time.Now().Add(3 * time.Second)
	for router.session(0x4242) == nil {
		if time.Now().After(deadline) {
			t.Fatal("session TS6 non creee par le worker")
		}
		time.Sleep(10 * time.Millisecond)
	}
	goTs3Shutdown()
	if inited || pluginStop != nil {
		t.Fatalf("etat residuel apres arret: inited=%v stop=%v", inited, pluginStop)
	}
	if router.session(0x4242) != nil || router.activeSelf() != 0 {
		t.Fatalf("session residuelle apres arret: active=%x", router.activeSelf())
	}
	goTs3Shutdown()
	logData, err := os.ReadFile(filepath.Join(base, "relai", "plugin.log")) //nolint:gosec // plugin.log dans un dossier temporaire de test
	if err != nil {
		t.Fatalf("lire plugin.log: %v", err)
	}
	if !strings.Contains(string(logData), "plugin arret") {
		t.Fatalf("arret non journalise: %s", logData)
	}
	if logFile != nil {
		_ = logFile.Close()
		logFile = nil
	}
}

func TestHostRouterRemoveActiveSessionNotifiesAndCloses(t *testing.T) {
	r := newHostRouter(t.TempDir())
	n := &lifecycleNotifier{}
	r.attachUI(n)
	r.setActiveTab(1, "serveur-actif", 0x99)
	if r.session(0x99) == nil || r.activeSelf() != 0x99 {
		t.Fatalf("session active absente: active=%x", r.activeSelf())
	}
	before := n.Count()
	r.removeSession(0x99)
	if r.session(0x99) != nil || r.activeSelf() != 0 {
		t.Fatalf("session non fermee: active=%x", r.activeSelf())
	}
	if n.Count() <= before {
		t.Fatal("retrait de la session active sans notification UI")
	}
	if snap := r.Snapshot(); snap.Connected {
		t.Fatalf("snapshot connecte apres retrait: %+v", snap)
	}
	r.removeSession(0x99)
	r.closeAll()
}
