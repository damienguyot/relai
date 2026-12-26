// Package streamspec est la source unique des valeurs et regles du domaine
// "options de publication d'un flux". Il est volontairement sans dependance
// interne pour etre partage par config, media et native sans cycle.
package streamspec

import "strings"

const (
	// DefaultStreamName est le nom affiche quand l'utilisateur n'en fournit pas.
	DefaultStreamName = "Partage d'ecran"
	// MaxStreamNameRunes borne le nom du flux.
	MaxStreamNameRunes = 80

	// DefaultResolution est la resolution par defaut du dialogue et des
	// derniers reglages persistes.
	DefaultResolution = "720p"
	// ResolutionSource demande de conserver la resolution de la source.
	ResolutionSource = "source"

	// Codec video par defaut et valeurs canoniques.
	CodecVP8  = "vp8"
	CodecVP9  = "vp9"
	CodecAV1  = "av1"
	CodecH264 = "h264"
	// DefaultVideoCodec est le codec propose par defaut.
	DefaultVideoCodec = CodecVP8

	// DefaultFPS est la cadence par defaut ; MaxFPS borne le moteur.
	DefaultFPS = 30
	MaxFPS     = 120
	// MaxFPSH264 plafonne H264 a 60 FPS : les cadences 90/120 ne sont pas
	// fiables avec le profil High 3.1 (640c1f) annonce aux clients.
	MaxFPSH264 = 60

	// DefaultAudioBitrateKbps est le debit audio Opus par defaut.
	DefaultAudioBitrateKbps = 128

	// MinAccessibility, MaxAccessibility et DefaultAccessibility definissent
	// le domaine de confidentialite (1 publique, 2 contacts, 3 prive).
	MinAccessibility     = 1
	MaxAccessibility     = 3
	DefaultAccessibility = 1

	// DefaultMasterVolume et MaxVolume bornent le volume de capture audio.
	DefaultMasterVolume = 100
	MaxVolume           = 100

	// DefaultAudioMode capture tous les sons systeme hors TeamSpeak.
	DefaultAudioMode = "all"

	// MaxViewerLimit borne la limite de spectateurs.
	MaxViewerLimit = 1000

	// Bornes et defaut du dialogue / des preferences pour le debit video.
	// DefaultEngineBitrateBps reste le defaut du moteur quand aucune valeur
	// n'est fournie (choix produit distinct du defaut UI).
	MinStreamBitrateKbps     = 500
	MaxStreamBitrateKbps     = 20000
	StreamBitrateStepKbps    = 250
	DefaultStreamBitrateKbps = 3000
	DefaultEngineBitrateBps  = 2_500_000

	// Valeurs derivees en bits/s.
	MinStreamBitrateBps     = MinStreamBitrateKbps * 1000
	MaxStreamBitrateBps     = MaxStreamBitrateKbps * 1000
	DefaultStreamBitrateBps = DefaultStreamBitrateKbps * 1000
)

// CodecFPSLimit associe un codec a sa cadence maximale sure.
type CodecFPSLimit struct {
	Codec  string
	MaxFPS int
}

// Listes canoniques ordonnees, verifiees par contrat contre qt/stream_options.h.
var (
	resolutionValues    = [...]string{"360p", "480p", "720p", "1080p", "1440p", "2160p", "source"}
	fpsValues           = [...]int{15, 30, 60, 90, 120}
	codecValues         = [...]string{CodecVP8, CodecVP9, CodecAV1, CodecH264}
	codecFPSLimits      = [...]CodecFPSLimit{{CodecVP8, MaxFPS}, {CodecVP9, MaxFPS}, {CodecAV1, MaxFPS}, {CodecH264, MaxFPSH264}}
	audioBitrateValues  = [...]int{64, 96, 128, 160, 192, 256}
	accessibilityValues = [...]int{MinAccessibility, 2, MaxAccessibility}
)

// ResolutionValues retourne les resolutions canoniques dans l'ordre des listes UI.
func ResolutionValues() []string { return resolutionValues[:] }

// FPSValues retourne les cadences proposees dans l'ordre des listes UI.
func FPSValues() []int { return fpsValues[:] }

// CodecFPSLimits retourne les plafonds de cadence dans l'ordre des codecs UI.
func CodecFPSLimits() []CodecFPSLimit { return codecFPSLimits[:] }

// MaxFPSForCodec retourne la cadence maximale sure pour un codec.
func MaxFPSForCodec(codec string) int {
	codec = NormalizeVideoCodec(codec)
	for _, limit := range codecFPSLimits {
		if limit.Codec == codec {
			return limit.MaxFPS
		}
	}
	return MaxFPS
}

// CodecValues retourne les codecs video canoniques dans l'ordre des listes UI.
func CodecValues() []string { return codecValues[:] }

// AudioBitrateValues retourne les debits audio proposes (kb/s).
func AudioBitrateValues() []int { return audioBitrateValues[:] }

// AccessibilityValues retourne les niveaux de confidentialite proposes.
func AccessibilityValues() []int { return accessibilityValues[:] }

// NormalizeStreamName replie les espaces, applique le nom par defaut et borne
// le nom a MaxStreamNameRunes.
func NormalizeStreamName(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return DefaultStreamName
	}
	if r := []rune(name); len(r) > MaxStreamNameRunes {
		name = string(r[:MaxStreamNameRunes])
	}
	return name
}

