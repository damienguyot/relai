package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStreamSoundPathInPriority(t *testing.T) {
	pluginDir := t.TempDir()
	dataDir := t.TempDir()
	workDir := t.TempDir()
	if got := streamSoundPathIn(streamStartSound, "", pluginDir, dataDir, workDir); got != "" {
		t.Fatalf("chemin inattendu sans fichier: %q", got)
	}
	write := func(p string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("mp3"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	asset := filepath.Join(workDir, "assets", streamStartSound)
	write(asset)
	if got := streamSoundPathIn(streamStartSound, "", pluginDir, dataDir, workDir); got != asset {
		t.Fatalf("fallback asset = %q, attendu %q", got, asset)
	}
	dataSound := filepath.Join(dataDir, streamStartSound)
	write(dataSound)
	if got := streamSoundPathIn(streamStartSound, "", pluginDir, dataDir, workDir); got != dataSound {
		t.Fatalf("dataDir prioritaire = %q, attendu %q", got, dataSound)
	}
	pluginSound := filepath.Join(pluginDir, "relai", streamStartSound)
	write(pluginSound)
	if got := streamSoundPathIn(streamStartSound, "", pluginDir, dataDir, workDir); got != pluginSound {
		t.Fatalf("plugin prioritaire = %q, attendu %q", got, pluginSound)
	}
	if streamStartSound != "stream-starting.mp3" || streamStopSound != "stream-stopped.mp3" {
		t.Fatalf("sons par defaut = %q / %q", streamStartSound, streamStopSound)
	}
	bankSound := filepath.Join(pluginDir, "relai", "stream-starting2.mp3")
	write(bankSound)
	if got := streamSoundPathIn(streamStartSound, "stream-starting2.mp3", pluginDir, dataDir, workDir); got != bankSound {
		t.Fatalf("son de la banque integree = %q, attendu %q", got, bankSound)
	}
	if got := streamSoundPathIn(streamStartSound, "absent-de-la-banque.mp3", pluginDir, dataDir, workDir); got != pluginSound {
		t.Fatalf("son de banque absent doit retomber sur le defaut: %q", got)
	}
	stopAsset := filepath.Join(workDir, "assets", streamStopSound)
	write(stopAsset)
	if got := streamSoundPathIn(streamStopSound, "", pluginDir, dataDir, workDir); got != stopAsset {
		t.Fatalf("asset arret = %q, attendu %q", got, stopAsset)
	}
	custom := filepath.Join(workDir, "mon-son.mp3")
	write(custom)
	if got := streamSoundPathIn(streamStartSound, "  "+custom+"  ", pluginDir, dataDir, workDir); got != custom {
		t.Fatalf("chemin personnalise prioritaire = %q, attendu %q", got, custom)
	}
	if got := streamSoundPathIn(streamStartSound, filepath.Join(workDir, "absent.mp3"), pluginDir, dataDir, workDir); got != pluginSound {
		t.Fatalf("chemin personnalise absent doit retomber sur le son integre: %q", got)
	}
}

func TestStreamSoundOpenCommandQuotesAndAlias(t *testing.T) {
	cmd := streamSoundOpenCommand(streamStartAlias, `C:\dossier "test"\stream-starting.mp3`)
	if !strings.HasPrefix(cmd, `open "C:\dossier test\stream-starting.mp3" type mpegvideo alias `) {
		t.Fatalf("commande mci = %q", cmd)
	}
	if !strings.HasSuffix(cmd, streamStartAlias) {
		t.Fatalf("alias absent de %q", cmd)
	}
	stopCmd := streamSoundOpenCommand(streamStopAlias, `C:\relai\stream-stopped.mp3`)
	if !strings.HasSuffix(stopCmd, streamStopAlias) {
		t.Fatalf("alias arret absent de %q", stopCmd)
	}
}

func TestMciVolumeFromDb(t *testing.T) {
	cases := []struct {
		db   float64
		want int
	}{
		{0, 1000},
		{-6, 501},
		{-24, 63},
		{-100, 0},
		{-200, 0},
		{+6, 1000},
		{+120, 1000},
		{math.Inf(-1), 0},
		{math.Inf(1), 1000},
		{math.NaN(), 0},
	}
	for _, tc := range cases {
		if got := mciVolumeFromDb(tc.db); got != tc.want {
			t.Fatalf("mciVolumeFromDb(%v) = %d, attendu %d", tc.db, got, tc.want)
		}
	}
}

func TestStreamSoundVolumeCommandClamps(t *testing.T) {
	if got := streamSoundVolumeCommand(streamStartAlias, -5); got != "setaudio relai_stream_start volume to 0" {
		t.Fatalf("volume negatif = %q", got)
	}
	if got := streamSoundVolumeCommand(streamStartAlias, 5000); got != "setaudio relai_stream_start volume to 1000" {
		t.Fatalf("volume > max = %q", got)
	}
	if got := streamSoundVolumeCommand(streamStopAlias, 630); got != "setaudio relai_stream_stop volume to 630" {
		t.Fatalf("volume arret 630 = %q", got)
	}
}

func TestStreamSoundBankNames(t *testing.T) {
	savedPlugin, savedData := pluginDir, appDataDir
	t.Cleanup(func() {
		pluginDir, appDataDir = savedPlugin, savedData
	})
	pluginDir = t.TempDir()
	appDataDir = t.TempDir()
	soundDir := filepath.Join(pluginDir, "relai")
	if err := os.MkdirAll(soundDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"stream-stopped2.mp3", "stream-starting.mp3", "stream-stopped.mp3",
		"stream-starting2.mp3", "stream-starting3.mp3"} {
		if err := os.WriteFile(filepath.Join(soundDir, name), []byte("mp3"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(soundDir, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(soundDir, "dossier.mp3"), 0o700); err != nil {
		t.Fatal(err)
	}
	got := streamSoundBankNames()
	want := []string{"stream-starting.mp3", "stream-starting2.mp3", "stream-starting3.mp3",
		"stream-stopped.mp3", "stream-stopped2.mp3"}
	if len(got) != len(want) {
		t.Fatalf("banque = %v, attendu %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("banque = %v, attendu %v", got, want)
		}
	}
}

func writeSoundAsset(t *testing.T, dir, fileName string) {
	t.Helper()
	sound := filepath.Join(dir, "relai", fileName)
	if err := os.MkdirAll(filepath.Dir(sound), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sound, []byte("mp3"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPlayStreamSoundsAppliesWaveVolume(t *testing.T) {
	t.Setenv("RELAI_TEST_NO_AUDIO", "0")
	savedRead := readStreamSoundVolumeDb
	savedSend := sendMCICommand
	savedDir := pluginDir
	savedData := appDataDir
	t.Cleanup(func() {
		readStreamSoundVolumeDb = savedRead
		sendMCICommand = savedSend
		pluginDir = savedDir
		appDataDir = savedData
	})
	dir := t.TempDir()
	pluginDir = dir
	appDataDir = t.TempDir()
	writeSoundAsset(t, dir, streamStartSound)
	var cmds []string
	sendMCICommand = func(cmd string) uintptr {
		cmds = append(cmds, cmd)
		return 0
	}
	readStreamSoundVolumeDb = func() (float64, bool) { return -24, true }
	playStreamStartedSound("")
	if len(cmds) != 4 {
		t.Fatalf("commandes MCI demarrage = %v", cmds)
	}
	if cmds[0] != "close "+streamStartAlias ||
		!strings.HasPrefix(cmds[1], "open ") ||
		cmds[2] != "setaudio relai_stream_start volume to 63" ||
		cmds[3] != "play "+streamStartAlias {
		t.Fatalf("sequence MCI demarrage = %v", cmds)
	}

	cmds = nil
	readStreamSoundVolumeDb = func() (float64, bool) { return 0, false }
	playStreamStartedSound("")
	if len(cmds) != 3 || cmds[0] != "close "+streamStartAlias || cmds[2] != "play "+streamStartAlias {
		t.Fatalf("repli sans volume = %v", cmds)
	}

	// Arret : le son stream-stopped.mp3 utilise le meme volume du pack de sons.
	writeSoundAsset(t, dir, streamStopSound)
	cmds = nil
	readStreamSoundVolumeDb = func() (float64, bool) { return -6, true }
	playStreamStoppedSound("")
	if len(cmds) != 4 {
		t.Fatalf("commandes MCI arret = %v", cmds)
	}
	if cmds[0] != "close "+streamStopAlias ||
		!strings.Contains(cmds[1], "stream-stopped.mp3") ||
		cmds[2] != "setaudio relai_stream_stop volume to 501" ||
		cmds[3] != "play "+streamStopAlias {
		t.Fatalf("sequence MCI arret = %v", cmds)
	}

	// Fichier personnalise prioritaire sur le son integre.
	customStart := filepath.Join(dir, "custom-start.mp3")
	if err := os.WriteFile(customStart, []byte("mp3"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmds = nil
	readStreamSoundVolumeDb = func() (float64, bool) { return 0, false }
	playStreamStartedSound(customStart)
	if len(cmds) != 3 || !strings.Contains(cmds[1], "custom-start.mp3") {
		t.Fatalf("son personnalise demarrage = %v", cmds)
	}

	// Sans fichier d'arret, aucune commande n'est envoyee.
	pluginDir = t.TempDir()
	appDataDir = t.TempDir()
	cmds = nil
	playStreamStoppedSound("")
	if len(cmds) != 0 {
		t.Fatalf("arret sans fichier = %v", cmds)
	}
}

func TestStreamSoundsSilencedDuringTests(t *testing.T) {
	t.Setenv("RELAI_TEST_NO_AUDIO", "1")
	savedSend := sendMCICommand
	savedDir := pluginDir
	savedData := appDataDir
	t.Cleanup(func() {
		sendMCICommand = savedSend
		pluginDir = savedDir
		appDataDir = savedData
	})
	dir := t.TempDir()
	pluginDir = dir
	appDataDir = t.TempDir()
	writeSoundAsset(t, dir, streamStartSound)
	writeSoundAsset(t, dir, streamStopSound)
	calls := 0
	sendMCICommand = func(string) uintptr {
		calls++
		return 0
	}
	playStreamStartedSound("")
	playStreamStoppedSound("")
	if calls != 0 {
		t.Fatalf("commandes MCI envoyees malgre RELAI_TEST_NO_AUDIO=1: %d", calls)
	}
}
