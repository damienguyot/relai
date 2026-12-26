package main

// appDataDir est le dossier de donnees runtime du plugin (%APPDATA%\relai),
// initialise une fois par goTs3Init via initPluginRuntime, avant tout acces
// aux marqueurs, au chargement Qt ou aux hooks de developpement.
var appDataDir string

func initPluginRuntime(dataDir string) {
	appDataDir = dataDir
	debugEnabled = hasMarker(dataDir, markerDebug)
	verboseLogging.Store(debugEnabled)
}
