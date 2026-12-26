package main

import "testing"

func TestTS3WaveVolumeWithoutSDK(t *testing.T) {
	db, ok := ts3WaveVolumeDb()
	if ok || db != 0 {
		t.Fatalf("sans SDK TS3: db=%v ok=%v", db, ok)
	}
}
