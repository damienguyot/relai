package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"context"
	"encoding/json"
	"runtime"
	"unsafe"

	"relai/helper/internal/config"
	"relai/helper/internal/desktop"
	"relai/helper/internal/media"
	"relai/helper/internal/native"
	"relai/helper/internal/protocol"
)

// qtHost implemente native.Notifier et pousse l'etat a l'onglet Qt.
type qtHost struct {
	router *hostRouter
}

func (q *qtHost) Notify()      { pushQtState() }
func (q *qtHost) NotifyFrame() { pushQtFrame() }

func stateFromSnapshot(s native.Snapshot, prefs config.Config, updateVersion ...string) qtState {
	streams := s.Streams
	if streams == nil {
		streams = []native.StreamItem{}
	}
	requests := s.Requests
	if requests == nil {
		requests = []native.RequestItem{}
	}
	viewers := s.PublishViewers
	if viewers == nil {
		viewers = []string{}
	}
	latest := ""
	if len(updateVersion) > 0 && prefs.ShowUpdateAlert {
		latest = updateVersion[0]
	}
	return qtState{
		Connected:            s.Connected,
		SelfClientID:         s.SelfClientID,
		Streams:              streams,
		Requests:             requests,
		LastStream:           prefs.LastStream,
		ViewingID:            s.ViewingID,
		ViewName:             s.ViewName,
		ViewStatus:           s.ViewStatus,
		PublishActive:        s.PublishActive,
		PublishPaused:        s.PublishPaused,
		PublishStartedAt:     s.PublishStartedAt,
		PublishStatus:        s.PublishStatus,
		PublishName:          s.PublishName,
		PublishAccessibility: s.PublishAccessibility,
		PublishViewerLimit:   s.PublishViewerLimit,
		PublishBitrate:       s.PublishBitrate,
		PublishFPS:           s.PublishFPS,
		PublishResolution:    s.PublishResolution,
		PublishCodec:         s.PublishCodec,
		PublishHardware:      s.PublishHardware,
		PublishAudio:         s.PublishAudio,
		PublishViewers:       viewers,
		PublishDebug:         s.PublishDebug,
		AudioMuted:           s.AudioMuted,
		ShareAudioDefault:    prefs.ShareAudio,
		ExcludeTeamSpeak:     prefs.ExcludeTeamSpeak,
		Volume:               prefs.Volume,
		Language:             config.NormalizeLanguage(prefs.Language),
		PlayStreamStartSound: prefs.PlayStreamStartSound,
		PlayStreamStopSound:  prefs.PlayStreamStopSound,
		StreamStartSoundFile: prefs.StreamStartSoundFile,
		StreamStopSoundFile:  prefs.StreamStopSoundFile,
		PluginVersion:        pluginVersion,
		ShowUpdateAlert:      prefs.ShowUpdateAlert,
		UpdateVersion:        latest,
	}
}

func pushQtState() {
	if router == nil {
		return
	}
	snap := router.Snapshot()
	st := stateFromSnapshot(snap, router.preferences(), router.updateVersionForState())
	st.SoundBank = streamSoundBankNames()
	b, err := json.Marshal(st)
	if err != nil {
		return
	}
	callQtString("relaiqt_set_state", string(b))
}

func pushQtFrame() {
	if router == nil {
		return
	}
	router.WithFrame(func(fr *media.Frame) {
		if !media.ValidFrame(fr) {
			return
		}
		callQtFrame(fr.W, fr.H, uintptr(unsafe.Pointer(&fr.Pix[0])))
		runtime.KeepAlive(fr)
	})
}

// listQtAudioApps est remplacable dans les tests pour eviter de lancer
// relai-audio.exe --list-apps.
var listQtAudioApps = func() []media.AudioAppInfo {
	return media.ListAudioApps(context.Background())
}

// listHardwareCodecs est remplacable dans les tests pour eviter de lancer
// ffmpeg -encoders et les sondes materielles.
var listHardwareCodecs = func() (map[string]string, bool) {
	ff := media.FFmpegToolPath()
	media.StartHardwareCodecCheck(ff)
	return media.HardwareCodecSnapshot(ff)
}

// listCameras est remplacable dans les tests pour eviter de lancer ffmpeg.
var listCameras = func() []string {
	return media.ListCameras(media.FFmpegToolPath())
}

func hardwareCodecsPayload() (map[string]string, bool) {
	support, pending := listHardwareCodecs()
	if support == nil {
		support = map[string]string{}
	}
	return support, pending
}

