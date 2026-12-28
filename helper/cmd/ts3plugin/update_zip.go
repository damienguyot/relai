package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type updateZipLimits struct {
	maxEntries    int
	maxFileBytes  int64
	maxTotalBytes int64
}

var defaultUpdateZipLimits = updateZipLimits{
	maxEntries:    128,
	maxFileBytes:  128 * 1024 * 1024,
	maxTotalBytes: 256 * 1024 * 1024,
}

var updateRequiredFiles = []string{
	"relai.dll",
	"relai-qt.dll",
	"relai/relai-audio.exe",
	"relai/ffmpeg.exe",
	"relai/relai-video.dll",
}

func extractUpdateZip(zipPath, destRoot string, limits updateZipLimits) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer func() { _ = zr.Close() }()
	if len(zr.File) == 0 || len(zr.File) > limits.maxEntries {
		return errors.New("archive de mise a jour invalide")
	}
	var total int64
	for _, entry := range zr.File {
		target, err := safeZipTarget(destRoot, entry.Name)
		if err != nil {
			return err
		}
		if strings.HasSuffix(entry.Name, "/") || strings.HasSuffix(entry.Name, "\\") || entry.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
			continue
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("lien symbolique refuse dans l'archive : %s", entry.Name)
		}
		if entry.UncompressedSize64 > uint64(limits.maxFileBytes) { //nolint:gosec // maxFileBytes positif (limites fixes), conversion sans perte
			return fmt.Errorf("fichier trop volumineux dans l'archive : %s", entry.Name)
		}
		total += int64(entry.UncompressedSize64) //nolint:gosec // taille deja bornee par maxFileBytes avant conversion
		if total > limits.maxTotalBytes {
			return errors.New("archive de mise a jour decompressee trop volumineuse")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := extractZipEntry(entry, target, limits.maxFileBytes); err != nil {
			return err
		}
	}
	return nil
}

func extractZipEntry(entry *zip.File, target string, maxBytes int64) error {
	rc, err := entry.Open()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // cible assainie par safeZipTarget dans le dossier de mise a jour
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(out, io.LimitReader(rc, maxBytes+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(target)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(target)
		return closeErr
	}
	if written > maxBytes {
		_ = os.Remove(target)
		return fmt.Errorf("fichier trop volumineux dans l'archive : %s", entry.Name)
	}
	return nil
}

func normalizeZipEntryName(name string) (string, error) {
	if name == "" || strings.ContainsRune(name, '\x00') {
		return "", fmt.Errorf("nom d'entree zip refuse : %q", name)
	}
	// Certains outils Windows (Compress-Archive, archives manuelles) separent
	// les segments par un antislash : on normalise avant de valider.
	normalized := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(normalized, "/") || strings.Contains(normalized, ":") {
		return "", fmt.Errorf("chemin zip absolu refuse : %q", name)
	}
	for _, part := range strings.Split(normalized, "/") {
		if part == ".." {
			return "", fmt.Errorf("chemin zip hors dossier refuse : %q", name)
		}
	}
	clean := path.Clean(normalized)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("chemin zip hors dossier refuse : %q", name)
	}
	return clean, nil
}

func safeZipTarget(root, name string) (string, error) {
	clean, err := normalizeZipEntryName(name)
	if err != nil {
		return "", err
	}
	target := filepath.Join(root, filepath.FromSlash(clean))
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("chemin zip hors dossier refuse : %q", name)
	}
	return target, nil
}

func validateUpdateStage(stage string) error {
	for _, rel := range updateRequiredFiles {
		p := filepath.Join(stage, filepath.FromSlash(rel))
		info, err := os.Stat(p)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("fichier manquant dans la mise a jour : %s", rel)
		}
	}
	return nil
}
