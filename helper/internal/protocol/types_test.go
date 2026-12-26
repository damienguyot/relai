package protocol

import "testing"

func TestPublishSourceRelaiType(t *testing.T) {
	cases := []struct {
		source PublishSource
		want   int
	}{
		{PublishSourceScreen, 2},
		{PublishSourceWindow, 3},
		{PublishSourceCamera, 1},
		{"", 2},
		{"inconnu", 2},
	}
	for _, tc := range cases {
		if got := tc.source.RelaiType(); got != tc.want {
			t.Errorf("PublishSource(%q).RelaiType() = %d, attendu %d", tc.source, got, tc.want)
		}
	}
	if PublishSourceScreen != "screen" || PublishSourceWindow != "window" || PublishSourceCamera != "camera" {
		t.Fatal("constantes PublishSource modifiees")
	}
}
