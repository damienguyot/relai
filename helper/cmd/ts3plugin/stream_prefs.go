package main

import (
	"relai/helper/internal/config"
	"relai/helper/internal/media"
	"relai/helper/internal/protocol"
)

func lastStreamFromPublishOptions(opts media.PublishOptions) config.LastStream {
	opts = media.NormalizePublishOptions(opts)
	ls := config.LastStream{
		Name:             opts.Name,
		Resolution:       opts.Resolution,
		FPS:              opts.FPS,
		VideoCodec:       opts.VideoCodec,
		Hardware:         opts.Hardware,
		Bitrate:          opts.Bitrate,
		AudioBitrateKbps: opts.AudioBitrateKbps,
		Accessibility:    opts.Accessibility,
		ViewerLimit:      opts.ViewerLimit,
		Audio:            opts.Audio,
		AudioMode:        opts.AudioMode,
		MasterVolume:     opts.MasterVolume,
		HideCursor:       opts.Source.HideCursor,
		Debug:            opts.Debug,
	}
	ls.Normalize()
	return ls
}

func applyStreamUpdateToLastStream(base *config.LastStream, c qtUpdateStreamCmd) config.LastStream {
	var ls config.LastStream
	if base != nil {
		ls = *base
	}
	p := media.NormalizePublishUpdate(protocol.UpdatePublishPayload{
		Name:          c.Name,
		Accessibility: c.Accessibility,
		ViewerLimit:   c.ViewerLimit,
		Bitrate:       c.Bitrate,
		FPS:           c.FPS,
		Resolution:    c.Resolution,
	})
	ls.Name = p.Name
	ls.Accessibility = p.Accessibility
	ls.ViewerLimit = p.ViewerLimit
	if p.Bitrate > 0 {
		ls.Bitrate = p.Bitrate
	}
	if p.FPS > 0 {
		ls.FPS = p.FPS
	}
	if p.Resolution != "" {
		ls.Resolution = p.Resolution
	}
	if c.Debug != nil {
		ls.Debug = *c.Debug
	}
	ls.Normalize()
	return ls
}

func (r *hostRouter) recordStreamStart(c qtShareCmd) media.PublishOptions {
	opts := media.NormalizePublishOptions(publishOptionsFromCmd(c))
	ls := lastStreamFromPublishOptions(opts)
	r.updatePreferences(func(p *config.Config) {
		p.LastStream = &ls
	})
	return opts
}

func (r *hostRouter) recordStreamUpdate(c qtUpdateStreamCmd) {
	r.updatePreferences(func(p *config.Config) {
		ls := applyStreamUpdateToLastStream(p.LastStream, c)
		p.LastStream = &ls
	})
}
