package streamspec

import (
	"math/rand"
	"strings"
	"testing"
)

func TestCanonicalLists(t *testing.T) {
	wantResolutions := []string{"360p", "480p", "720p", "1080p", "1440p", "2160p", "source"}
	if len(resolutionValues) != len(wantResolutions) {
		t.Fatalf("resolutions canoniques invalides: %v", resolutionValues)
	}
	for i, want := range wantResolutions {
		if resolutionValues[i] != want {
			t.Fatalf("resolutions canoniques = %v, attendu %v", resolutionValues, wantResolutions)
		}
	}
	if resolutionValues[2] != DefaultResolution || resolutionValues[6] != ResolutionSource {
		t.Fatalf("resolutions canoniques invalides: %v", resolutionValues)
	}
	if len(fpsValues) != 5 || fpsValues[0] != 15 || fpsValues[len(fpsValues)-1] != MaxFPS {
		t.Fatalf("FPS canoniques invalides: %v", fpsValues)
	}
	if len(codecValues) != 4 || codecValues[0] != DefaultVideoCodec {
		t.Fatalf("codecs canoniques invalides: %v", codecValues)
	}
	if len(audioBitrateValues) != 6 || audioBitrateValues[2] != DefaultAudioBitrateKbps {
		t.Fatalf("debits audio canoniques invalides: %v", audioBitrateValues)
	}
	if len(accessibilityValues) != 3 || accessibilityValues[0] != MinAccessibility ||
		accessibilityValues[2] != MaxAccessibility {
		t.Fatalf("accessibilite canonique invalide: %v", accessibilityValues)
	}
	if MinStreamBitrateBps != MinStreamBitrateKbps*1000 ||
		MaxStreamBitrateBps != MaxStreamBitrateKbps*1000 ||
		DefaultStreamBitrateBps != DefaultStreamBitrateKbps*1000 {
		t.Fatal("conversion kbps -> bps incoherente")
	}
}

