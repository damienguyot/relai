package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"relai/helper/internal/config"
	"relai/helper/internal/media"
	"relai/helper/internal/native"
)

func TestStateFromSnapshotAlwaysEmitsArrays(t *testing.T) {
	st := stateFromSnapshot(native.Snapshot{Connected: true, ViewingID: "s1", ViewName: "Flux", AudioMuted: true},
		config.Config{Volume: 42, ShareAudio: true, ExcludeTeamSpeak: false})
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	for _, want := range []string{
		`"connected":true`,
		`"streams":[]`,
		`"requests":[]`,
		`"viewingId":"s1"`,
		`"viewName":"Flux"`,
		`"volume":42`,
		`"language":"auto"`,
		`"audioMuted":true`,
		`"shareAudioDefault":true`,
		`"excludeTeamSpeak":false`,
		`"playStreamStartSound":false`,
		`"playStreamStopSound":false`,
		`"pluginVersion":"1.2.0"`,
		`"showUpdateAlert":false`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("json etat sans %q: %s", want, js)
		}
	}
}

func TestStateFromSnapshotCarriesControlsData(t *testing.T) {
	st := stateFromSnapshot(native.Snapshot{
		SelfClientID:     46,
		Streams:          []native.StreamItem{{ID: "s1", Label: "Flux - moi", ClientID: 24, Streamer: "dops", Accessibility: 2}},
		Requests:         []native.RequestItem{{ID: "r1", Label: "Bob demande a voir"}},
		PublishActive:    true,
		PublishPaused:    true,
		PublishStartedAt: 1766728800000,
		PublishStatus:    "En pause",
	}, config.Config{ShareAudio: true, ExcludeTeamSpeak: true, Volume: 75,
		PlayStreamStartSound: true, PlayStreamStopSound: true,
		StreamStartSoundFile: "C:/sons/start.mp3", StreamStopSoundFile: "C:/sons/stop.mp3"})
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	for _, want := range []string{
		`"id":"s1"`, `"label":"Flux - moi"`, `"clientId":24`, `"streamer":"dops"`, `"accessibility":2`,
		`"selfClientId":46`,
		`"id":"r1"`, `"label":"Bob demande a voir"`,
		`"publishActive":true`, `"publishPaused":true`, `"publishStartedAt":1766728800000`, `"publishStatus":"En pause"`,
		`"shareAudioDefault":true`, `"excludeTeamSpeak":true`, `"volume":75`,
		`"playStreamStartSound":true`, `"playStreamStopSound":true`,
		`"streamStartSoundFile":"C:/sons/start.mp3"`, `"streamStopSoundFile":"C:/sons/stop.mp3"`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("json etat sans %q: %s", want, js)
		}
	}
}

func TestPublishOptionsFromQtCommand(t *testing.T) {
	raw := `{
		"name":"Demo",
		"source":{"kind":"monitor","left":10,"top":20,"width":1280,"height":720,"hideCursor":true},
		"resolution":"720p","fps":60,"videoCodec":"h264","hardware":true,
		"bitrate":4000000,"audioBitrateKbps":128,"accessibility":2,
		"viewerLimit":5,"audio":true,"audioMode":"selected","masterVolume":80,
		"audioApps":[{"pid":42,"name":"app","volume":35}]
	}`
	var c qtShareCmd
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		t.Fatal(err)
	}
	opts := publishOptionsFromCmd(c)
	if opts.Name != "Demo" || opts.Resolution != "720p" || opts.FPS != 60 || opts.VideoCodec != "h264" || !opts.Hardware {
		t.Fatalf("options video = %+v", opts)
	}
	if opts.Bitrate != 4000000 || opts.AudioBitrateKbps != 128 || opts.Accessibility != 2 || opts.ViewerLimit != 5 {
		t.Fatalf("options debits/acces = %+v", opts)
	}
	if opts.Source.Kind != "monitor" || opts.Source.Left != 10 || opts.Source.Top != 20 || opts.Source.Width != 1280 || opts.Source.Height != 720 || !opts.Source.HideCursor {
		t.Fatalf("source = %+v", opts.Source)
	}
	if !opts.Audio || opts.AudioMode != "selected" || opts.MasterVolume != 80 {
		t.Fatalf("audio = %+v", opts)
	}
	wantApps := []media.PublishAudioApp{{PID: 42, Name: "app", Volume: 35}}
	if len(opts.AudioApps) != 1 || opts.AudioApps[0] != wantApps[0] {
		t.Fatalf("apps audio = %+v", opts.AudioApps)
	}
}

