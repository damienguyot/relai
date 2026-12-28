package media

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func ffmpegForTest(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "bin", "ffmpeg.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		if lp, e := exec.LookPath("ffmpeg"); e == nil {
			return lp
		}
		t.Skip("ffmpeg.exe absent (helper/bin/ffmpeg.exe)")
	}
	return p
}

// writeOggOpusAsync ecrit l'en-tete Opus et les paquets dans le decodeur sans
// bloquer le lecteur de stdout : ffmpeg peut remplir le tube de sortie (4 Kio
// sous Windows) avant d'avoir consomme toute l'entree, ce qui interbloque un
// envoi synchrone suivi d'un io.ReadAll.
func writeOggOpusAsync(dec *childProc, packets [][]byte) <-chan error {
	errCh := make(chan error, 1)
	go func() {
		defer func() { _ = dec.stdin.Close() }()
		ow := newOggWriter(dec.stdin)
		if err := ow.writeOpusHeader(); err != nil {
			errCh <- err
			return
		}
		var granule uint64
		for _, p := range packets {
			granule += 960
			if err := ow.writePage(0, granule, p); err != nil {
				errCh <- err
				return
			}
		}
		errCh <- nil
	}()
	return errCh
}

func TestOpusOggRoundTrip(t *testing.T) {
	t.Parallel()
	ff := ffmpegForTest(t)
	ctx := context.Background()

	// 0,5 s de sinus 440 Hz, stereo 48 kHz s16le (amplitude 6000).
	const frames = 24000
	pcm := make([]byte, frames*4)
	for i := range frames {
		v := int16(6000 * math.Sin(2*math.Pi*440*float64(i)/48000))
		binary.LittleEndian.PutUint16(pcm[i*4:], uint16(v))   //nolint:gosec // conversion de valeur de fixture de test bornee
		binary.LittleEndian.PutUint16(pcm[i*4+2:], uint16(v)) //nolint:gosec // conversion de valeur de fixture de test bornee
	}

	enc, err := startOpusEncode(ctx, ff, 96)
	if err != nil {
		t.Fatalf("encode start: %v", err)
	}
	defer enc.stop()
	go func() {
		_, _ = enc.stdin.Write(pcm)
		_ = enc.stdin.Close()
	}()
	or := newOggReader(enc.stdout, 2)
	var packets [][]byte
	for {
		pkt, err := or.nextPacket()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("lecture ogg encode: %v", err)
		}
		packets = append(packets, pkt)
	}
	if len(packets) < 10 {
		t.Fatalf("paquets Opus attendus >= 10, obtenu %d", len(packets))
	}
	enc.stop()

	// Decodage : on re-emballe les paquets dans un Ogg et on lit le PCM.
	dec, err := startOpusDecode(ctx, ff)
	if err != nil {
		t.Fatalf("decode start: %v", err)
	}
	defer dec.stop()
	writeErr := writeOggOpusAsync(dec, packets)
	out, err := io.ReadAll(dec.stdout)
	if err != nil {
		t.Fatalf("lecture PCM decode: %v", err)
	}
	if err := <-writeErr; err != nil {
		t.Fatalf("ecriture Ogg Opus: %v", err)
	}
	dec.stop()
	if len(out) < 48000 {
		t.Fatalf("PCM decode trop court: %d octets", len(out))
	}
	var sum float64
	n := len(out) / 2
	for i := range n {
		v := int16(binary.LittleEndian.Uint16(out[i*2:])) //nolint:gosec // conversion de valeur de fixture de test bornee
		sum += float64(v) * float64(v)
	}
	rms := math.Sqrt(sum / float64(n))
	t.Logf("Opus: %d paquets, %d octets PCM decode, RMS=%.0f", len(packets), len(out), rms)
	if rms < 1000 {
		t.Fatalf("signal decode trop faible (RMS %.0f)", rms)
	}
}
