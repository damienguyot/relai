package main

import (
	"errors"
	"os"
	"path/filepath"

	"relai/helper/internal/appdirs"
)

// appDataDir est le dossier de donnees runtime du plugin (%APPDATA%\relai),
// initialise une fois par goTs3Init via initPluginRuntime, avant tout acces
// aux marqueurs, au chargement Qt ou aux hooks de developpement.
var appDataDir string

func initPluginRuntime(dataDir string) {
	appDataDir = dataDir
	debugEnabled = hasMarker(dataDir, markerDebug)
	verboseLogging.Store(debugEnabled)
}

// resolvePluginDataDir retourne le dossier de donnees du plugin. En usage
// normal c'est %APPDATA%\relai. Pour les tests E2E TS3, un fichier
// test_data_dir place a cote de relai.dll permet de rediriger les donnees
// lorsque le client officiel est lance via ShellExecute sans heriter des
// variables d'environnement du test.
func resolvePluginDataDir(pluginDir string) (string, error) {
	if pluginDir != "" {
		if override := readMarker(pluginDir, markerTestDataDir); override != "" {
			if !filepath.IsAbs(override) {
				return "", errors.New("test_data_dir doit etre un chemin absolu")
			}
			return filepath.Clean(override), nil
		}
	}
	return appdirs.ResolveDataDir()
}

// ensurePluginDataDir cree le dossier de donnees et echoue si le chemin est
// inutilisable (fichier existant, droits insuffisants).
func ensurePluginDataDir(pluginDir string) (string, error) {
	dataDir, err := resolvePluginDataDir(pluginDir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return "", err
	}
	return dataDir, nil
}
