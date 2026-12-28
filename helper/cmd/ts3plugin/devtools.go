package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var (
	reloadQtModuleFn  = reloadQtModule
	triggerQtReloadFn = triggerQtReload
	startFullUpdateFn = startFullUpdate
	commandStarter    = func(cmd *exec.Cmd) error { return cmd.Start() }
	requestTS3QuitFn  = requestTS3Quit
	fullUpdateDelay   = 300 * time.Millisecond
	devWatchInterval  = 800 * time.Millisecond
	forceExitFn       = os.Exit
)

// Outillage de developpement (marqueurs dans %APPDATA%\relai) :
// dev_dir + dev_qt_reload -> copie la DLL Qt et recharge le module a chaud ;
// dev_dir + dev_update -> script cache qui attend TS3, copie les DLL et relance.
// Aucune action en usage normal sans ces marqueurs.

func devDir() string {
	return readDevDir(appDataDir)
}

func triggerQtReload() {
	if !devModeEnabled(appDataDir) {
		return
	}
	go func() {
		if err := reloadQtModuleFn(readDevDir(appDataDir)); err != nil {
			if logger != nil {
				logger.Warn("rechargement Qt", "err", err)
			}
		}
	}()
}

func fullUpdateScript(src string) string {
	script := `param([int]$WaitPid,[string]$Src,[string]$Dst,[string]$Exe)
$deadline = (Get-Date).AddSeconds(30)
while ((Get-Process -Id $WaitPid -ErrorAction SilentlyContinue) -and ((Get-Date) -lt $deadline)) {
    Start-Sleep -Milliseconds 150
}
Start-Sleep -Milliseconds 500
for ($i = 0; $i -lt 30; $i++) {
    try {
        Copy-Item -LiteralPath (Join-Path $Src 'relai.dll') -Destination (Join-Path $Dst 'relai.dll') -Force -ErrorAction Stop
        Copy-Item -LiteralPath (Join-Path $Src 'relai-qt.dll') -Destination (Join-Path $Dst 'relai-qt.dll') -Force -ErrorAction Stop
        $audioSrc = Join-Path $Src 'relai-audio.exe'
        if (Test-Path -LiteralPath $audioSrc) {
            $audioDst = Join-Path (Join-Path $Dst 'relai') 'relai-audio.exe'
            New-Item -ItemType Directory -Force -Path (Split-Path -Parent $audioDst) | Out-Null
            Copy-Item -LiteralPath $audioSrc -Destination $audioDst -Force -ErrorAction Stop
        }
        $soundSourceDir = Join-Path $Src 'relai'
        if (Test-Path -LiteralPath $soundSourceDir) {
            $soundDestDir = Join-Path $Dst 'relai'
            New-Item -ItemType Directory -Force -Path $soundDestDir | Out-Null
            foreach ($soundFile in (Get-ChildItem -LiteralPath $soundSourceDir -Filter '*.mp3' -File)) {
                Copy-Item -LiteralPath $soundFile.FullName -Destination (Join-Path $soundDestDir $soundFile.Name) -Force -ErrorAction Stop
            }
            foreach ($toolName in @('ffmpeg.exe', 'relai-video.dll')) {
                $toolSrc = Join-Path $soundSourceDir $toolName
                if (Test-Path -LiteralPath $toolSrc) {
                    Copy-Item -LiteralPath $toolSrc -Destination (Join-Path $soundDestDir $toolName) -Force -ErrorAction Stop
                }
            }
        }
        Remove-Item -LiteralPath (Join-Path $Dst 'ts3-screenshare.dll') -Force -ErrorAction SilentlyContinue
        Remove-Item -LiteralPath (Join-Path $Dst 'ts3-screenshare-qt.dll') -Force -ErrorAction SilentlyContinue
        Remove-Item -LiteralPath (Join-Path $Dst 'ts3-screenshare') -Recurse -Force -ErrorAction SilentlyContinue
        Remove-Item -LiteralPath (Join-Path $Dst 'ts6share.dll') -Force -ErrorAction SilentlyContinue
        Remove-Item -LiteralPath (Join-Path $Dst 'ts6qt.dll') -Force -ErrorAction SilentlyContinue
        break
    } catch {
        Start-Sleep -Milliseconds 300
    }
}
Start-Process -FilePath $Exe -WorkingDirectory (Split-Path -Parent $Exe)
`
	if _, err := os.Stat(filepath.Join(src, "relai.dll")); err != nil {
		script = strings.Replace(script, "Copy-Item -LiteralPath (Join-Path $Src 'relai.dll') -Destination (Join-Path $Dst 'relai.dll') -Force -ErrorAction Stop\n", "", 1)
	}
	return script
}

func startFullUpdate() {
	if !devModeEnabled(appDataDir) {
		return
	}
	dev := devDir()
	if dev == "" {
		if logger != nil {
			logger.Warn("mise a jour refusee : dev_dir absent")
		}
		return
	}
	if appDataDir == "" || pluginDir == "" {
		return
	}
	exe, err := os.Executable()
	if err != nil || exe == "" {
		exe = `C:\Program Files\TeamSpeak 3 Client\ts3client_win64.exe`
	}
	scriptPath := filepath.Join(appDataDir, "update_apply.ps1")
	if err := os.WriteFile(scriptPath, []byte(fullUpdateScript(dev)), 0o600); err != nil {
		if logger != nil {
			logger.Warn("script mise a jour", "err", err)
		}
		return
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-File", scriptPath, //nolint:gosec // script PowerShell local du plugin, arguments maitrises
		strconv.Itoa(os.Getpid()), dev, pluginDir, exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	if err := commandStarter(cmd); err != nil {
		if logger != nil {
			logger.Warn("lancement mise a jour", "err", err)
		}
		return
	}
	if logger != nil {
		logger.Info("mise a jour lancee, redemarrage TS3", "pid", os.Getpid(), "src", dev, "dst", pluginDir, "exe", exe)
	}
	time.Sleep(fullUpdateDelay)
	requestTS3QuitFn()
}

func devWatchTick() {
	if hasMarker(appDataDir, markerDevQtReload) {
		_ = os.Remove(markerPath(appDataDir, markerDevQtReload))
		if logger != nil {
			logger.Info("rechargement Qt demande par marqueur")
		}
		triggerQtReloadFn()
	}
	if hasMarker(appDataDir, markerDevUpdate) {
		_ = os.Remove(markerPath(appDataDir, markerDevUpdate))
		if logger != nil {
			logger.Info("mise a jour plugin demandee par marqueur")
		}
		startFullUpdateFn()
	}
	if hasMarker(appDataDir, markerTestQuit) {
		_ = os.Remove(markerPath(appDataDir, markerTestQuit))
		if logger != nil {
			logger.Info("arret TS3 demande par marqueur")
		}
		requestTS3QuitFn()
	}
	if hasMarker(appDataDir, markerTestForceExit) {
		_ = os.Remove(markerPath(appDataDir, markerTestForceExit))
		if logger != nil {
			logger.Warn("arret force TS3 demande par marqueur")
		}
		forceExitFn(0)
	}
	if hasMarker(appDataDir, markerTestUpdateCheck) {
		_ = os.Remove(markerPath(appDataDir, markerTestUpdateCheck))
		if logger != nil {
			logger.Info("verification mise a jour demandee par marqueur")
		}
		manualUpdateCheckFn()
	}
}

func devWatchLoop(stop <-chan struct{}) {
	if appDataDir == "" || !devModeEnabled(appDataDir) {
		return
	}
	ticker := time.NewTicker(devWatchInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			devWatchTick()
		}
	}
}
