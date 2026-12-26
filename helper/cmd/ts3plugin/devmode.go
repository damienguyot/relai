package main

import (
	"relai/helper/internal/appdirs"
)

// readDevDir lit le marqueur explicite dev_dir dans le dossier de donnees.
// Un fichier absent, vide ou reduit a des espaces desactive le mode dev.
func readDevDir(dataDir string) string {
	return readMarker(dataDir, markerDevDir)
}

// devModeEnabled indique si les outils de developpement (watch des marqueurs,
// hooks de test, actions de recharge) sont actifs : build tag relaidev ou
// marqueur dev_dir non vide. En production normale (sans tag ni dev_dir),
// tout l'outillage dev est inerte.
func devModeEnabled(dataDir string) bool {
	return devBuildEnabled || readDevDir(dataDir) != ""
}

// devModeForApp evalue le mode dev pour le dossier TS3Share courant, meme si
// appDataDir n'est pas encore initialise (ex: enregistrement des menus TS3).
func devModeForApp() bool {
	if devBuildEnabled {
		return true
	}
	dir := appDataDir
	if dir == "" {
		resolved, err := appdirs.ResolveDataDir()
		if err != nil {
			return false
		}
		dir = resolved
	}
	return readDevDir(dir) != ""
}

// devWatchEnabled n'autorise la boucle de surveillance des marqueurs dev que
// si le mode dev est actif et que le dossier plugin est connu.
func devWatchEnabled(dataDir, pluginDir string) bool {
	return pluginDir != "" && devModeEnabled(dataDir)
}
