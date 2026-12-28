package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"relai/helper/internal/streamspec"
)

func TestLoadMissingReturnsDefaults(t *testing.T) {
	cfg, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := Default()
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("defaults = %+v, attendu %+v", cfg, want)
	}
	if cfg.ShareAudio || !cfg.ExcludeTeamSpeak || cfg.Volume != DefaultVolume {
		t.Fatalf("defaults inattendus: %+v", cfg)
	}
	if !cfg.PlayStreamStartSound || !cfg.PlayStreamStopSound || !cfg.ShowUpdateAlert {
		t.Fatalf("sons de stream et alerte de mise a jour actifs par defaut attendus: %+v", cfg)
	}
	if cfg.StreamStartSoundFile != "stream-starting.mp3" || cfg.StreamStopSoundFile != "stream-stopped.mp3" {
		t.Fatalf("sons de stream par defaut inattendus: %+v", cfg)
	}
	if len(cfg.ICEServers) == 0 || len(cfg.ICEServers[0].URLs) == 0 {
		t.Fatalf("STUN par defaut absent: %+v", cfg.ICEServers)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	in := Config{
		ShareAudio: true, ExcludeTeamSpeak: false, Volume: 42,
		ICEServers: []ICEServer{
			{URLs: []string{"stun:stun.example.org:3478"}},
			{URLs: []string{"turn:turn.example.org:3478?transport=tcp"}, Username: "u", Credential: "p"},
		},
	}
	in.Normalize()
	if err := Save(dir, in); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, FileName+".tmp")); !os.IsNotExist(err) {
		t.Fatalf("fichier temporaire laisse derriere lui")
	}
	out, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(out, in) {
		t.Fatalf("round-trip different: %+v, attendu %+v", out, in)
	}
}

func TestLoadLegacyConfigGetsDefaultSTUN(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(`{"volume":55}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(cfg.ICEServers, DefaultICEServers()) {
		t.Fatalf("serveurs ICE par defaut absents: %+v", cfg.ICEServers)
	}
}

func TestNormalizeICEServers(t *testing.T) {
	c := Config{ICEServers: []ICEServer{
		{URLs: []string{"  stun:stun.example.org:3478  ", ""}, Username: " u "},
		{URLs: []string{"   "}},
	}}
	c.Normalize()
	if len(c.ICEServers) != 1 || c.ICEServers[0].URLs[0] != "stun:stun.example.org:3478" ||
		c.ICEServers[0].Username != "u" {
		t.Fatalf("normalisation ICE inattendue: %+v", c.ICEServers)
	}
	empty := Config{}
	empty.Normalize()
	if !reflect.DeepEqual(empty.ICEServers, DefaultICEServers()) {
		t.Fatalf("liste ICE vide doit retomber sur les defauts: %+v", empty.ICEServers)
	}
}

func TestNormalizeLanguage(t *testing.T) {
	if Default().Language != DefaultLanguage {
		t.Fatalf("langue par defaut = %q", Default().Language)
	}
	c := Config{Language: "EN-us"}
	c.Normalize()
	if c.Language != "en" {
		t.Fatalf("Normalize Config.Language = %q", c.Language)
	}
}

func TestNormalizeVolume(t *testing.T) {
	for in, want := range map[int]int{-10: 0, 0: 0, 55: 55, 100: 100, 250: 100} {
		c := Config{Volume: in}
		c.Normalize()
		if c.Volume != want {
			t.Errorf("Normalize volume %d = %d, attendu %d", in, c.Volume, want)
		}
	}
}

func TestLoadLegacyFileIgnoresOldHelperFields(t *testing.T) {
	dir := t.TempDir()
	legacy := `{
		"server": "ts.example.org:9987",
		"nickname": "Ancien",
		"channel": "Lobby",
		"identity": "blob",
		"securityLevel": 12,
		"autoConnect": true,
		"shareAudio": true,
		"volume": 55
	}`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load legacy: %v", err)
	}
	if !cfg.ShareAudio || !cfg.ExcludeTeamSpeak || cfg.Volume != 55 {
		t.Fatalf("config legacy mal reprise: %+v", cfg)
	}
	// Re-sauvegarde : seuls les champs canoniques sont ecrits.
	if err := Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, FileName)) //nolint:gosec // config.json dans un dossier temporaire de test
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{`"server"`, `"nickname"`, `"identity"`, `"securityLevel"`} {
		if strings.Contains(string(data), forbidden) {
			t.Fatalf("champ herite %s encore ecrit: %s", forbidden, data)
		}
	}
}

func TestLoadAcceptsUTF8BOM(t *testing.T) {
	dir := t.TempDir()
	data := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"excludeTeamSpeak":false,"volume":70}`)...)
	if err := os.WriteFile(filepath.Join(dir, FileName), data, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load avec BOM: %v", err)
	}
	if cfg.ExcludeTeamSpeak || cfg.Volume != 70 || cfg.ShareAudio {
		t.Fatalf("config inattendue: %+v", cfg)
	}
	if !cfg.PlayStreamStartSound || !cfg.PlayStreamStopSound || !cfg.ShowUpdateAlert {
		t.Fatalf("ancien config.json doit garder les options par defaut actives: %+v", cfg)
	}
}

func TestStreamSoundTogglesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	in := Config{ShareAudio: true, ExcludeTeamSpeak: true, Volume: 80,
		PlayStreamStartSound: false, PlayStreamStopSound: false, ICEServers: DefaultICEServers(),
		StreamStartSoundFile: "  C:/sons/start.mp3  ", StreamStopSoundFile: " C:/sons/stop.mp3 "}
	if err := Save(dir, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if out.PlayStreamStartSound || out.PlayStreamStopSound ||
		out.StreamStartSoundFile != "C:/sons/start.mp3" || out.StreamStopSoundFile != "C:/sons/stop.mp3" {
		t.Fatalf("toggles/chemins non persistes: %+v", out)
	}
}

func TestLastStreamRoundTripAndNormalize(t *testing.T) {
	dir := t.TempDir()
	in := Config{
		ShareAudio: true, ExcludeTeamSpeak: true, Volume: 80,
		ICEServers: DefaultICEServers(),
		LastStream: &LastStream{
			Name: "Mon direct", Resolution: "1080p", FPS: 90, VideoCodec: "H264",
			Hardware: true, Bitrate: 4_500_000, AudioBitrateKbps: 192,
			Accessibility: 2, ViewerLimit: 7, Audio: true, AudioMode: "selected",
			MasterVolume: 65, HideCursor: true,
		},
	}
	in.Normalize()
	if in.LastStream.VideoCodec != "h264" || in.LastStream.FPS != streamspec.MaxFPSH264 {
		t.Fatalf("lastStream H264 non normalise: %+v", in.LastStream)
	}
	if err := Save(dir, in); err != nil {
		t.Fatalf("Save: %v", err)
	}
	out, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(out, in) {
		t.Fatalf("round-trip lastStream different: %+v, attendu %+v", out.LastStream, in.LastStream)
	}
	bad := Config{LastStream: &LastStream{
		Name: "   ", Resolution: "4k", FPS: 45, VideoCodec: "hevc", Bitrate: -1,
		AudioBitrateKbps: 99, Accessibility: 9, ViewerLimit: 5000, MasterVolume: 150,
		AudioMode: "autre",
	}}
	bad.Normalize()
	ls := bad.LastStream
	if ls == nil || ls.Name != "Partage d'ecran" || ls.Resolution != "720p" || ls.FPS != 30 ||
		ls.VideoCodec != "vp8" || ls.Bitrate != 3_000_000 || ls.AudioBitrateKbps != 128 ||
		ls.Accessibility != 1 || ls.ViewerLimit != 1000 || ls.MasterVolume != 100 || ls.AudioMode != "all" {
		t.Fatalf("normalisation lastStream invalide: %+v", ls)
	}
}

func TestLoadCorrupt(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatalf("un fichier corrompu doit renvoyer une erreur")
	}
}