func TestPublishOptionsFromQtCommandCamera(t *testing.T) {
	var c qtShareCmd
	if err := json.Unmarshal([]byte(`{"name":"Ma camera","source":{"kind":"camera","name":"Logitech HD Webcam"},"resolution":"720p","fps":30,"videoCodec":"vp8"}`), &c); err != nil {
		t.Fatal(err)
	}
	opts := publishOptionsFromCmd(c)
	if opts.Source.Kind != "camera" || opts.Source.Name != "Logitech HD Webcam" {
		t.Fatalf("source camera = %+v", opts.Source)
	}
}

func TestQtCommandUnknownWhenRouterMissing(t *testing.T) {
	saved := router
	router = nil
	defer func() { router = saved }()
	if got := qtCommand("watch", `{"id":"x"}`); !strings.Contains(got, "error") {
		t.Fatalf("commande sans routeur = %q", got)
	}
	if got := qtCommand("video_info", `{}`); got != "{}" {
		t.Fatalf("video_info sans routeur = %q", got)
	}
}

func TestQtCommandVolumeAndOptionsUseRouterOwner(t *testing.T) {
	saved := router
	dir := t.TempDir()
	router = newHostRouter(dir)
	defer func() { router = saved }()

	if got := qtCommand("set_volume", `{"volume":63}`); got != "{}" {
		t.Fatalf("set_volume reponse = %q", got)
	}
	if got := qtCommand("set_options", `{"shareAudio":true,"excludeTeamSpeak":false,"playStreamStartSound":false,"playStreamStopSound":false}`); got != "{}" {
		t.Fatalf("set_options reponse = %q", got)
	}
	prefs := router.preferences()
	if prefs.Volume != 63 || !prefs.ShareAudio || prefs.ExcludeTeamSpeak ||
		prefs.PlayStreamStartSound || prefs.PlayStreamStopSound {
		t.Fatalf("preferences = %+v", prefs)
	}
	// Payload sans les toggles : les valeurs existantes sont conservees.
	if got := qtCommand("set_options", `{"shareAudio":false,"excludeTeamSpeak":true}`); got != "{}" {
		t.Fatalf("set_options sans toggles reponse = %q", got)
	}
	prefs = router.preferences()
	if prefs.ShareAudio || !prefs.ExcludeTeamSpeak || prefs.PlayStreamStartSound || prefs.PlayStreamStopSound {
		t.Fatalf("preferences apres set_options partiel = %+v", prefs)
	}
	if got := qtCommand("set_options", `{"shareAudio":true,"excludeTeamSpeak":false,"playStreamStartSound":true,"playStreamStopSound":true,"streamStartSoundFile":"C:/sons/start.mp3","streamStopSoundFile":"C:/sons/stop.mp3"}`); got != "{}" {
		t.Fatalf("set_options toggles actifs reponse = %q", got)
	}
	prefs = router.preferences()
	if !prefs.PlayStreamStartSound || !prefs.PlayStreamStopSound ||
		prefs.StreamStartSoundFile != "C:/sons/start.mp3" || prefs.StreamStopSoundFile != "C:/sons/stop.mp3" {
		t.Fatalf("toggles/chemins actifs non appliques: %+v", prefs)
	}
	// Payload partiel : les chemins personnalises sont conserves.
	if got := qtCommand("set_options", `{"shareAudio":true,"excludeTeamSpeak":false}`); got != "{}" {
		t.Fatalf("set_options partiel chemins reponse = %q", got)
	}
	prefs = router.preferences()
	if prefs.StreamStartSoundFile != "C:/sons/start.mp3" || prefs.StreamStopSoundFile != "C:/sons/stop.mp3" {
		t.Fatalf("chemins perdus sur payload partiel: %+v", prefs)
	}
	// Chaine vide explicite : retour aux sons par defaut.
	if got := qtCommand("set_options", `{"shareAudio":true,"excludeTeamSpeak":false,"streamStartSoundFile":"","streamStopSoundFile":""}`); got != "{}" {
		t.Fatalf("set_options chemins vides reponse = %q", got)
	}
	prefs = router.preferences()
	if prefs.StreamStartSoundFile != "stream-starting.mp3" || prefs.StreamStopSoundFile != "stream-stopped.mp3" {
		t.Fatalf("chemins vides non remplaces par les defauts: %+v", prefs)
	}
	savedCfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(savedCfg, prefs) {
		t.Fatalf("config.json = %+v, attendu %+v", savedCfg, prefs)
	}
	// Langue : valeur explicite persistee, absente d'un payload partiel conservee.
	if got := qtCommand("set_options", `{"shareAudio":true,"excludeTeamSpeak":false,"language":"en"}`); got != "{}" {
		t.Fatalf("set_options langue reponse = %q", got)
	}
	if prefs = router.preferences(); prefs.Language != "en" {
		t.Fatalf("langue non appliquee: %+v", prefs)
	}
	if got := qtCommand("set_options", `{"shareAudio":true,"excludeTeamSpeak":false,"language":"fr-FR"}`); got != "{}" {
		t.Fatalf("set_options langue regionale reponse = %q", got)
	}
	if prefs = router.preferences(); prefs.Language != "fr" {
		t.Fatalf("langue regionale non normalisee: %+v", prefs)
	}
	if got := qtCommand("set_options", `{"shareAudio":true,"excludeTeamSpeak":false}`); got != "{}" {
		t.Fatalf("set_options partiel langue reponse = %q", got)
	}
	if prefs = router.preferences(); prefs.Language != "fr" {
		t.Fatalf("langue perdue sur payload partiel: %+v", prefs)
	}
	if !router.preferences().ShowUpdateAlert {
		t.Fatalf("alerte de mise a jour active par defaut: %+v", router.preferences())
	}
	if got := qtCommand("set_options", `{"shareAudio":true,"excludeTeamSpeak":false,"showUpdateAlert":false}`); got != "{}" {
		t.Fatalf("set_options alerte reponse = %q", got)
	}
	if router.preferences().ShowUpdateAlert {
		t.Fatalf("alerte de mise a jour non desactivee: %+v", router.preferences())
	}
	if got := qtCommand("set_options", `{"shareAudio":true,"excludeTeamSpeak":false}`); got != "{}" {
		t.Fatalf("set_options partiel alerte reponse = %q", got)
	}
	if router.preferences().ShowUpdateAlert {
		t.Fatalf("alerte reactivee sur payload partiel: %+v", router.preferences())
	}
	// JSON invalide : la commande est ignoree sans modifier l'etat.
	_ = qtCommand("set_volume", `{not json`)
	if got := router.preferences().Volume; got != 63 {
		t.Fatalf("volume apres payload invalide = %d", got)
	}
	if got := qtCommand("inconnue", `{}`); !strings.Contains(got, "error") {
		t.Fatalf("commande inconnue = %q", got)
	}
}

