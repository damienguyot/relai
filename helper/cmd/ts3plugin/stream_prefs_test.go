package main

import (
	"encoding/json"
	"reflect"
	"testing"

	"relai/helper/internal/config"
	"relai/helper/internal/media"
	"relai/helper/internal/native"
)

func TestRecordStreamStartPersistsLastStream(t *testing.T) {
	dir := t.TempDir()
	r := newHostRouter(dir)
	c := qtShareCmd{
		Name: "  Mon   direct ", Resolution: "1080p", FPS: 90, VideoCodec: "AV1", Hardware: true,
		Bitrate: 4_500_000, AudioBitrateKbps: 192, Accessibility: 2, ViewerLimit: 7,
		Audio: true, AudioMode: "selected", MasterVolume: 65,
		Source: media.CaptureSource{Kind: "screen", HideCursor: true}, Debug: true,
	}
	opts := r.recordStreamStart(c)
	if opts.Name != "Mon direct" || opts.VideoCodec != "av1" || opts.Bitrate != 4_500_000 ||
		opts.FPS != 90 || opts.AudioBitrateKbps != 192 || opts.Accessibility != 2 ||
		opts.ViewerLimit != 7 || !opts.Audio || opts.AudioMode != "selected" ||
		opts.MasterVolume != 65 || !opts.Source.HideCursor || !opts.Debug {
		t.Fatalf("options normalisees = %+v", opts)
	}
	prefs := r.preferences()
	if prefs.LastStream == nil {
		t.Fatal("lastStream absent des preferences")
	}
	want := config.LastStream{
		Name: "Mon direct", Resolution: "1080p", FPS: 90, VideoCodec: "av1", Hardware: true,
		Bitrate: 4_500_000, AudioBitrateKbps: 192, Accessibility: 2, ViewerLimit: 7,
		Audio: true, AudioMode: "selected", MasterVolume: 65, HideCursor: true, Debug: true,
	}
	if !reflect.DeepEqual(*prefs.LastStream, want) {
		t.Fatalf("lastStream = %+v, attendu %+v", *prefs.LastStream, want)
	}
	saved, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if saved.LastStream == nil || !reflect.DeepEqual(*saved.LastStream, want) {
		t.Fatalf("config.json lastStream = %+v", saved.LastStream)
	}
	st := stateFromSnapshot(native.Snapshot{}, prefs)
	if st.LastStream == nil || !reflect.DeepEqual(*st.LastStream, want) {
		t.Fatalf("etat Qt lastStream = %+v", st.LastStream)
	}
}

func TestRecordStreamStartClampsFpsForCodec(t *testing.T) {
	dir := t.TempDir()
	r := newHostRouter(dir)
	h264 := r.recordStreamStart(qtShareCmd{
		Name: "H264", Resolution: "720p", FPS: 120, VideoCodec: "h264",
		Source: media.CaptureSource{Kind: "screen"},
	})
	if h264.VideoCodec != "h264" || h264.FPS != media.MaxFPSH264 {
		t.Fatalf("options H264 = %+v", h264)
	}
	prefs := r.preferences()
	if prefs.LastStream == nil || prefs.LastStream.FPS != media.MaxFPSH264 {
		t.Fatalf("lastStream H264 = %+v", prefs.LastStream)
	}
	av1 := r.recordStreamStart(qtShareCmd{
		Name: "AV1", Resolution: "2160p", FPS: 120, VideoCodec: "av1",
		Source: media.CaptureSource{Kind: "screen"},
	})
	if av1.VideoCodec != "av1" || av1.FPS != 120 || av1.Resolution != "2160p" {
		t.Fatalf("options AV1 = %+v", av1)
	}
	if prefs := r.preferences(); prefs.LastStream == nil || prefs.LastStream.Resolution != "2160p" {
		t.Fatalf("lastStream AV1 = %+v", prefs.LastStream)
	}
}

func TestRecordStreamUpdateMergesLastStream(t *testing.T) {
	dir := t.TempDir()
	r := newHostRouter(dir)
	r.recordStreamStart(qtShareCmd{
		Name: "Initial", Resolution: "1080p", FPS: 30, VideoCodec: "h264", Hardware: true,
		Bitrate: 4_000_000, AudioBitrateKbps: 128, Accessibility: 1, ViewerLimit: 5,
		Audio: true, AudioMode: "selected", MasterVolume: 80,
		Source: media.CaptureSource{Kind: "screen", HideCursor: true},
	})
	r.recordStreamUpdate(qtUpdateStreamCmd{
		Name: "Nouveau nom", Accessibility: 3, ViewerLimit: 2, Bitrate: 0, FPS: 120, Resolution: "",
	})
	prefs := r.preferences()
	ls := prefs.LastStream
	if ls == nil || ls.Name != "Nouveau nom" || ls.Accessibility != 3 || ls.ViewerLimit != 2 ||
		ls.FPS != media.MaxFPSH264 || ls.Bitrate != 4_000_000 || ls.Resolution != "1080p" ||
		ls.VideoCodec != "h264" || !ls.Hardware || !ls.Audio || ls.MasterVolume != 80 || !ls.HideCursor {
		t.Fatalf("lastStream apres update = %+v", ls)
	}
	saved, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if saved.LastStream == nil || !reflect.DeepEqual(*saved.LastStream, *ls) {
		t.Fatalf("config.json apres update = %+v", saved.LastStream)
	}
}

func TestQtCommandShareAndUpdatePersistLastStream(t *testing.T) {
	saved := router
	dir := t.TempDir()
	router = newHostRouter(dir)
	defer func() { router = saved }()

	share := `{"name":"Depuis Qt","resolution":"480p","fps":60,"videoCodec":"vp9","hardware":false,"bitrate":2500000,"audioBitrateKbps":96,"accessibility":2,"viewerLimit":4,"audio":true,"audioMode":"all","masterVolume":70,"source":{"kind":"screen","hideCursor":true}}`
	if got := qtCommand("share", share); got != "{}" {
		t.Fatalf("share reponse = %q", got)
	}
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LastStream == nil || cfg.LastStream.Name != "Depuis Qt" || cfg.LastStream.Resolution != "480p" ||
		cfg.LastStream.FPS != 60 || cfg.LastStream.VideoCodec != "vp9" || !cfg.LastStream.HideCursor {
		t.Fatalf("lastStream apres share = %+v", cfg.LastStream)
	}
	upd := `{"name":"Maj","accessibility":3,"viewerLimit":1,"bitrate":1500000,"fps":15,"resolution":"360p"}`
	if got := qtCommand("update_stream", upd); got != "{}" {
		t.Fatalf("update_stream reponse = %q", got)
	}
	cfg, err = config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LastStream == nil || cfg.LastStream.Name != "Maj" || cfg.LastStream.FPS != 15 ||
		cfg.LastStream.Bitrate != 1_500_000 || cfg.LastStream.Resolution != "360p" ||
		cfg.LastStream.ViewerLimit != 1 || cfg.LastStream.Accessibility != 3 {
		t.Fatalf("lastStream apres update = %+v", cfg.LastStream)
	}
	state := stateFromSnapshot(native.Snapshot{}, router.preferences())
	b, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(b) {
		t.Fatalf("json etat invalide: %s", b)
	}
}
