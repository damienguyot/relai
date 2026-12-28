package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkStartupLoad(b *testing.B) {
	dir := b.TempDir()
	if err := Save(dir, Config{ShareAudio: true, ExcludeTeamSpeak: true, Volume: 75}); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		cfg, err := Load(dir)
		if err != nil {
			b.Fatal(err)
		}
		sinkCfg = cfg
	}
}

func BenchmarkSave(b *testing.B) {
	dir := b.TempDir()
	cfg := Config{ShareAudio: true, ExcludeTeamSpeak: true, Volume: 75}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := Save(dir, cfg); err != nil {
			b.Fatal(err)
		}
	}
}

var sinkCfg Config

func TestStartupConfigJSONShape(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, Config{ShareAudio: true, ExcludeTeamSpeak: false, Volume: 42}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, FileName)) //nolint:gosec // config.json dans un dossier temporaire de test
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != 10 {
		t.Fatalf("schema config = %v", raw)
	}
	for _, key := range []string{"iceServers", "language", "playStreamStartSound", "playStreamStopSound",
		"streamStartSoundFile", "streamStopSoundFile", "showUpdateAlert"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("%s absent du schema: %v", key, raw)
		}
	}
}
