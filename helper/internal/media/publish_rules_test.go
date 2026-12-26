package media

import (
	"strings"
	"testing"

	"relai/helper/internal/protocol"
	"relai/helper/internal/streamspec"
)

func TestNormalizeStreamName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", DefaultStreamName},
		{"   \t\n ", DefaultStreamName},
		{"  Mon   flux \n de test ", "Mon flux de test"},
		{"Sans changement", "Sans changement"},
	}
	for _, tc := range cases {
		if got := NormalizeStreamName(tc.in); got != tc.want {
			t.Errorf("NormalizeStreamName(%q) = %q, attendu %q", tc.in, got, tc.want)
		}
	}
	long := strings.Repeat("é", 100)
	if got := NormalizeStreamName(long); len([]rune(got)) != MaxStreamNameRunes {
		t.Errorf("nom long tronque a %d runes", len([]rune(got)))
	}
}

func TestNormalizePublishOptionsAppliesCanonicalDefaults(t *testing.T) {
	opts := NormalizePublishOptions(PublishOptions{
		Name:          "  Mon   flux  ",
		Accessibility: 9,
		ViewerLimit:   -3,
		MasterVolume:  150,
		AudioMode:     "inconnu",
		VideoCodec:    " H264 ",
		AudioApps: []PublishAudioApp{
			{PID: 1, Volume: -5},
			{PID: 2, Volume: 150},
		},
	})
	if opts.Name != "Mon flux" || opts.Bitrate != DefaultVideoBitrate || opts.FPS != DefaultFPS ||
		opts.AudioBitrateKbps != DefaultAudioBitrateKbps || opts.Accessibility != 1 ||
		opts.ViewerLimit != 0 || opts.MasterVolume != 100 || opts.AudioMode != DefaultAudioMode ||
		opts.VideoCodec != "h264" {
		t.Fatalf("options normalisees = %+v", opts)
	}
	if opts.AudioApps[0].Volume != 0 || opts.AudioApps[1].Volume != 100 {
		t.Fatalf("volumes applis = %+v", opts.AudioApps)
	}
	// Valeurs deja valides conservees.
	valid := NormalizePublishOptions(PublishOptions{
		Name: "Flux", Bitrate: 1_200_000, FPS: 60, AudioBitrateKbps: 96,
		Accessibility: 3, ViewerLimit: 5, MasterVolume: 70, AudioMode: "selected",
		VideoCodec: "vp9", AudioApps: []PublishAudioApp{{PID: 4, Volume: 30}},
	})
	if valid.Name != "Flux" || valid.Bitrate != 1_200_000 || valid.FPS != 60 ||
		valid.AudioBitrateKbps != 96 || valid.Accessibility != 3 || valid.ViewerLimit != 5 ||
		valid.MasterVolume != 70 || valid.AudioMode != "selected" || valid.VideoCodec != "vp9" ||
		valid.AudioApps[0].Volume != 30 {
		t.Fatalf("options valides modifiees = %+v", valid)
	}
}

func TestNormalizePublishUpdateAndPayload(t *testing.T) {
	upd := NormalizePublishUpdate(protocol.UpdatePublishPayload{
		Name: "  ", Accessibility: 9, ViewerLimit: -2, Bitrate: -5, FPS: 121, Resolution: " 720p ",
	})
	if upd.Name != DefaultStreamName || upd.Accessibility != 1 || upd.ViewerLimit != 0 ||
		upd.Bitrate != 0 || upd.FPS != 0 || upd.Resolution != "720p" {
		t.Fatalf("update normalisee = %+v", upd)
	}
	valid := NormalizePublishUpdate(protocol.UpdatePublishPayload{
		Name: "  Nouveau   nom ", Accessibility: 2, ViewerLimit: 4, Bitrate: 1200000,
		FPS: 60, Resolution: "1080p",
	})
	if valid.Name != "Nouveau nom" || valid.Accessibility != 2 || valid.ViewerLimit != 4 ||
		valid.Bitrate != 1200000 || valid.FPS != 60 || valid.Resolution != "1080p" {
		t.Fatalf("update valide modifiee = %+v", valid)
	}
	payload := NormalizePublishPayload(protocol.PublishPayload{
		Name: " ", Source: "screen", Bitrate: 0, Accessibility: 7, ViewerLimit: -1, Audio: true,
	})
	if payload.Name != DefaultStreamName || payload.Source != protocol.PublishSourceScreen ||
		payload.Bitrate != DefaultVideoBitrate || payload.Accessibility != 1 ||
		payload.ViewerLimit != 0 || !payload.Audio {
		t.Fatalf("payload normalise = %+v", payload)
	}
}

