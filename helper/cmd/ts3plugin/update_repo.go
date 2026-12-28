package main

import (
	"syscall"
	"unsafe"
)

const (
	// relaiGitHubRepoURL est l'URL publique du depot GitHub de Relai.
	relaiGitHubRepoURL = "https://github.com/damienguyot/relai"
	// relaiGitHubLatestReleaseURL interroge la derniere release publiee.
	relaiGitHubLatestReleaseURL = "https://api.github.com/repos/damienguyot/relai/releases/latest"
)

var openGitHubRepoFunc = openGitHubRepo

func openGitHubRepo() {
	verb, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return
	}
	target, err := syscall.UTF16PtrFromString(relaiGitHubRepoURL)
	if err != nil {
		return
	}
	shell32 := syscall.NewLazyDLL("shell32.dll")
	proc := shell32.NewProc("ShellExecuteW")
	r, _, _ := proc.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1) //nolint:gosec // appel Win32 ShellExecuteW verifie, chaines locales
	if r <= 32 && logger != nil {
		logger.Info("ouverture depot GitHub impossible", "code", r)
	}
}
