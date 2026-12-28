// Code genere par helper/cmd/qt-contract-gen depuis docs/contracts/qt-bridge.json.
// Ne pas editer manuellement : lancer scripts\relai.bat contracts.

package main

import (
	"relai/helper/internal/config"
	"relai/helper/internal/desktop"
	"relai/helper/internal/media"
	"relai/helper/internal/native"
)

const (
	qtKeyAccessibility        = "accessibility"
	qtKeyActive               = "active"
	qtKeyAudio                = "audio"
	qtKeyAudioApps            = "audioApps"
	qtKeyAudioBitrateKbps     = "audioBitrateKbps"
	qtKeyAudioMode            = "audioMode"
	qtKeyAudioMuted           = "audioMuted"
	qtKeyBackend              = "backend"
	qtKeyBitrate              = "bitrate"
	qtKeyBitrateKbps          = "bitrateKbps"
	qtKeyBnw                  = "bnw"
	qtKeyBytesReceived        = "bytesReceived"
	qtKeyBytesRetransmitted   = "bytesRetransmitted"
	qtKeyCameras              = "cameras"
	qtKeyCaptured             = "captured"
	qtKeyCapturedTotal        = "capturedTotal"
	qtKeyClientId             = "clientId"
	qtKeyCodec                = "codec"
	qtKeyConnected            = "connected"
	qtKeyDebug                = "debug"
	qtKeyDecodeTimeMs         = "decodeTimeMs"
	qtKeyDecoder              = "decoder"
	qtKeyDropped              = "dropped"
	qtKeyEncoded              = "encoded"
	qtKeyEncodedTotal         = "encodedTotal"
	qtKeyExcludeTeamSpeak     = "excludeTeamSpeak"
	qtKeyFps                  = "fps"
	qtKeyFrameTimeAvgMs       = "frameTimeAvgMs"
	qtKeyFrameTimeJitterMs    = "frameTimeJitterMs"
	qtKeyFrameTimeMs          = "frameTimeMs"
	qtKeyHardware             = "hardware"
	qtKeyHardwareCodecs       = "hardwareCodecs"
	qtKeyHardwarePending      = "hardwarePending"
	qtKeyHeight               = "height"
	qtKeyHideCursor           = "hideCursor"
	qtKeyId                   = "id"
	qtKeyKind                 = "kind"
	qtKeyLabel                = "label"
	qtKeyLanguage             = "language"
	qtKeyLastStream           = "lastStream"
	qtKeyLeft                 = "left"
	qtKeyMasterVolume         = "masterVolume"
	qtKeyMonitors             = "monitors"
	qtKeyName                 = "name"
	qtKeyOn                   = "on"
	qtKeyPacketLossPct        = "packetLossPct"
	qtKeyPacketsReceived      = "packetsReceived"
	qtKeyPacketsRetransmitted = "packetsRetransmitted"
	qtKeyPaused               = "paused"
	qtKeyPeers                = "peers"
	qtKeyPending              = "pending"
	qtKeyPid                  = "pid"
	qtKeyPlayStreamStartSound = "playStreamStartSound"
	qtKeyPlayStreamStopSound  = "playStreamStopSound"
	qtKeyPluginVersion        = "pluginVersion"
	qtKeyPublishAccessibility = "publishAccessibility"
	qtKeyPublishActive        = "publishActive"
	qtKeyPublishAudio         = "publishAudio"
	qtKeyPublishBitrate       = "publishBitrate"
	qtKeyPublishCodec         = "publishCodec"
	qtKeyPublishDebug         = "publishDebug"
	qtKeyPublishFps           = "publishFps"
	qtKeyPublishHardware      = "publishHardware"
	qtKeyPublishName          = "publishName"
	qtKeyPublishPaused        = "publishPaused"
	qtKeyPublishResolution    = "publishResolution"
	qtKeyPublishStartedAt     = "publishStartedAt"
	qtKeyPublishStatus        = "publishStatus"
	qtKeyPublishViewerLimit   = "publishViewerLimit"
	qtKeyPublishViewers       = "publishViewers"
	qtKeyRequests             = "requests"
	qtKeyResolution           = "resolution"
	qtKeyRetransmitPct        = "retransmitPct"
	qtKeySamples              = "samples"
	qtKeySelfClientId         = "selfClientId"
	qtKeySent                 = "sent"
	qtKeySentBytesTotal       = "sentBytesTotal"
	qtKeySentTotal            = "sentTotal"
	qtKeyShareAudio           = "shareAudio"
	qtKeyShareAudioDefault    = "shareAudioDefault"
	qtKeyShowUpdateAlert      = "showUpdateAlert"
	qtKeySkipped              = "skipped"
	qtKeySoundBank            = "soundBank"
	qtKeySource               = "source"
	qtKeyStreamStartSoundFile = "streamStartSoundFile"
	qtKeyStreamStopSoundFile  = "streamStopSoundFile"
	qtKeyStreamer             = "streamer"
	qtKeyStreams              = "streams"
	qtKeyT                    = "t"
	qtKeyTitle                = "title"
	qtKeyTlsVersion           = "tlsVersion"
	qtKeyTop                  = "top"
	qtKeyUpdateVersion        = "updateVersion"
	qtKeyVideoCodec           = "videoCodec"
	qtKeyViewName             = "viewName"
	qtKeyViewStatus           = "viewStatus"
	qtKeyViewed               = "viewed"
	qtKeyViewerLimit          = "viewerLimit"
	qtKeyViewingId            = "viewingId"
	qtKeyVolume               = "volume"
	qtKeyWidth                = "width"
	qtKeyWindows              = "windows"
	qtCmdListSources          = "list_sources"
	qtCmdHardwareCodecs       = "hardware_codecs"
	qtCmdVideoInfo            = "video_info"
	qtCmdStreamStats          = "stream_stats"
	qtCmdWatch                = "watch"
	qtCmdLeave                = "leave"
	qtCmdSetSound             = "set_sound"
	qtCmdSetVolume            = "set_volume"
	qtCmdSetOptions           = "set_options"
	qtCmdShare                = "share"
	qtCmdStopShare            = "stop_share"
	qtCmdTogglePause          = "toggle_pause"
	qtCmdUpdateStream         = "update_stream"
	qtCmdAccept               = "accept"
	qtCmdDeny                 = "deny"
)

