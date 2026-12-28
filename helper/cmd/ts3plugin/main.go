package main

/*
#cgo CFLAGS: -I${SRCDIR} -I${SRCDIR}/../../../refs/ts3client-pluginsdk/include
#cgo LDFLAGS: -luser32 -lshell32
#include <stdlib.h>
#include <stdint.h>
#include "plugin.h"
*/
import "C"

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type eventKind int

const (
	evPacket eventKind = iota
	evConnected
	evDisconnected
	evTab
)

type event struct {
	kind    eventKind
	line    string
	id      uint16
	state   int
	name    string
	session uintptr
}

var (
	debugEnabled bool
	initMu       sync.Mutex
	router       *hostRouter
	pluginDir    string
	logger       *slog.Logger
	logFile      *os.File
	events       chan event
	inited       bool
	pluginStop   chan struct{}
	pluginWG     sync.WaitGroup
)

func setupLogger(dataDir string) {
	path := filepath.Join(dataDir, "plugin.log")
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if st, err := os.Stat(path); err == nil && st.Size() >= pluginLogMaxBytes {
		flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err == nil {
		logFile = f
	} else {
		f = nil
	}
	w := io.Discard
	if f != nil {
		w = newCappedLogWriter(f, pluginLogMaxBytes)
	}
	verboseLogging.Store(debugEnabled)
	h := slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug})
	logger = slog.New(&levelFilterHandler{next: h, verbose: &verboseLogging})
}

func cLog(msg string) {
	if logger != nil {
		logger.Info("native", "msg", msg)
	}
}

func readTS3ClientLibVersion() string {
	var buf [256]C.char
	if C.relai_client_lib_version(&buf[0], C.int(len(buf))) == 0 {
		return ""
	}
	return C.GoString(&buf[0])
}

func logTS3Error(msg string) {
	cs := C.CString(msg)
	defer C.free(unsafe.Pointer(cs))
	C.relai_log_error(cs)
}

func sendLineOn(session uintptr, line string) int {
	if streamLoggingActive() && logger != nil {
		l := line
		if len(l) > 12000 {
			l = l[:12000] + "..."
		}
		logger.Info("tx", "line", l)
	}
	cs := C.CString(line)
	defer C.free(unsafe.Pointer(cs))
	return int(C.relai_native_send_on(C.uintptr_t(session), cs))
}

func worker(stop <-chan struct{}) {
	for {
		var ev event
		select {
		case <-stop:
			return
		case next, ok := <-events:
			if !ok {
				return
			}
			ev = next
		}
		switch ev.kind {
		case evPacket:
			// TS3 emet un paquet interne "dummy_timerevent" toutes les ~1 s (heartbeat
			// du client, sans donnees de stream) : on continue de le transmettre a
			// App, mais on ne le journalise pas pour ne pas spammer plugin.log.
			if !strings.HasPrefix(ev.line, "dummy_timerevent") &&
				(streamLoggingActive() || strings.Contains(ev.line, "stream") || strings.HasPrefix(ev.line, "error")) {
				line := ev.line
				if len(line) > 12000 {
					line = line[:12000] + "..."
				}
				if logger != nil {
					logger.Info("rx", "line", line)
				}
			}
			if router != nil && ev.session != 0 {
				router.ensureSession(ev.session).app.OnPacket(ev.line)
			}
		case evConnected:
			if logger != nil {
				logger.Info("ts3 connected", "self", ev.id, "session", ev.session)
			}
			if router == nil || ev.session == 0 {
				continue
			}
			s := router.ensureSession(ev.session)
			s.app.OnConnected(ev.id)
			hooks.onSessionConnected(ev.session, s)
		case evDisconnected:
			if logger != nil {
				logger.Info("ts3 disconnected", "session", ev.session)
			}
			if router != nil && ev.session != 0 {
				if s := router.session(ev.session); s != nil {
					s.app.OnDisconnected()
				}
				router.removeSession(ev.session)
			}
		case evTab:
			if logger != nil {
				logger.Info("onglet actif", "state", ev.state, "serveur", ev.name, "session", ev.session)
			}
			if router != nil {
				router.setActiveTab(ev.state, ev.name, ev.session)
			}
		}
	}
}