func TestQtCommandListSourcesContract(t *testing.T) {
	saved := listQtAudioApps
	listQtAudioApps = func() []media.AudioAppInfo {
		return []media.AudioAppInfo{{PID: 42, Name: "demo"}}
	}
	defer func() { listQtAudioApps = saved }()
	savedCameras := listCameras
	listCameras = func() []string { return []string{"Logitech HD Webcam"} }
	defer func() { listCameras = savedCameras }()
	savedHardware := listHardwareCodecs
	listHardwareCodecs = func() (map[string]string, bool) {
		return map[string]string{"h264": "h264_nvenc", "av1": "", "vp9": "", "vp8": ""}, false
	}
	defer func() { listHardwareCodecs = savedHardware }()

	resp := qtCommand("list_sources", `{}`)
	var obj struct {
		Monitors  []json.RawMessage `json:"monitors"`
		Windows   []string          `json:"windows"`
		Cameras   []string          `json:"cameras"`
		AudioApps []struct {
			PID  uint32 `json:"pid"`
			Name string `json:"name"`
		} `json:"audioApps"`
		HardwareCodecs  map[string]string `json:"hardwareCodecs"`
		HardwarePending bool              `json:"hardwarePending"`
	}
	if err := json.Unmarshal([]byte(resp), &obj); err != nil {
		t.Fatalf("list_sources JSON invalide: %v (%q)", err, resp)
	}
	if len(obj.AudioApps) != 1 || obj.AudioApps[0].PID != 42 || obj.AudioApps[0].Name != "demo" {
		t.Fatalf("audioApps = %+v", obj.AudioApps)
	}
	if obj.Monitors == nil || obj.Windows == nil || obj.Cameras == nil {
		t.Fatalf("list_sources doit exposer monitors, windows et cameras: %q", resp)
	}
	if len(obj.Cameras) != 1 || obj.Cameras[0] != "Logitech HD Webcam" {
		t.Fatalf("cameras = %+v", obj.Cameras)
	}
	if obj.HardwarePending || obj.HardwareCodecs["h264"] != "h264_nvenc" || obj.HardwareCodecs["vp8"] != "" {
		t.Fatalf("hardwareCodecs = %+v pending=%v", obj.HardwareCodecs, obj.HardwarePending)
	}

	listHardwareCodecs = func() (map[string]string, bool) {
		return map[string]string{"h264": "", "av1": "", "vp9": "", "vp8": ""}, true
	}
	status := qtCommand("hardware_codecs", `{}`)
	var hw struct {
		HardwareCodecs  map[string]string `json:"hardwareCodecs"`
		HardwarePending bool              `json:"hardwarePending"`
	}
	if err := json.Unmarshal([]byte(status), &hw); err != nil {
		t.Fatalf("hardware_codecs JSON invalide: %v (%q)", err, status)
	}
	if !hw.HardwarePending || hw.HardwareCodecs == nil || hw.HardwareCodecs["h264"] != "" {
		t.Fatalf("hardware_codecs = %+v", hw)
	}
}