type qtIDCmd struct {
	ID string `json:"id"`
}

type qtOptionsCmd struct {
	ShareAudio           bool    `json:"shareAudio"`
	ExcludeTeamSpeak     bool    `json:"excludeTeamSpeak"`
	PlayStreamStartSound *bool   `json:"playStreamStartSound"`
	PlayStreamStopSound  *bool   `json:"playStreamStopSound"`
	StreamStartSoundFile *string `json:"streamStartSoundFile"`
	StreamStopSoundFile  *string `json:"streamStopSoundFile"`
	Language             *string `json:"language"`
	ShowUpdateAlert      *bool   `json:"showUpdateAlert"`
}

type qtShareCmd struct {
	Name             string                  `json:"name"`
	Source           media.CaptureSource     `json:"source"`
	Resolution       string                  `json:"resolution"`
	FPS              int                     `json:"fps"`
	VideoCodec       string                  `json:"videoCodec"`
	Hardware         bool                    `json:"hardware"`
	Bitrate          int                     `json:"bitrate"`
	AudioBitrateKbps int                     `json:"audioBitrateKbps"`
	Accessibility    int                     `json:"accessibility"`
	ViewerLimit      int                     `json:"viewerLimit"`
	Audio            bool                    `json:"audio"`
	AudioMode        string                  `json:"audioMode"`
	MasterVolume     int                     `json:"masterVolume"`
	AudioApps        []media.PublishAudioApp `json:"audioApps"`
	Debug            bool                    `json:"debug"`
}

type qtSoundCmd struct {
	On bool `json:"on"`
}

type qtSourceApp struct {
	PID  uint32 `json:"pid"`
	Name string `json:"name"`
}

type qtSources struct {
	Monitors        []desktop.MonitorOption `json:"monitors"`
	Windows         []string                `json:"windows"`
	Cameras         []string                `json:"cameras"`
	AudioApps       []qtSourceApp           `json:"audioApps"`
	HardwareCodecs  map[string]string       `json:"hardwareCodecs"`
	HardwarePending bool                    `json:"hardwarePending"`
}

type qtState struct {
	Connected            bool                 `json:"connected"`
	SelfClientID         uint16               `json:"selfClientId,omitempty"`
	Streams              []native.StreamItem  `json:"streams"`
	Requests             []native.RequestItem `json:"requests"`
	LastStream           *config.LastStream   `json:"lastStream,omitempty"`
	PlayStreamStartSound bool                 `json:"playStreamStartSound"`
	PlayStreamStopSound  bool                 `json:"playStreamStopSound"`
	StreamStartSoundFile string               `json:"streamStartSoundFile"`
	StreamStopSoundFile  string               `json:"streamStopSoundFile"`
	SoundBank            []string             `json:"soundBank,omitempty"`
	ViewingID            string               `json:"viewingId"`
	ViewName             string               `json:"viewName"`
	ViewStatus           string               `json:"viewStatus"`
	PublishActive        bool                 `json:"publishActive"`
	PublishPaused        bool                 `json:"publishPaused"`
	PublishStartedAt     int64                `json:"publishStartedAt"`
	PublishStatus        string               `json:"publishStatus"`
	PublishName          string               `json:"publishName"`
	PublishAccessibility int                  `json:"publishAccessibility"`
	PublishViewerLimit   int                  `json:"publishViewerLimit"`
	PublishBitrate       int                  `json:"publishBitrate"`
	PublishFPS           int                  `json:"publishFps"`
	PublishResolution    string               `json:"publishResolution"`
	PublishCodec         string               `json:"publishCodec"`
	PublishHardware      bool                 `json:"publishHardware"`
	PublishAudio         bool                 `json:"publishAudio"`
	PublishViewers       []string             `json:"publishViewers"`
	PublishDebug         bool                 `json:"publishDebug"`
	AudioMuted           bool                 `json:"audioMuted"`
	ShareAudioDefault    bool                 `json:"shareAudioDefault"`
	ExcludeTeamSpeak     bool                 `json:"excludeTeamSpeak"`
	Volume               int                  `json:"volume"`
	Language             string               `json:"language"`
	PluginVersion        string               `json:"pluginVersion"`
	ShowUpdateAlert      bool                 `json:"showUpdateAlert"`
	UpdateVersion        string               `json:"updateVersion,omitempty"`
}

type qtUpdateStreamCmd struct {
	Name          string `json:"name"`
	Accessibility int    `json:"accessibility"`
	ViewerLimit   int    `json:"viewerLimit"`
	Bitrate       int    `json:"bitrate"`
	FPS           int    `json:"fps"`
	Resolution    string `json:"resolution"`
	Debug         *bool  `json:"debug"`
}

type qtVolumeCmd struct {
	Volume int `json:"volume"`
}
