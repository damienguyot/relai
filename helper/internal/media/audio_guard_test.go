package media

import "testing"

func TestAudioOutputSilencedEnv(t *testing.T) {
	cases := map[string]bool{
		"":       false,
		"0":      false,
		"false":  false,
		"1":      true,
		"true":   true,
		" TRUE ": true, //nolint:gocritic // cle volontairement espacee
		"yes":    true,
		"on":     true,
	}
	for value, want := range cases {
		t.Setenv("RELAI_TEST_NO_AUDIO", value)
		if got := AudioOutputSilenced(); got != want {
			t.Errorf("RELAI_TEST_NO_AUDIO=%q: got %v, want %v", value, got, want)
		}
	}
}

func TestOpenPlayerSilencedAvoidsWaveOut(t *testing.T) {
	t.Setenv("RELAI_TEST_NO_AUDIO", "1")
	orig := waveOutOpen
	t.Cleanup(func() { waveOutOpen = orig })
	called := false
	waveOutOpen = func(*uintptr, *waveFormatEx) uintptr {
		called = true
		return 1
	}
	p, err := OpenPlayer()
	if err != nil {
		t.Fatalf("OpenPlayer silencieux: %v", err)
	}
	p.Write([]byte{1, 2, 3, 4, 5, 6, 7, 8})
	p.Close()
	if called {
		t.Fatal("waveOutOpen appele malgre RELAI_TEST_NO_AUDIO=1")
	}
}