//export goTs3Init
func goTs3Init() C.int {
	initMu.Lock()
	defer initMu.Unlock()
	if inited {
		return 0
	}
	var buf [1024]C.char
	moduleDir := ""
	if C.relai_module_directory(&buf[0], C.int(len(buf))) > 0 {
		moduleDir = C.GoString(&buf[0])
	}
	dataDir, err := ensurePluginDataDir(moduleDir)
	if err != nil {
		return 1
	}
	initPluginRuntime(dataDir)
	setupLogger(dataDir)
	if err := checkTS3ClientVersion(); err != nil {
		if logger != nil {
			logger.Error("chargement refuse", "err", err)
		}
		logTS3Error("Relai : " + err.Error())
		if logFile != nil {
			_ = logFile.Close()
			logFile = nil
		}
		return 1
	}
	devMode := devModeEnabled(dataDir)
	if devMode {
		loadTestHooks(dataDir)
	}
	if moduleDir != "" {
		pluginDir = moduleDir
		_ = os.Setenv("RELAI_TOOL_DIR", moduleDir)
		if logger != nil {
			exe, _ := os.Executable()
			logger.Info("plugin demarre", "dir", moduleDir, "exe", exe)
		}
	}
	events = make(chan event, 4096)
	router = newHostRouter(dataDir)
	if pluginDir != "" {
		if err := initQtModule(); err != nil {
			if logger != nil {
				logger.Warn("module Qt indisponible", "err", err)
			}
		} else {
			setQtActive(true)
		}
	}
	if qtIsActive() {
		router.attachUI(&qtHost{router: router})
		pushQtState()
		if startupUpdateCheckEligible() {
			router.startStartupUpdateCheck()
		}
	} else if logger != nil {
		logger.Warn("interface Qt non chargee : aucun panneau")
	}
	inited = true
	pluginStop = make(chan struct{})
	pluginWG.Add(1)
	go func() {
		defer pluginWG.Done()
		worker(pluginStop)
	}()
	if devWatchEnabled(dataDir, pluginDir) {
		pluginWG.Add(1)
		go func() {
			defer pluginWG.Done()
			devWatchLoop(pluginStop)
		}()
	}
	pluginWG.Add(1)
	go func() {
		defer pluginWG.Done()
		ticker := time.NewTicker(150 * time.Millisecond)
		defer ticker.Stop()
		C.relai_poll_tab()
		for {
			select {
			case <-pluginStop:
				return
			case <-ticker.C:
				C.relai_poll_tab()
			}
		}
	}()
	return 0
}

//export goTs3Shutdown
func goTs3Shutdown() {
	initMu.Lock()
	defer initMu.Unlock()
	if !inited {
		return
	}
	if logger != nil {
		logger.Info("plugin arret")
	}
	if pluginStop != nil {
		close(pluginStop)
		pluginWG.Wait()
		pluginStop = nil
	}
	if qtIsActive() {
		shutdownQtModule()
	}
	if router != nil {
		router.closeAll()
	}
	inited = false
}

//export goTs3IsDevMode
func goTs3IsDevMode() C.int {
	if devModeForApp() {
		return 1
	}
	return 0
}

//export goTs3Log
func goTs3Log(line *C.char) {
	cLog(C.GoString(line))
}

func handleTabState(state int, name string, session uintptr) {
	if events == nil {
		return
	}
	events <- event{kind: evTab, state: state, name: name, session: session}
}

//export goTs3OnTabState
func goTs3OnTabState(state C.int, name *C.char, session C.uintptr_t) {
	handleTabState(int(state), C.GoString(name), uintptr(session))
}

func handlePacketFrom(session uintptr, payload string) {
	if events == nil {
		return
	}
	events <- event{kind: evPacket, session: session, line: payload}
}

//export goTs3OnPacketFrom
func goTs3OnPacketFrom(session C.uintptr_t, payload *C.char) {
	handlePacketFrom(uintptr(session), C.GoString(payload))
}

func handleSessionConnected(session uintptr, selfID uint16) {
	if events == nil {
		return
	}
	events <- event{kind: evConnected, session: session, id: selfID}
}

//export goTs3OnSessionConnected
func goTs3OnSessionConnected(session C.uintptr_t, selfID C.int) {
	handleSessionConnected(uintptr(session), uint16(selfID))
}

func handleSessionDisconnected(session uintptr) {
	if events == nil {
		return
	}
	events <- event{kind: evDisconnected, session: session}
}

//export goTs3OnSessionDisconnected
func goTs3OnSessionDisconnected(session C.uintptr_t) {
	handleSessionDisconnected(uintptr(session))
}

//export goTs3OnMenu
func goTs3OnMenu(id C.int) {
	switch int(id) {
	case 1:
		if qtIsActive() {
			openQtOptions()
		}
	case 2:
		openGitHubRepoFunc()
	case 3:
		manualUpdateCheckFn()
	case 4:
		if devModeEnabled(appDataDir) {
			triggerQtReloadFn()
		} else if logger != nil {
			logger.Warn("action dev refusee : mode developpement inactif", "menu", 4)
		}
	case 5:
		if devModeEnabled(appDataDir) {
			go startFullUpdateFn()
		} else if logger != nil {
			logger.Warn("action dev refusee : mode developpement inactif", "menu", 5)
		}
	}
}

func requestTS3Quit() {
	if qtIsActive() {
		callQtNoArg("relaiqt_request_quit")
		return
	}
	hwnd := uintptr(C.relai_find_main_window())
	if hwnd == 0 {
		return
	}
	proc := syscall.NewLazyDLL("user32.dll").NewProc("PostMessageW")
	_, _, _ = proc.Call(hwnd, 0x0010, 0, 0)
}

func main() {}
