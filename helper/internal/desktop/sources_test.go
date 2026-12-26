package desktop

import "testing"

func TestMonitorSourcesSortAndLabel(t *testing.T) {
	entries := []monitorEntry{
		{device: `\\.\DISPLAY2`, num: 2, left: -1920, top: 0, width: 1920, height: 1080},
		{device: `\\.\DISPLAY1`, num: 1, primary: true, left: 0, top: 0, width: 1920, height: 1080},
		{device: `\\.\DISPLAY5`, num: 5, left: -1746, top: -2160, width: 3840, height: 2160},
	}
	got := monitorSourcesFromEntries(entries)
	if len(got) != 3 {
		t.Fatalf("moniteurs = %d", len(got))
	}
	wantLabels := []string{
		"Ecran 1 (principal) - 1920x1080",
		"Ecran 2 - 1920x1080",
		"Ecran 5 - 3840x2160",
	}
	for i, want := range wantLabels {
		if got[i].Label != want {
			t.Fatalf("label[%d] = %q, attendu %q", i, got[i].Label, want)
		}
	}
	src := got[2].Source
	if src.Kind != "monitor" || src.Left != -1746 || src.Top != -2160 || src.Width != 3840 || src.Height != 2160 {
		t.Fatalf("source moniteur = %+v", src)
	}
}

func TestDisplayNumber(t *testing.T) {
	cases := map[string]int{
		`\\.\DISPLAY1`:  1,
		`\\.\DISPLAY12`: 12,
		`\\.\DISPLAY`:   0,
		``:              0,
	}
	for in, want := range cases {
		if got := displayNumber(in); got != want {
			t.Fatalf("displayNumber(%q) = %d, attendu %d", in, got, want)
		}
	}
}
