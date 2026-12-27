package media

import "testing"

func TestParseDShowDevicesUnicodeLowercaseDoesNotPanic(t *testing.T) {
	output := "[dshow @ 000001] DirectShow video devices (some may be both audio and video)\n" +
		"  \"Cam\u0130\u0130\" (video)\n"
	got := parseDShowDevices(output)
	if len(got) != 1 || got[0] != "Cam\u0130\u0130" {
		t.Fatalf("cameras = %q", got)
	}
}
