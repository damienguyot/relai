package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func fetchReleaseChecksum(ctx context.Context, tag releaseTag) (string, error) {
	body, err := fetchGitHubBytes(ctx, releaseAssetURL(tag, "relai.zip.sha256"), maxUpdateChecksumBytes)
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(body))
	if len(fields) == 0 || len(fields[0]) != sha256.Size*2 {
		return "", errors.New("checksum SHA256 invalide")
	}
	if _, err := hex.DecodeString(fields[0]); err != nil {
		return "", errors.New("checksum SHA256 invalide")
	}
	return strings.ToLower(fields[0]), nil
}

func downloadUpdateZip(ctx context.Context, tag releaseTag, dir string) (string, error) {
	expected, err := fetchReleaseChecksum(ctx, tag)
	if err != nil {
		return "", err
	}
	resp, err := requestGitHub(ctx, releaseAssetURL(tag, "relai.zip"))
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	f, err := os.CreateTemp(dir, "relai-update-*.zip")
	if err != nil {
		return "", err
	}
	path := f.Name()
	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(path)
	}
	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(f, hasher), io.LimitReader(resp.Body, maxUpdateZipBytes+1))
	if copyErr != nil {
		cleanup()
		return "", copyErr
	}
	if written > maxUpdateZipBytes {
		cleanup()
		return "", errors.New("archive de mise a jour trop volumineuse")
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	actual := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(actual, expected) {
		_ = os.Remove(path)
		return "", errors.New("checksum SHA256 de l'archive incorrect")
	}
	return path, nil
}

func applyReleaseUpdate(ctx context.Context, tag releaseTag) error {
	current, ok := parseVersionNumber(pluginVersion)
	if !ok {
		return errors.New("version locale du plugin invalide")
	}
	localTS, ok := parseVersionNumber(requiredTS3Version)
	if !ok {
		return errors.New("version TS3 locale invalide")
	}
	if !tag.plugin.greater(current) || !tag.ts.equal(localTS) {
		return errors.New("mise a jour incompatible ou deja installee")
	}
	if appDataDir == "" || pluginDir == "" {
		return errors.New("repertoires plugin ou donnees inconnus")
	}
	zipPath, err := downloadUpdateZip(ctx, tag, appDataDir)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(zipPath) }()
	stage, err := os.MkdirTemp(appDataDir, "update-stage-")
	if err != nil {
		return err
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stage)
		}
	}()
	if err := extractUpdateZip(zipPath, stage, defaultUpdateZipLimits); err != nil {
		return err
	}
	if err := validateUpdateStage(stage); err != nil {
		return err
	}
	if err := launchUpdateInstaller(stage); err != nil {
		return err
	}
	cleanupStage = false
	return nil
}

func launchUpdateInstaller(stage string) error {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		exe = `C:\Program Files\TeamSpeak 3 Client\ts3client_win64.exe`
	}
	if appDataDir != "" && devModeEnabled(appDataDir) && hasMarker(appDataDir, markerTestUpdateNoRelaunch) {
		// Les tests E2E verifient la copie du package par le script sans
		// relancer un vrai client TS3 hors du profil isole.
		exe = filepath.Join(appDataDir, "relai-e2e-relaunch-disabled")
	}
	scriptPath := filepath.Join(appDataDir, "install_update.ps1")
	if err := os.WriteFile(scriptPath, []byte(updateInstallScript), 0o600); err != nil {
		return err
	}
	logPath := filepath.Join(appDataDir, "update.log")
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", //nolint:gosec // script PowerShell local de mise a jour, arguments maitrises
		"-File", scriptPath, strconv.Itoa(os.Getpid()), stage, pluginDir, exe, logPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	if err := commandStarter(cmd); err != nil {
		return fmt.Errorf("lancement de l'installation : %w", err)
	}
	if logger != nil {
		logger.Info("mise a jour Relai preparee, redemarrage TS3", "stage", stage, "pluginDir", pluginDir)
	}
	if fullUpdateDelay > 0 {
		time.Sleep(fullUpdateDelay)
	}
	requestTS3QuitFn()
	return nil
}
