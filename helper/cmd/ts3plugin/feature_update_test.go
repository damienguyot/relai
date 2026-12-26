package main

import (
	"encoding/json"
	"strings"
	"testing"

	"relai/helper/internal/config"
	"relai/helper/internal/native"
	"relai/helper/internal/protocol"
)

func TestStateFromSnapshotExposesPublishSettingsAndViewers(t *testing.T) {
	st := stateFromSnapshot(native.Snapshot{
		Connected:            true,
		PublishActive:        true,
		PublishName:          "Mon stream",
		PublishAccessibility: 2,
		PublishViewerLimit:   4,
		PublishBitrate:       3500000,
		PublishFPS:           60,
		PublishResolution:    "1080p",
		PublishCodec:         "h264",
		PublishHardware:      true,
		PublishAudio:         true,
		PublishDebug:         true,
		PublishViewers:       []string{"alice", "bob"},
		Streams:              []native.StreamItem{{ID: "s1", Label: "x", Name: "Flux", Streamer: "carol"}},
	}, config.Default())
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	for _, want := range []string{
		`"publishName":"Mon stream"`, `"publishAccessibility":2`, `"publishViewerLimit":4`,
		`"publishBitrate":3500000`, `"publishFps":60`, `"publishResolution":"1080p"`,
		`"publishCodec":"h264"`, `"publishHardware":true`, `"publishAudio":true`,
		`"publishDebug":true`,
		`"publishViewers":["alice","bob"]`, `"name":"Flux"`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("json etat sans %q: %s", want, js)
		}
	}
}

func TestStateFromSnapshotPublishArraysNeverNil(t *testing.T) {
	st := stateFromSnapshot(native.Snapshot{}, config.Default())
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"publishViewers":[]`) {
		t.Fatalf("publishViewers doit etre un tableau vide: %s", b)
	}
}

func TestQtUpdateStreamCommandStruct(t *testing.T) {
	var c qtUpdateStreamCmd
	raw := `{"name":"Nouveau","accessibility":2,"viewerLimit":5,"bitrate":1500000,"fps":15,"resolution":"720p","debug":true}`
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		t.Fatal(err)
	}
	if c.Name != "Nouveau" || c.Accessibility != 2 || c.ViewerLimit != 5 ||
		c.Bitrate != 1500000 || c.FPS != 15 || c.Resolution != "720p" ||
		c.Debug == nil || !*c.Debug {
		t.Fatalf("commande update_stream = %+v", c)
	}
	saved := router
	router = nil
	defer func() { router = saved }()
	if got := qtCommand("update_stream", raw); !strings.Contains(got, "error") {
		t.Fatalf("update_stream sans routeur = %q", got)
	}
	_ = protocol.UpdatePublishPayload{}
}
