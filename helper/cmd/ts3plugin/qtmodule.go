package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"
)

// Chargement et appels du module Qt (relai-qt.dll). Separation stricte avec
// l'outillage de developpement (devtools.go) : la copie eventuelle depuis
// dev_dir est un parametre de reloadQtModule et s'execute apres dechargement
// de l'ancienne DLL (fichier deverrouille sous Windows).
var (
	qtMu          sync.Mutex
	qtCallMu      sync.RWMutex // protege les appels DLL pendant dechargement/rechargement
	qtLifecycleMu sync.Mutex   // serialise reload/shutdown du module Qt
	qtDLL         *syscall.DLL
	qtProcs       map[string]*syscall.Proc
	qtActive      bool
)

var (
	qtLoadDLL  = syscall.LoadDLL
	qtFindProc = func(dll *syscall.DLL, name string) (*syscall.Proc, error) {
		return dll.FindProc(name)
	}
	qtCallProc = func(p *syscall.Proc, args ...uintptr) (uintptr, error) {
		r, _, err := p.Call(args...)
		return r, err
	}
	qtReleaseDLL = func(dll *syscall.DLL) error { return dll.Release() }
)

func setQtActive(on bool) {
	qtMu.Lock()
	qtActive = on
	qtMu.Unlock()
}

func qtIsActive() bool {
	qtMu.Lock()
	defer qtMu.Unlock()
	return qtActive
}

func initQtModule() error {
	sourceDir := ""
	if devModeEnabled(appDataDir) {
		sourceDir = readDevDir(appDataDir)
	}
	return reloadQtModule(sourceDir)
}

func takeQtDLL() (*syscall.Proc, *syscall.DLL) {
	qtMu.Lock()
	defer qtMu.Unlock()
	shut := qtProcs["relaiqt_shutdown"]
	qtProcs = nil
	dll := qtDLL
	qtDLL = nil
	return shut, dll
}

// copyIfNewer remplace dst par src si mtime/taille different.
func copyIfNewer(src, dst string) error {
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	if st2, err := os.Stat(dst); err == nil && st2.ModTime().Equal(st.ModTime()) && st2.Size() == st.Size() {
		return nil
	}
	data, err := os.ReadFile(src) //nolint:gosec // DLL Qt copiee depuis le dossier plugins Relai
	if err != nil {
		return err
	}
	tmp := dst + ".new"
	if err := os.WriteFile(tmp, data, 0o600); err != nil { //nolint:gosec // chemin construit dans le dossier plugins Relai
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(dst)
		if err2 := os.Rename(tmp, dst); err2 != nil {
			_ = os.Remove(tmp)
			return err2
		}
	}
	return nil
}

// runReloadSteps impose l'ordre : decharger l'ancienne DLL, installer la
// nouvelle eventuelle (fichier deverrouille), puis charger. Une copie en
// erreur est journalisee mais n'empeche pas de recharger la DLL installee.
func runReloadSteps(unload func(), install func() error, load func() error) error {
	unload()
	if install != nil {
		if err := install(); err != nil && logger != nil {
			logger.Warn("copie relai-qt.dll", "err", err)
		}
	}
	return load()
}

// reloadQtModule decharge l'ancien module, installe eventuellement la DLL
// source (dev_dir) puis charge relai-qt.dll depuis le dossier plugins.
func reloadQtModule(sourceDir string) error {
	qtLifecycleMu.Lock()
	defer qtLifecycleMu.Unlock()
	return runReloadSteps(
		func() {
			// Retire la table de procs sous verrou : plus aucun nouvel appel
			// ne peut obtenir l'ancienne DLL. Les appels en cours (RLock) sont
			// attendus, puis le verrou est relache avant relaiqt_shutdown qui
			// peut attendre le thread GUI (qui peut lui-meme rappeler Go).
			qtCallMu.Lock()
			shut, old := takeQtDLL()
			qtCallMu.Unlock()
			if shut != nil {
				_, _ = qtCallProc(shut)
			}
			if old != nil {
				_ = qtReleaseDLL(old)
			}
		},
		func() error {
			if sourceDir == "" || pluginDir == "" {
				return nil
			}
			return copyIfNewer(filepath.Join(sourceDir, "relai-qt.dll"), filepath.Join(pluginDir, "relai-qt.dll"))
		},
		loadQtModule,
	)
}

