package main

import (
	"fmt"
	"strings"
)

const (
	// pluginVersion est la version publiee du plugin Relai (tag vX.Y.Z-tsA.B.C).
	pluginVersion = "1.1.0"
	// requiredTS3Version est la version stable supportee du client TS3.
	requiredTS3Version = "3.6.2"
	// requiredTS3ClientVersion est la version stable supportee du client TS3.
	requiredTS3ClientVersion = requiredTS3Version + " [Stable]"
	// stableTS3ClientLibVersion est la chaine exacte renvoyee par
	// getClientLibVersion pour le client TS3 3.6.2 stable (build 1695203293).
	stableTS3ClientLibVersion = requiredTS3Version + " [Build: 1695203293]"
)

// ts3ClientVersionProvider est injecte par les tests ; en production il lit
// getClientLibVersion via le shim C.
var ts3ClientVersionProvider = readTS3ClientLibVersion

// validateTS3ClientVersion n'accepte que le client TS3 3.6.2 stable : la
// version lisible demandee ou la chaine API avec son build stable.
func validateTS3ClientVersion(version string) error {
	v := strings.TrimSpace(version)
	if v == requiredTS3ClientVersion || v == stableTS3ClientLibVersion {
		return nil
	}
	if v == "" {
		return fmt.Errorf("version du client TS3 introuvable (requise: %s)", requiredTS3ClientVersion)
	}
	return fmt.Errorf("version du client TS3 non supportee: %q (requise: %s)", v, requiredTS3ClientVersion)
}

func checkTS3ClientVersion() error {
	return validateTS3ClientVersion(ts3ClientVersionProvider())
}