func TestNormalizersApplyCanonicalDomains(t *testing.T) {
	if got := NormalizeStreamName("  Mon   flux \n test "); got != "Mon flux test" {
		t.Fatalf("nom = %q", got)
	}
	if got := NormalizeStreamName(" \t "); got != DefaultStreamName {
		t.Fatalf("nom vide = %q", got)
	}
	long := strings.Repeat("é", MaxStreamNameRunes+10)
	if got := NormalizeStreamName(long); len([]rune(got)) != MaxStreamNameRunes {
		t.Fatalf("nom long: %d runes", len([]rune(got)))
	}

	for in, want := range map[string]string{
		" H264 ": CodecH264, //nolint:gocritic // cle volontairement espacee "vp9": CodecVP9, "AV1": CodecAV1, "vp8": CodecVP8, "hevc": CodecVP8,
	} {
		if got := NormalizeVideoCodec(in); got != want {
			t.Errorf("NormalizeVideoCodec(%q)=%q, attendu %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"720p": "720p", "1080p": "1080p", "1440p": "1440p", "2160p": "2160p",
		"480p": "480p", "360p": "360p", "source": "source",
		"4k": DefaultResolution, "": DefaultResolution,
	} {
		if got := NormalizeResolutionChoice(in); got != want {
			t.Errorf("NormalizeResolutionChoice(%q)=%q, attendu %q", in, got, want)
		}
	}
	for _, tc := range []struct {
		in   string
		w, h int
		ok   bool
	}{
		{"720p", 1280, 720, true},
		{"1080", 1920, 1080, true},
		{"1440p", 2560, 1440, true},
		{" 2160 ", 3840, 2160, true},
		{"480p", 854, 480, true},
		{" 360 ", 640, 360, true},
		{"4k", 0, 0, false},
		{"", 0, 0, false},
	} {
		w, h, ok := ResolutionDimensions(tc.in)
		if ok != tc.ok || w != tc.w || h != tc.h {
			t.Errorf("ResolutionDimensions(%q) = %d,%d,%v, attendu %d,%d,%v", tc.in, w, h, ok, tc.w, tc.h, tc.ok)
		}
	}

	if NormalizeFPS(90) != 90 || NormalizeFPS(0) != DefaultFPS || NormalizeFPS(MaxFPS+1) != DefaultFPS {
		t.Fatal("NormalizeFPS hors domaine")
	}
	if NormalizeUpdateFPS(60) != 60 || NormalizeUpdateFPS(0) != 0 || NormalizeUpdateFPS(MaxFPS+1) != 0 {
		t.Fatal("NormalizeUpdateFPS hors domaine")
	}
	if NormalizeFPSChoice(45) != DefaultFPS || NormalizeFPSChoice(120) != 120 {
		t.Fatal("NormalizeFPSChoice hors domaine")
	}
	if NormalizeAudioBitrate(0) != DefaultAudioBitrateKbps || NormalizeAudioBitrate(96) != 96 {
		t.Fatal("NormalizeAudioBitrate hors domaine")
	}
	if NormalizeAudioBitrateChoice(99) != DefaultAudioBitrateKbps || NormalizeAudioBitrateChoice(192) != 192 {
		t.Fatal("NormalizeAudioBitrateChoice hors domaine")
	}
	if NormalizeAccessibility(0) != 1 || NormalizeAccessibility(3) != 3 || NormalizeAccessibility(9) != 1 {
		t.Fatal("NormalizeAccessibility hors domaine")
	}
	if NormalizeViewerLimit(-5) != 0 || NormalizeViewerLimit(7) != 7 || NormalizeViewerLimit(5000) != MaxViewerLimit {
		t.Fatal("NormalizeViewerLimit hors domaine")
	}
	if ClampVolume(-1) != 0 || ClampVolume(42) != 42 || ClampVolume(101) != MaxVolume {
		t.Fatal("ClampVolume hors domaine")
	}
	if NormalizeMasterVolume(0) != DefaultMasterVolume || NormalizeMasterVolume(65) != 65 ||
		NormalizeMasterVolume(150) != DefaultMasterVolume {
		t.Fatal("NormalizeMasterVolume hors domaine")
	}
	if NormalizeAudioMode("selected") != "selected" || NormalizeAudioMode("autre") != DefaultAudioMode {
		t.Fatal("NormalizeAudioMode hors domaine")
	}
	if NormalizeBitrate(0) != DefaultEngineBitrateBps || NormalizeBitrate(1_200_000) != 1_200_000 {
		t.Fatal("NormalizeBitrate hors domaine")
	}
	if NormalizePreferenceBitrate(-1) != DefaultStreamBitrateBps ||
		NormalizePreferenceBitrate(MinStreamBitrateBps-1) != MinStreamBitrateBps ||
		NormalizePreferenceBitrate(MaxStreamBitrateBps+1) != MaxStreamBitrateBps ||
		NormalizePreferenceBitrate(4_500_000) != 4_500_000 {
		t.Fatal("NormalizePreferenceBitrate hors domaine")
	}
}

// Property tests deterministes : les normaliseurs sont idempotents et restent
// dans leur domaine pour des entrees aleatoires.
func TestNormalizersAreIdempotentAndBounded(t *testing.T) {
	rng := rand.New(rand.NewSource(42)) //nolint:gosec // RNG deterministe de test, pas un usage cryptographique
	for range 1000 {
		name := strings.Repeat(" ", rng.Intn(3)) + strings.Repeat("x", rng.Intn(150))
		if got := NormalizeStreamName(name); len([]rune(got)) > MaxStreamNameRunes ||
			NormalizeStreamName(got) != got {
			t.Fatalf("nom non idempotent/borne: %q -> %q", name, got)
		}
		fps := rng.Intn(200) - 50
		if got := NormalizeFPS(fps); got < 1 || got > MaxFPS || NormalizeFPS(got) != got {
			t.Fatalf("FPS non borne: %d -> %d", fps, got)
		}
		if got := NormalizeFPSChoice(fps); NormalizeFPSChoice(got) != got {
			t.Fatalf("choix FPS non idempotent: %d -> %d", fps, got)
		}
		limit := rng.Intn(4000) - 1000
		if got := NormalizeViewerLimit(limit); got < 0 || got > MaxViewerLimit || NormalizeViewerLimit(got) != got {
			t.Fatalf("limite spectateurs non bornee: %d -> %d", limit, got)
		}
		vol := rng.Intn(300) - 50
		if got := ClampVolume(vol); got < 0 || got > MaxVolume || ClampVolume(got) != got {
			t.Fatalf("volume non borne: %d -> %d", vol, got)
		}
		if got := NormalizeMasterVolume(vol); got < 1 || got > MaxVolume || NormalizeMasterVolume(got) != got {
			t.Fatalf("volume maitre non borne: %d -> %d", vol, got)
		}
		bitrate := rng.Intn(30_000_000) - 1000
		if got := NormalizePreferenceBitrate(bitrate); got < MinStreamBitrateBps || got > MaxStreamBitrateBps ||
			NormalizePreferenceBitrate(got) != got {
			t.Fatalf("debit non borne: %d -> %d", bitrate, got)
		}
		for _, codec := range codecValues {
			maxFPS := MaxFPSForCodec(codec)
			if got := NormalizeFPSForCodec(fps, codec); got < 1 || got > maxFPS || NormalizeFPSForCodec(got, codec) != got {
				t.Fatalf("FPS codec %s non borne: %d -> %d", codec, fps, got)
			}
			if got := NormalizeFPSChoiceForCodec(fps, codec); got < 1 || got > maxFPS ||
				NormalizeFPSChoiceForCodec(got, codec) != got {
				t.Fatalf("choix FPS codec %s non idempotent: %d -> %d", codec, fps, got)
			}
		}
	}
}

func TestCodecFPSLimitsAndNormalizers(t *testing.T) {
	limits := CodecFPSLimits()
	if len(limits) != len(codecValues) {
		t.Fatalf("plafonds FPS = %d codecs, attendu %d", len(limits), len(codecValues))
	}
	for i, limit := range limits {
		if limit.Codec != codecValues[i] {
			t.Errorf("plafond[%d] = %q, attendu %q", i, limit.Codec, codecValues[i])
		}
		if limit.MaxFPS <= 0 || limit.MaxFPS > MaxFPS {
			t.Errorf("%s: plafond FPS=%d hors domaine", limit.Codec, limit.MaxFPS)
		}
		allowed := false
		for _, fps := range fpsValues {
			if fps == limit.MaxFPS {
				allowed = true
			}
		}
		if !allowed {
			t.Errorf("%s: plafond FPS=%d absent des choix UI", limit.Codec, limit.MaxFPS)
		}
		if got := MaxFPSForCodec(limit.Codec); got != limit.MaxFPS {
			t.Errorf("MaxFPSForCodec(%q)=%d, attendu %d", limit.Codec, got, limit.MaxFPS)
		}
	}
	if MaxFPSForCodec(" H264 ") != 60 || MaxFPSForCodec("inconnu") != MaxFPS {
		t.Fatal("MaxFPSForCodec normalisation codec")
	}
	for _, tc := range []struct {
		codec string
		fps   int
		want  int
	}{
		{CodecH264, 120, 60},
		{CodecH264, 90, 60},
		{CodecH264, 60, 60},
		{CodecH264, 15, 15},
		{CodecH264, MaxFPS + 1, DefaultFPS},
		{CodecAV1, 120, 120},
		{CodecAV1, MaxFPS + 1, DefaultFPS},
		{CodecVP9, 90, 90},
		{CodecVP8, 120, 120},
	} {
		if got := NormalizeFPSForCodec(tc.fps, tc.codec); got != tc.want {
			t.Errorf("NormalizeFPSForCodec(%d, %q)=%d, attendu %d", tc.fps, tc.codec, got, tc.want)
		}
	}
	for _, tc := range []struct {
		codec string
		fps   int
		want  int
	}{
		{CodecH264, 120, 60},
		{CodecH264, 90, 60},
		{CodecH264, 60, 60},
		{CodecH264, 45, DefaultFPS},
		{CodecAV1, 120, 120},
		{CodecAV1, 45, DefaultFPS},
		{CodecVP8, 0, DefaultFPS},
	} {
		if got := NormalizeFPSChoiceForCodec(tc.fps, tc.codec); got != tc.want {
			t.Errorf("NormalizeFPSChoiceForCodec(%d, %q)=%d, attendu %d", tc.fps, tc.codec, got, tc.want)
		}
	}
	for _, tc := range []struct {
		codec string
		fps   int
		want  int
	}{
		{CodecH264, 120, 60},
		{CodecH264, 90, 60},
		{CodecH264, 0, 0},
		{CodecH264, MaxFPS + 1, 0},
		{CodecAV1, 120, 120},
		{CodecVP9, 60, 60},
	} {
		if got := NormalizeUpdateFPSForCodec(tc.fps, tc.codec); got != tc.want {
			t.Errorf("NormalizeUpdateFPSForCodec(%d, %q)=%d, attendu %d", tc.fps, tc.codec, got, tc.want)
		}
	}
}