// NormalizeVideoCodec ramene un nom de codec vers le codec canonique ou VP8.
func NormalizeVideoCodec(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case CodecVP9:
		return CodecVP9
	case CodecAV1:
		return CodecAV1
	case CodecH264:
		return CodecH264
	default:
		return CodecVP8
	}
}

// NormalizeResolutionChoice borne une resolution persistee/UI sur la liste
// canonique, avec repli sur DefaultResolution.
func NormalizeResolutionChoice(res string) string {
	for _, allowed := range resolutionValues {
		if res == allowed {
			return res
		}
	}
	return DefaultResolution
}

// ResolutionDimensions retourne les dimensions cibles d'une resolution. Les
// alias "720"/"1080"/... restent acceptes pour les anciens reglages.
func ResolutionDimensions(res string) (int, int, bool) {
	switch strings.ToLower(strings.TrimSpace(res)) {
	case "720", "720p":
		return 1280, 720, true
	case "1080", "1080p":
		return 1920, 1080, true
	case "1440", "1440p":
		return 2560, 1440, true
	case "2160", "2160p":
		return 3840, 2160, true
	case "480", "480p":
		return 854, 480, true
	case "360", "360p":
		return 640, 360, true
	default:
		return 0, 0, false
	}
}

// NormalizeFPS borne la cadence du moteur sur 1..MaxFPS avec repli DefaultFPS.
func NormalizeFPS(fps int) int {
	if fps <= 0 || fps > MaxFPS {
		return DefaultFPS
	}
	return fps
}

// NormalizeFPSChoice borne une cadence persistee/UI sur les choix proposes.
func NormalizeFPSChoice(fps int) int {
	for _, allowed := range fpsValues {
		if fps == allowed {
			return fps
		}
	}
	return DefaultFPS
}

// NormalizeFPSForCodec borne la cadence du moteur sur 1..MaxFPSForCodec avec
// repli DefaultFPS hors domaine global et plafonnement au codec.
func NormalizeFPSForCodec(fps int, codec string) int {
	fps = NormalizeFPS(fps)
	if max := MaxFPSForCodec(codec); fps > max {
		return max
	}
	return fps
}

// NormalizeFPSChoiceForCodec borne un choix UI/persiste sur les cadences
// proposees puis sur le plafond du codec.
func NormalizeFPSChoiceForCodec(fps int, codec string) int {
	fps = NormalizeFPSChoice(fps)
	if max := MaxFPSForCodec(codec); fps > max {
		return max
	}
	return fps
}

// NormalizeUpdateFPS normalise le FPS d'une mise a jour : 0 signifie "inchange",
// une valeur hors domaine est ignoree.
func NormalizeUpdateFPS(fps int) int {
	if fps <= 0 || fps > MaxFPS {
		return 0
	}
	return fps
}

// NormalizeUpdateFPSForCodec applique NormalizeUpdateFPS puis plafonne la
// cadence au codec courant (0 reste "inchange").
func NormalizeUpdateFPSForCodec(fps int, codec string) int {
	fps = NormalizeUpdateFPS(fps)
	if fps == 0 {
		return 0
	}
	if max := MaxFPSForCodec(codec); fps > max {
		return max
	}
	return fps
}

// NormalizeAudioBitrate applique le defaut du moteur quand le debit est absent.
func NormalizeAudioBitrate(kbps int) int {
	if kbps <= 0 {
		return DefaultAudioBitrateKbps
	}
	return kbps
}

// NormalizeAudioBitrateChoice borne un debit audio persiste/UI sur les choix.
func NormalizeAudioBitrateChoice(kbps int) int {
	for _, allowed := range audioBitrateValues {
		if kbps == allowed {
			return kbps
		}
	}
	return DefaultAudioBitrateKbps
}

func NormalizeAccessibility(access int) int {
	if access < MinAccessibility || access > MaxAccessibility {
		return DefaultAccessibility
	}
	return access
}

// NormalizeViewerLimit borne la limite de spectateurs sur 0..MaxViewerLimit.
func NormalizeViewerLimit(limit int) int {
	if limit < 0 {
		return 0
	}
	if limit > MaxViewerLimit {
		return MaxViewerLimit
	}
	return limit
}

// ClampVolume borne un volume (application audio) sur 0..MaxVolume.
func ClampVolume(volume int) int {
	if volume < 0 {
		return 0
	}
	if volume > MaxVolume {
		return MaxVolume
	}
	return volume
}

// NormalizeMasterVolume applique le defaut si absent et borne sur 0..MaxVolume.
func NormalizeMasterVolume(volume int) int {
	if volume <= 0 || volume > MaxVolume {
		return DefaultMasterVolume
	}
	return volume
}

func NormalizeAudioMode(mode string) string {
	if mode == "selected" {
		return "selected"
	}
	return DefaultAudioMode
}

// NormalizeBitrate applique le defaut du moteur quand le debit est absent.
func NormalizeBitrate(bps int) int {
	if bps <= 0 {
		return DefaultEngineBitrateBps
	}
	return bps
}

// NormalizePreferenceBitrate borne le debit video persiste/UI sur les bornes
// du dialogue, avec repli sur DefaultStreamBitrateBps.
func NormalizePreferenceBitrate(bps int) int {
	if bps <= 0 {
		return DefaultStreamBitrateBps
	}
	if bps < MinStreamBitrateBps {
		return MinStreamBitrateBps
	}
	if bps > MaxStreamBitrateBps {
		return MaxStreamBitrateBps
	}
	return bps
}
