package main

import (
	"fmt"
	"strings"
)

const (
	// pluginVersion est la version publiee du plugin Relai (tag vX.Y.Z-tsA.B.C).
	pluginVersion = "1.2.1"
	// requiredTS3Version est la version stable du client TS3 utilisee pour les
	// tags de release ; la table de compatibilite C reste la source des
	// versions et RVA supportees.
	requiredTS3Version = "3.6.2"
)

// ts3ClientVersionProvider est injecte par les tests ; en production il lit
// getClientLibVersion via le shim C.
var ts3ClientVersionProvider = readTS3ClientLibVersion

// validateTS3ClientVersion n'accepte que les versions presentes dans la table
// de compatibilite TS3 (actuellement TS3 3.6.2, libelle stable ou build).
func validateTS3ClientVersion(version string) error {
	v := strings.TrimSpace(version)
	if ts3CompatSupportsVersion(v) {
		return nil
	}
	required := ts3CompatRequiredLabel()
	if v == "" {
		return fmt.Errorf("version du client TS3 introuvable (requise: %s)", required)
	}
	return fmt.Errorf("version du client TS3 non supportee: %q (requise: %s)", v, required)
}

func checkTS3ClientVersion() error {
	return validateTS3ClientVersion(ts3ClientVersionProvider())
}