func loadQtModule() error {
	if pluginDir == "" {
		setQtActive(false)
		return errors.New("repertoire plugin inconnu")
	}
	dst := filepath.Join(pluginDir, "relai-qt.dll")
	dll, err := qtLoadDLL(dst)
	if err != nil {
		setQtActive(false)
		return err
	}
	procs := map[string]*syscall.Proc{}
	for _, name := range []string{
		"relaiqt_init", "relaiqt_shutdown", "relaiqt_set_state", "relaiqt_set_frame",
		"relaiqt_show_stream", "relaiqt_show_info", "relaiqt_open_options", "relaiqt_request_quit",
		"relaiqt_probe",
	} {
		if p, err := qtFindProc(dll, name); err == nil {
			procs[name] = p
		}
	}
	initProc := procs["relaiqt_init"]
	if initProc == nil {
		_ = qtReleaseDLL(dll)
		setQtActive(false)
		return errors.New("relaiqt_init introuvable")
	}
	cs, err := syscall.BytePtrFromString(appDataDir)
	if err != nil {
		_ = qtReleaseDLL(dll)
		setQtActive(false)
		return err
	}
	ts3VersionPtr, err := syscall.BytePtrFromString(ts3ClientVersionProvider())
	if err != nil {
		_ = qtReleaseDLL(dll)
		setQtActive(false)
		return err
	}
	r, callErr := qtCallProc(initProc, uintptr(unsafe.Pointer(cs)), uintptr(unsafe.Pointer(ts3VersionPtr))) //nolint:gosec // appel Win32 relaiqt_init verifie, chaines locales
	if logger != nil {
		logger.Info("module Qt charge", "path", dst, "rc", r, "err", callErr)
	}
	qtCallMu.Lock()
	qtMu.Lock()
	qtDLL = dll
	qtProcs = procs
	qtActive = r == 0
	qtMu.Unlock()
	qtCallMu.Unlock()
	if r != 0 {
		return fmt.Errorf("relaiqt_init a echoue (rc=%d)", r)
	}
	pushQtState()
	return nil
}

func qtProc(name string) *syscall.Proc {
	qtMu.Lock()
	defer qtMu.Unlock()
	if qtProcs == nil {
		return nil
	}
	return qtProcs[name]
}

func callQtNoArg(name string) {
	qtCallMu.RLock()
	defer qtCallMu.RUnlock()
	if p := qtProc(name); p != nil {
		_, _ = qtCallProc(p)
	}
}

func callQtString(name, arg string) {
	qtCallMu.RLock()
	defer qtCallMu.RUnlock()
	p := qtProc(name)
	if p == nil {
		return
	}
	cs, err := syscall.BytePtrFromString(arg)
	if err != nil {
		return
	}
	_, _ = qtCallProc(p, uintptr(unsafe.Pointer(cs))) //nolint:gosec // appel Win32 qtCallProc verifie, structure locale
}

func callQtJSONString(name, arg string) { callQtString(name, arg) }

func callQtFrame(w, h int, data uintptr) {
	qtCallMu.RLock()
	defer qtCallMu.RUnlock()
	p := qtProc("relaiqt_set_frame")
	if p == nil {
		return
	}
	_, _ = qtCallProc(p, uintptr(w), uintptr(h), data)
}

func shutdownQtModule() {
	qtLifecycleMu.Lock()
	defer qtLifecycleMu.Unlock()
	qtCallMu.Lock()
	shut, _ := takeQtDLL()
	setQtActive(false)
	qtCallMu.Unlock()
	if shut != nil {
		_, _ = qtCallProc(shut)
	}
	// Ne pas decharger relai-qt.dll ici : TS3 detruit encore des objets Qt
	// (polices, styles, widgets) apres ts3plugin_shutdown et leur code ou
	// leurs litteraux QStringLiteral vivent dans cette DLL. Le module n'est
	// decharge que lors d'un rechargement explicite (reloadQtModule).
}
