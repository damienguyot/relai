package main

import (
	"io"
	"log/slog"
	"os"
	"syscall"
	"testing"
)

func testCmdLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type cmdSaveGlobals struct {
	logger       *slog.Logger
	logFile      *os.File
	router       *hostRouter
	appDataDir   string
	pluginDir    string
	qtDLL        *syscall.DLL
	qtProcs      map[string]*syscall.Proc
	qtActive     bool
	playStart    func(string)
	playStop     func(string)
	hookState    testHooks
	debugEnabled bool
	verbose      bool
	events       chan event
	inited       bool
	versionFn    func() string
}

func saveCmdGlobals(t *testing.T) {
	saved := cmdSaveGlobals{
		logger: logger, logFile: logFile, router: router, appDataDir: appDataDir,
		pluginDir: pluginDir, qtDLL: qtDLL, qtProcs: qtProcs, qtActive: qtActive,
		playStart: playStreamStartSound, playStop: playStreamStopSound, hookState: hooks, debugEnabled: debugEnabled,
		verbose: verboseLogging.Load(), events: events, inited: inited, versionFn: ts3ClientVersionProvider,
	}
	t.Cleanup(func() {
		verboseLogging.Store(saved.verbose)
		logger = saved.logger
		logFile = saved.logFile
		router = saved.router
		appDataDir = saved.appDataDir
		pluginDir = saved.pluginDir
		qtDLL = saved.qtDLL
		qtProcs = saved.qtProcs
		qtActive = saved.qtActive
		playStreamStartSound = saved.playStart
		playStreamStopSound = saved.playStop
		hooks = saved.hookState
		debugEnabled = saved.debugEnabled
		events = saved.events
		inited = saved.inited
		ts3ClientVersionProvider = saved.versionFn
	})
}
