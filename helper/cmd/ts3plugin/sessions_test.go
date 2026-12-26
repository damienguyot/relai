package main

import (
	"reflect"
	"strings"
	"sync"
	"testing"

	"relai/helper/internal/config"
)

func TestHostRouterKeepsSessionsBoundAcrossTabSwitch(t *testing.T) {
	r := newHostRouter(t.TempDir())
	r.setActiveTab(2, "Serveur A", 0)
	snap := r.Snapshot()
	if snap.Connected || !strings.Contains(snap.StatusLine, "Serveur A") {
		t.Fatalf("snapshot onglet non TS6 = %+v", snap)
	}
	if r.activeSelf() != 0 {
		t.Fatalf("session active sur onglet TS3 = %x", r.activeSelf())
	}

	r.setActiveTab(1, "serveur-b.example", 0x1234)
	if r.activeSelf() != 0x1234 {
		t.Fatalf("session active = %x, attendu 1234", r.activeSelf())
	}
	s := r.session(0x1234)
	if s == nil || s.app == nil {
		t.Fatalf("session TS6 non creee")
	}

	// Changer d'onglet ne detruit pas la session du serveur ou le stream tourne.
	r.setActiveTab(2, "Serveur A", 0)
	if r.activeSelf() != 0 {
		t.Fatalf("la regie pointe encore sur la session TS6")
	}
	if r.session(0x1234) != s {
		t.Fatalf("la session TS6 a ete supprimee en changeant d'onglet")
	}

	r.setActiveTab(1, "serveur-b.example", 0x1234)
	if r.activeSelf() != 0x1234 || r.session(0x1234) != s {
		t.Fatalf("retour sur serveur-b.example: active=%x session=%p", r.activeSelf(), r.session(0x1234))
	}
	r.closeAll()
	if r.session(0x1234) != nil {
		t.Fatalf("closeAll laisse une session")
	}
}

func TestHostRouterVolumeAndOptionsPersist(t *testing.T) {
	dir := t.TempDir()
	r := newHostRouter(dir)
	prefs := r.preferences()
	if prefs.Volume != 100 || prefs.ShareAudio || !prefs.ExcludeTeamSpeak {
		t.Fatalf("preferences par defaut = %+v", prefs)
	}

	r.setAudioVolume(37)
	r.setOptions(true, false)
	prefs = r.preferences()
	if prefs.Volume != 37 || !prefs.ShareAudio || prefs.ExcludeTeamSpeak {
		t.Fatalf("preferences apres reglages = %+v", prefs)
	}
	saved, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(saved, prefs) {
		t.Fatalf("config.json = %+v, attendu %+v", saved, prefs)
	}

	// Les valeurs sont rechargees depuis config.json par un nouveau routeur.
	r2 := newHostRouter(dir)
	if got := r2.preferences(); !reflect.DeepEqual(got, prefs) {
		t.Fatalf("preferences rechargees = %+v", got)
	}

	r.setAudioVolume(-5)
	if got := r.preferences().Volume; got != 0 {
		t.Fatalf("volume negatif = %d", got)
	}
	r.setAudioVolume(999)
	if got := r.preferences().Volume; got != 100 {
		t.Fatalf("volume trop haut = %d", got)
	}
}

func TestHostRouterConcurrentPreferencesStayConsistent(t *testing.T) {
	dir := t.TempDir()
	r := newHostRouter(dir)
	r.setActiveTab(1, "srv", 0xABC)
	defer r.closeAll()
	app := r.session(0xABC).app
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := range 20 {
				r.setAudioVolume((i*20 + j) % 101)
				r.setOptions(j%2 == 0, i%2 == 0)
				_ = r.preferences()
				_ = r.Snapshot()
			}
		}(i)
	}
	wg.Wait()
	prefs := r.preferences()
	if got := app.Preferences(); !reflect.DeepEqual(got, prefs) {
		t.Fatalf("preferences session = %+v, routeur = %+v", got, prefs)
	}
	saved, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(saved, prefs) {
		t.Fatalf("config.json = %+v, memoire = %+v", saved, prefs)
	}
	if prefs.Volume < 0 || prefs.Volume > config.MaxVolume {
		t.Fatalf("volume hors bornes = %d", prefs.Volume)
	}
	if got := newHostRouter(dir).preferences(); !reflect.DeepEqual(got, prefs) {
		t.Fatalf("relecture = %+v, attendu %+v", got, prefs)
	}
}
