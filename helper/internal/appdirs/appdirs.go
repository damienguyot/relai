// Package appdirs est l'unique proprietaire des noms de dossiers utilisateur
// Relai et de leur resolution (%APPDATA%\relai sous Windows), y compris la
// migration des donnees des anciens dossiers.
package appdirs

import (
	"os"
	"path/filepath"
)

const (
	// DataDirName est le dossier de donnees utilisateur du projet Relai.
	DataDirName = "relai"
	// LegacyDataDirName est le precedent dossier ts3-screenshare, migre une
	// fois vers DataDirName sans etre supprime.
	LegacyDataDirName = "ts3-screenshare"
	// OlderLegacyDataDirName est l'ancien dossier TS6Share, migre apres
	// LegacyDataDirName si les fichiers manquent toujours.
	OlderLegacyDataDirName = "TS6Share"
	// LegacySubdirName est l'ancien nom court utilise sous un dossier d'outils.
	LegacySubdirName = "ts6share"
	maxMigratedBytes = 1 << 20
)

// LegacyDataDirNames retourne les anciens dossiers par ordre de priorite.
func LegacyDataDirNames() []string {
	return []string{LegacyDataDirName, OlderLegacyDataDirName}
}

// DataDir retourne le dossier de donnees courant sans creer ni migrer de
// fichiers. Une chaine vide est retournee si le dossier utilisateur est
// indisponible.
func DataDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, DataDirName)
}

// LegacyDataDirs retourne les chemins des anciens dossiers de donnees, dans
// l'ordre de priorite de migration. Nil si le dossier utilisateur est
// indisponible.
func LegacyDataDirs() []string {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil
	}
	names := LegacyDataDirNames()
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, filepath.Join(base, name))
	}
	return out
}

// ResolveDataDir retourne le dossier de donnees utilisateur
// (%APPDATA%\relai sous Windows). Les fichiers de configuration et marqueurs
// (<= 1 Mio) des anciens %APPDATA%\ts3-screenshare puis %APPDATA%\TS6Share
// absents du nouveau dossier y sont copies sans ecraser l'existant ni
// supprimer les anciens dossiers. Si le nouveau dossier n'a pas pu etre cree,
// le premier ancien dossier existant est reutilise pour ne pas perdre la
// configuration.
func ResolveDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return resolveDataDirIn(base), nil
}

func resolveDataDirIn(base string) string {
	dir := filepath.Join(base, DataDirName)
	fallback := ""
	for _, name := range LegacyDataDirNames() {
		legacy := filepath.Join(base, name)
		st, lerr := os.Stat(legacy)
		if lerr != nil || !st.IsDir() {
			continue
		}
		if cerr := copyLegacyFiles(legacy, dir); cerr != nil {
			if _, derr := os.Stat(dir); derr != nil && fallback == "" {
				fallback = legacy
			}
		}
	}
	if fallback != "" {
		return fallback
	}
	return dir
}

func copyLegacyFiles(src, dst string) error {
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxMigratedBytes {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, e.Name())) //nolint:gosec // fichier de migration lu depuis le dossier de donnees Relai
		if err != nil {
			return err
		}
		dstPath := filepath.Join(dst, e.Name())
		if _, err := os.Stat(dstPath); err == nil {
			continue
		}
		perm := info.Mode().Perm() | 0o600
		if err := os.WriteFile(dstPath, data, perm); err != nil { //nolint:gosec // cible de migration dans le dossier de donnees Relai
			return err
		}
	}
	return nil
}
