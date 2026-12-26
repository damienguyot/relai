package media

import (
	"strings"

	"relai/helper/internal/protocol"
	"relai/helper/internal/streamspec"
)

// Alias conserves pour les appelants media ; les valeurs canoniques vivent
// dans internal/streamspec.
const (
	DefaultStreamName       = streamspec.DefaultStreamName
	MaxStreamNameRunes      = streamspec.MaxStreamNameRunes
	DefaultVideoBitrate     = streamspec.DefaultEngineBitrateBps
	DefaultFPS              = streamspec.DefaultFPS
	MaxFPS                  = streamspec.MaxFPS
	MaxFPSH264              = streamspec.MaxFPSH264
	DefaultAudioBitrateKbps = streamspec.DefaultAudioBitrateKbps
	DefaultMasterVolume     = streamspec.DefaultMasterVolume
	DefaultAudioMode        = streamspec.DefaultAudioMode
)

// NormalizeStreamName replie les espaces, applique le nom par defaut et borne
// a 80 runes.
func NormalizeStreamName(name string) string {
	return streamspec.NormalizeStreamName(name)
}

// NormalizePublishOptions applique les regles canoniques de demarrage d'un
// partage. Unique source des valeurs par defaut cote media et native.
func NormalizePublishOptions(opts PublishOptions) PublishOptions {
	opts.Name = streamspec.NormalizeStreamName(opts.Name)
	opts.Bitrate = streamspec.NormalizeBitrate(opts.Bitrate)
	opts.VideoCodec = streamspec.NormalizeVideoCodec(opts.VideoCodec)
	opts.FPS = streamspec.NormalizeFPSForCodec(opts.FPS, opts.VideoCodec)
	opts.AudioBitrateKbps = streamspec.NormalizeAudioBitrate(opts.AudioBitrateKbps)
	opts.Accessibility = streamspec.NormalizeAccessibility(opts.Accessibility)
	opts.ViewerLimit = streamspec.NormalizeViewerLimit(opts.ViewerLimit)
	opts.MasterVolume = streamspec.NormalizeMasterVolume(opts.MasterVolume)
	opts.AudioMode = streamspec.NormalizeAudioMode(opts.AudioMode)
	for i := range opts.AudioApps {
		opts.AudioApps[i].Volume = streamspec.ClampVolume(opts.AudioApps[i].Volume)
	}
	return opts
}

// NormalizePublishUpdate applique les regles canoniques d'une mise a jour de
// partage. Le nom, l'accessibilite et la limite sont toujours ramenes a leur
// domaine valide ; Bitrate/FPS/Resolution a zero ou vide signifient "inchange".
func NormalizePublishUpdate(p protocol.UpdatePublishPayload) protocol.UpdatePublishPayload {
	p.Name = streamspec.NormalizeStreamName(p.Name)
	p.Accessibility = streamspec.NormalizeAccessibility(p.Accessibility)
	p.ViewerLimit = streamspec.NormalizeViewerLimit(p.ViewerLimit)
	if p.Bitrate < 0 {
		p.Bitrate = 0
	}
	p.FPS = streamspec.NormalizeUpdateFPS(p.FPS)
	p.Resolution = strings.TrimSpace(p.Resolution)
	return p
}

// NormalizePublishPayload normalise le payload envoye a la session native avec
// les memes regles que le moteur media.
func NormalizePublishPayload(p protocol.PublishPayload) protocol.PublishPayload {
	opts := NormalizePublishOptions(PublishOptions{
		Name:          p.Name,
		Bitrate:       p.Bitrate,
		Accessibility: p.Accessibility,
		ViewerLimit:   p.ViewerLimit,
	})
	p.Name = opts.Name
	p.Bitrate = opts.Bitrate
	p.Accessibility = opts.Accessibility
	p.ViewerLimit = opts.ViewerLimit
	return p
}