func TestNormalizePublishAccepts90And120FPS(t *testing.T) {
	for _, fps := range []int{90, 120} {
		opts := NormalizePublishOptions(PublishOptions{FPS: fps})
		if opts.FPS != fps {
			t.Errorf("NormalizePublishOptions FPS=%d -> %d", fps, opts.FPS)
		}
		upd := NormalizePublishUpdate(protocol.UpdatePublishPayload{FPS: fps})
		if upd.FPS != fps {
			t.Errorf("NormalizePublishUpdate FPS=%d -> %d", fps, upd.FPS)
		}
	}
	tooFast := NormalizePublishOptions(PublishOptions{FPS: MaxFPS + 1})
	if tooFast.FPS != DefaultFPS {
		t.Fatalf("FPS=%d doit retomber a %d, obtenu %d", MaxFPS+1, DefaultFPS, tooFast.FPS)
	}
	tooFastUpdate := NormalizePublishUpdate(protocol.UpdatePublishPayload{FPS: MaxFPS + 1})
	if tooFastUpdate.FPS != 0 {
		t.Fatalf("update FPS=%d doit etre ignoree, obtenu %d", MaxFPS+1, tooFastUpdate.FPS)
	}
}

func TestNormalizePublishClampsFPSForCodec(t *testing.T) {
	for _, fps := range []int{90, 120} {
		h264 := NormalizePublishOptions(PublishOptions{VideoCodec: "h264", FPS: fps})
		if h264.VideoCodec != streamspec.CodecH264 || h264.FPS != streamspec.MaxFPSH264 {
			t.Errorf("H264 FPS=%d -> codec=%q fps=%d, attendu %d", fps, h264.VideoCodec, h264.FPS, streamspec.MaxFPSH264)
		}
		av1 := NormalizePublishOptions(PublishOptions{VideoCodec: "av1", FPS: fps})
		if av1.FPS != fps {
			t.Errorf("AV1 FPS=%d -> %d", fps, av1.FPS)
		}
	}
	h264 := NormalizePublishOptions(PublishOptions{VideoCodec: " H264 ", FPS: 15})
	if h264.VideoCodec != "h264" || h264.FPS != 15 {
		t.Fatalf("H264 15 FPS modifie: %+v", h264)
	}
	if got := streamspec.NormalizeUpdateFPSForCodec(120, "h264"); got != streamspec.MaxFPSH264 {
		t.Fatalf("update H264 120 -> %d, attendu %d", got, streamspec.MaxFPSH264)
	}
}

func TestViewerLimitUsesCanonicalUpperBound(t *testing.T) {
	opts := NormalizePublishOptions(PublishOptions{ViewerLimit: 5000})
	if opts.ViewerLimit != streamspec.MaxViewerLimit {
		t.Fatalf("NormalizePublishOptions ViewerLimit=%d, attendu %d", opts.ViewerLimit, streamspec.MaxViewerLimit)
	}
	upd := NormalizePublishUpdate(protocol.UpdatePublishPayload{ViewerLimit: 5000})
	if upd.ViewerLimit != streamspec.MaxViewerLimit {
		t.Fatalf("NormalizePublishUpdate ViewerLimit=%d, attendu %d", upd.ViewerLimit, streamspec.MaxViewerLimit)
	}
}
