package media

import (
	"encoding/binary"
	"testing"
)

func putS16(buf []byte, vals ...int16) {
	for i, v := range vals {
		binary.LittleEndian.PutUint16(buf[i*2:], uint16(v)) //nolint:gosec // conversion de valeur de fixture de test bornee
	}
}

func readS16(buf []byte, i int) int16 {
	return int16(binary.LittleEndian.Uint16(buf[i*2:])) //nolint:gosec // conversion de valeur de fixture de test bornee
}

func TestApplyGainVolume(t *testing.T) {
	buf := make([]byte, 8)
	putS16(buf, 1000, -1000, 32767, -32768)
	applyGain(buf, 50)
	if got := []int16{readS16(buf, 0), readS16(buf, 1), readS16(buf, 2), readS16(buf, 3)}; got[0] != 500 || got[1] != -500 || got[2] != 16383 || got[3] != -16384 {
		t.Fatalf("gain 50 = %v", got)
	}
	applyGain(buf, 0)
	for i := range 4 {
		if readS16(buf, i) != 0 {
			t.Fatalf("gain 0 laisse %d a l'index %d", readS16(buf, i), i)
		}
	}
	putS16(buf, 123, -456, 789, -1000)
	orig := append([]byte(nil), buf...)
	applyGain(buf, 100)
	if string(buf) != string(orig) {
		t.Fatalf("gain 100 modifie le PCM")
	}
}

func TestManagerAudioVolume(t *testing.T) {
	m := New(Options{Logger: discardLogger()})
	if v := m.AudioVolume(); v != 100 {
		t.Fatalf("volume initial = %d", v)
	}
	if s := m.Snapshot(); s.AudioVolume != 100 {
		t.Fatalf("snapshot volume = %d", s.AudioVolume)
	}
	m.SetAudioVolume(-5)
	if v := m.AudioVolume(); v != 0 {
		t.Fatalf("volume apres -5 = %d", v)
	}
	m.SetAudioVolume(250)
	if v := m.AudioVolume(); v != 100 {
		t.Fatalf("volume apres 250 = %d", v)
	}
	m.SetAudioVolume(37)
	if s := m.Snapshot(); s.AudioVolume != 37 {
		t.Fatalf("snapshot volume = %d", s.AudioVolume)
	}
}