func listQtSources() string {
	support, pending := hardwareCodecsPayload()
	cameras := listCameras()
	if cameras == nil {
		cameras = []string{}
	}
	src := qtSources{
		Monitors:        desktop.MonitorSources(),
		Windows:         desktop.WindowTitles(),
		Cameras:         cameras,
		AudioApps:       []qtSourceApp{},
		HardwareCodecs:  support,
		HardwarePending: pending,
	}
	for _, app := range listQtAudioApps() {
		src.AudioApps = append(src.AudioApps, qtSourceApp{PID: app.PID, Name: app.Name})
	}
	b, err := json.Marshal(src)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func publishOptionsFromCmd(c qtShareCmd) media.PublishOptions {
	return media.PublishOptions{
		Name:             c.Name,
		Source:           desktop.EnrichCaptureSource(c.Source),
		Resolution:       c.Resolution,
		FPS:              c.FPS,
		VideoCodec:       c.VideoCodec,
		Hardware:         c.Hardware,
		Bitrate:          c.Bitrate,
		AudioBitrateKbps: c.AudioBitrateKbps,
		Accessibility:    c.Accessibility,
		ViewerLimit:      c.ViewerLimit,
		Audio:            c.Audio,
		AudioMode:        c.AudioMode,
		MasterVolume:     c.MasterVolume,
		AudioApps:        c.AudioApps,
		Debug:            c.Debug,
	}
}

// qtCommand traite une commande JSON envoyee par l'interface Qt.
func qtCommand(cmd, payload string) string {
	switch cmd {
	case qtCmdListSources:
		return listQtSources()
	case qtCmdHardwareCodecs:
		support, pending := hardwareCodecsPayload()
		b, err := json.Marshal(map[string]any{
			"hardwareCodecs":  support,
			"hardwarePending": pending,
		})
		if err != nil {
			return "{}"
		}
		return string(b)
	}
	if router == nil {
		if cmd == qtCmdVideoInfo || cmd == qtCmdStreamStats {
			return "{}"
		}
		return `{"error":"plugin non initialise"}`
	}
	switch cmd {
	case qtCmdVideoInfo:
		b, err := json.Marshal(router.VideoInfo())
		if err != nil {
			return "{}"
		}
		return string(b)
	case qtCmdStreamStats:
		b, err := json.Marshal(router.PublishStats())
		if err != nil {
			return "{}"
		}
		return string(b)
	case qtCmdWatch:
		var c qtIDCmd
		if json.Unmarshal([]byte(payload), &c) == nil && c.ID != "" {
			id := c.ID
			go router.OnWatch(id)
		}
	case qtCmdLeave:
		go router.OnLeave()
	case qtCmdSetSound:
		var c qtSoundCmd
		if json.Unmarshal([]byte(payload), &c) == nil {
			on := c.On
			go router.OnSetSound(on)
		}
	case qtCmdSetVolume:
		var c qtVolumeCmd
		if json.Unmarshal([]byte(payload), &c) == nil {
			router.setAudioVolume(c.Volume)
		}
	case qtCmdSetOptions:
		var c qtOptionsCmd
		if json.Unmarshal([]byte(payload), &c) == nil {
			router.setOptionsWithSound(c.ShareAudio, c.ExcludeTeamSpeak, c.PlayStreamStartSound, c.PlayStreamStopSound,
				c.StreamStartSoundFile, c.StreamStopSoundFile, c.Language, c.ShowUpdateAlert)
		}
	case qtCmdShare:
		var c qtShareCmd
		if json.Unmarshal([]byte(payload), &c) == nil {
			setStreamLogging(c.Debug)
			opts := router.recordStreamStart(c)
			go router.OnShare(opts)
		}
	case qtCmdStopShare:
		setStreamLogging(false)
		go router.OnStopShare()
	case qtCmdTogglePause:
		go router.OnTogglePause()
	case qtCmdUpdateStream:
		var c qtUpdateStreamCmd
		if json.Unmarshal([]byte(payload), &c) == nil {
			if c.Debug != nil {
				setStreamLogging(*c.Debug)
			}
			router.recordStreamUpdate(c)
			go router.OnUpdateStream(protocol.UpdatePublishPayload{
				Name:          c.Name,
				Accessibility: c.Accessibility,
				ViewerLimit:   c.ViewerLimit,
				Bitrate:       c.Bitrate,
				FPS:           c.FPS,
				Resolution:    c.Resolution,
				Debug:         c.Debug,
			})
		}
	case qtCmdAccept:
		var c qtIDCmd
		if json.Unmarshal([]byte(payload), &c) == nil && c.ID != "" {
			id := c.ID
			go router.OnAccept(id)
		}
	case qtCmdDeny:
		var c qtIDCmd
		if json.Unmarshal([]byte(payload), &c) == nil && c.ID != "" {
			id := c.ID
			go router.OnDeny(id)
		}
	default:
		return `{"error":"commande inconnue"}`
	}
	return "{}"
}

//export goTs3QtCommand
func goTs3QtCommand(cmd, payload *C.char) *C.char {
	c := ""
	p := ""
	if cmd != nil {
		c = C.GoString(cmd)
	}
	if payload != nil {
		p = C.GoString(payload)
	}
	return C.CString(qtCommand(c, p))
}

//export goTs3QtFree
func goTs3QtFree(p *C.char) {
	if p != nil {
		C.free(unsafe.Pointer(p))
	}
}

func openQtOptions() {
	if router == nil {
		return
	}
	prefs := router.preferences()
	b, _ := json.Marshal(map[string]any{
		qtKeyShareAudioDefault:    prefs.ShareAudio,
		qtKeyExcludeTeamSpeak:     prefs.ExcludeTeamSpeak,
		qtKeyPlayStreamStartSound: prefs.PlayStreamStartSound,
		qtKeyPlayStreamStopSound:  prefs.PlayStreamStopSound,
		qtKeyStreamStartSoundFile: prefs.StreamStartSoundFile,
		qtKeyStreamStopSoundFile:  prefs.StreamStopSoundFile,
		qtKeyLanguage:             config.NormalizeLanguage(prefs.Language),
		qtKeySoundBank:            streamSoundBankNames(),
		qtKeyShowUpdateAlert:      prefs.ShowUpdateAlert,
	})
	callQtJSONString("relaiqt_open_options", string(b))
}

var _ native.Notifier = (*qtHost)(nil)
