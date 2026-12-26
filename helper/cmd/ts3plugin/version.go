package main

import (
	"fmt"
	"strings"
)

const (
	// requiredTS3ClientVersion est la version stable supportee du client TS3.
	requiredTS3ClientVersion = "3.6.2 [Stable]"
	// stableTS3ClientLibVersion est la chaine exacte renvoyee par
	// getClientLibVersion pour le client TS3 3.6.2 stable (build 1695203293).
	stableTS3ClientLibVersion = "3.6.2 [Build: 1695203293]"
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
