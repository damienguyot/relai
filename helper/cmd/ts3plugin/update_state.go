package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type updateState struct {
	mu      sync.Mutex
	version string
	tag     releaseTag
	hasTag  bool
	cancel  context.CancelFunc
	started bool
	closed  bool
	manual  bool
}

func (u *updateState) setAvailable(tag releaseTag) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.closed {
		return false
	}
	u.version = tag.plugin.String()
	u.tag = tag
	u.hasTag = true
	return true
}

func (u *updateState) clear() {
	u.mu.Lock()
	u.version = ""
	u.tag = releaseTag{}
	u.hasTag = false
	u.mu.Unlock()
}

func (u *updateState) snapshot() (string, releaseTag, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.version, u.tag, u.hasTag
}

func (u *updateState) beginStartup(cancel context.CancelFunc) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.closed || u.started {
		return false
	}
	u.started = true
	u.cancel = cancel
	return true
}

func (u *updateState) beginManual() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.closed || u.manual {
		return false
	}
	u.manual = true
	return true
}

func (u *updateState) endManual() {
	u.mu.Lock()
	u.manual = false
	u.mu.Unlock()
}

func (u *updateState) disable() {
	u.mu.Lock()
	u.version = ""
	u.tag = releaseTag{}
	u.hasTag = false
	if u.cancel != nil {
		u.cancel()
		u.cancel = nil
	}
	u.mu.Unlock()
}

func (u *updateState) shutdown() {
	u.mu.Lock()
	u.closed = true
	u.version = ""
	u.tag = releaseTag{}
	u.hasTag = false
	if u.cancel != nil {
		u.cancel()
		u.cancel = nil
	}
	u.mu.Unlock()
}

func (r *hostRouter) updateVersionForState() string {
	if !r.preferences().ShowUpdateAlert {
		return ""
	}
	version, _, _ := r.updates.snapshot()
	return version
}

func (r *hostRouter) notifyUI() {
	if u := r.currentUI(); u != nil {
		u.Notify()
	}
}

func (r *hostRouter) applyUpdateAlertResult(result updateCheckResult) {
	if !r.preferences().ShowUpdateAlert {
		r.updates.clear()
		return
	}
	if result.Status == updateAvailable {
		r.updates.setAvailable(result.Latest)
	} else {
		r.updates.clear()
	}
	r.notifyUI()
}

func (r *hostRouter) startStartupUpdateCheck() {
	if !r.preferences().ShowUpdateAlert {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	if !r.updates.beginStartup(cancel) {
		cancel()
		return
	}
	go func() {
		defer cancel()
		result, err := checkForUpdate(ctx)
		if err != nil {
			if logger != nil {
				logger.Info("verification mise a jour au lancement", "err", err)
			}
			return
		}
		r.applyUpdateAlertResult(result)
	}()
}

func startupUpdateCheckEligible() bool {
	if pluginDir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(pluginDir, "relai-qt.dll"))
	return err == nil
}

func (r *hostRouter) runManualUpdateCheck() {
	if !r.updates.beginManual() {
		return
	}
	defer r.updates.endManual()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := checkForUpdate(ctx)
	if err != nil {
		if logger != nil {
			logger.Info("verification manuelle mise a jour", "err", err)
		}
		updateDialogFunc("Mise à jour", "Impossible de vérifier les mises à jour : "+err.Error(), false)
		return
	}
	r.applyUpdateAlertResult(result)
	switch result.Status {
	case updateAvailable:
		text := fmt.Sprintf("Relai v%s est disponible.\nTeamSpeak doit redémarrer pour installer la mise à jour.\n\nInstaller maintenant ?", result.Latest.plugin)
		if !updateDialogFunc("Mise à jour disponible", text, true) {
			return
		}
		installCtx, installCancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer installCancel()
		if err := applyReleaseUpdate(installCtx, result.Latest); err != nil {
			if logger != nil {
				logger.Info("installation mise a jour", "err", err)
			}
			updateDialogFunc("Mise à jour", "Échec de la mise à jour : "+err.Error(), false)
		}
	case updateIncompatibleTS:
		text := fmt.Sprintf("La version v%s nécessite TeamSpeak %s, incompatible avec TeamSpeak %s installé.",
			result.Latest.plugin, result.Latest.ts, requiredTS3Version)
		updateDialogFunc("Mise à jour", text, false)
	default:
		updateDialogFunc("Mise à jour", fmt.Sprintf("Relai v%s est à jour.", pluginVersion), false)
	}
}

var manualUpdateCheckFn = func() {
	if r := router; r != nil {
		go r.runManualUpdateCheck()
	}
}

var updateDialogFunc = nativeUpdateDialog

func nativeUpdateDialog(title, text string, confirm bool) bool {
	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return false
	}
	textPtr, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return false
	}
	flags := uintptr(0x00000040 | 0x00010000) // MB_ICONINFORMATION | MB_SETFOREGROUND
	if confirm {
		flags = 0x00000004 | 0x00000020 | 0x00010000 | 0x00040000 // MB_YESNO | MB_ICONQUESTION | MB_SETFOREGROUND | MB_TOPMOST
	}
	user32 := syscall.NewLazyDLL("user32.dll")
	proc := user32.NewProc("MessageBoxW")
	r, _, _ := proc.Call(0, uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(titlePtr)), flags) //nolint:gosec // appel Win32 MessageBoxW verifie, chaines locales
	if confirm {
		return r == 6 // IDYES
	}
	return r != 0
}
