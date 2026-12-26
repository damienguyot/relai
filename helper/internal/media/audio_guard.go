package media

import (
	"os"
	"strings"
)

// AudioOutputSilenced indique que les tests demandent de ne produire aucun son
// audible (les scripts de test positionnent RELAI_TEST_NO_AUDIO=1). La capture
// audio et les encodeurs ne sont pas concernes : seule la sortie vers les
// haut-parleurs est neutralisee.
func AudioOutputSilenced() bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv("RELAI_TEST_NO_AUDIO")))
	switch v {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
