package streamspec

import (
	"reflect"
	"testing"
)

func TestCanonicalListAccessors(t *testing.T) {
	if got, want := ResolutionValues(), []string{"360p", "480p", "720p", "1080p", "1440p", "2160p", "source"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ResolutionValues = %v, want %v", got, want)
	}
	if got, want := FPSValues(), []int{15, 30, 60, 90, 120}; !reflect.DeepEqual(got, want) {
		t.Fatalf("FPSValues = %v, want %v", got, want)
	}
	if got, want := CodecValues(), []string{"vp8", "vp9", "av1", "h264"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("CodecValues = %v, want %v", got, want)
	}
	if got, want := AudioBitrateValues(), []int{64, 96, 128, 160, 192, 256}; !reflect.DeepEqual(got, want) {
		t.Fatalf("AudioBitrateValues = %v, want %v", got, want)
	}
	if got, want := AccessibilityValues(), []int{1, 2, 3}; !reflect.DeepEqual(got, want) {
		t.Fatalf("AccessibilityValues = %v, want %v", got, want)
	}
	limits := CodecFPSLimits()
	if len(limits) != len(CodecValues()) {
		t.Fatalf("CodecFPSLimits = %d entrees, attendu %d", len(limits), len(CodecValues()))
	}
	for _, limit := range limits {
		if limit.Codec == CodecH264 {
			if limit.MaxFPS != MaxFPSH264 || MaxFPSForCodec("h264") != MaxFPSH264 {
				t.Fatalf("plafond H264 = %d/%d, attendu %d", limit.MaxFPS, MaxFPSForCodec("h264"), MaxFPSH264)
			}
			continue
		}
		if limit.MaxFPS != MaxFPS || MaxFPSForCodec(limit.Codec) != MaxFPS {
			t.Fatalf("plafond %s = %d/%d, attendu %d", limit.Codec, limit.MaxFPS, MaxFPSForCodec(limit.Codec), MaxFPS)
		}
	}
}
