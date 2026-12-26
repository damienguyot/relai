package config

import "strings"

// DefaultLanguage suit le pack de langue detecte dans TeamSpeak.
const DefaultLanguage = "auto"

// NormalizeLanguage ramene une preference de langue vers "auto" ou un code
// primaire en minuscules ("fr", "en", ...). Toute valeur invalide retombe sur
// "auto" (resolution cote Qt : pack TeamSpeak existant, sinon "en").
func NormalizeLanguage(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "", "auto", "system", "system default", "automatic", "default":
		return DefaultLanguage
	}
	if i := strings.IndexAny(v, "-_"); i > 0 {
		v = v[:i]
	}
	if len(v) < 2 || len(v) > 3 {
		return DefaultLanguage
	}
	for i := range len(v) {
		if v[i] < 'a' || v[i] > 'z' {
			return DefaultLanguage
		}
	}
	return v
}
