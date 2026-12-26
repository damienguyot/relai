//go:build real

package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"math"
	"os/exec"
	"testing"
)

func realPCMRms(pcm []byte) float64 {
	n := len(pcm) / 2
	if n == 0 {
		return 0
	}
	var sum float64
	for i := 0; i < n; i++ {
		v := int16(binary.LittleEndian.Uint16(pcm[i*2:]))
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum / float64(n))
}

func TestRealRelaiAudioSyntheticPCM(t *testing.T) {
	exe := requireRealAudioExe(t)
	ff := requireRealFFmpeg(t)
	t.Setenv("RELAI_TEST_NO_AUDIO", "1")
	cmd := exec.Command(exe, "--self-test-pcm", "--duration-ms", "300")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	pcm, err := cmd.Output()
	if err != nil {
		t.Fatalf("relai-audio --self-test-pcm: %v (stderr=%s)", err, stderr.String())
	}
	if len(pcm) < 48000 {
		t.Fatalf("PCM synthetique trop court: %d octets (stderr=%s)", len(pcm), stderr.String())
	}
	if len(pcm)%4 != 0 {
		t.Fatalf("PCM non aligne sur stereo s16le: %d octets", len(pcm))
	}
	if rms := realPCMRms(pcm); rms < 2000 {
		t.Fatalf("RMS PCM synthetique trop faible: %.1f (stderr=%s)", rms, stderr.String())
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	enc, err := startOpusEncode(ctx, ff, 96)
	if err != nil {
		t.Fatalf("startOpusEncode: %v", err)
	}
	go func() {
		_, _ = enc.stdin.Write(pcm)
		_ = enc.stdin.Close()
	}()
	or := newOggReader(enc.stdout, 2)
	var packets [][]byte
	for {
		pkt, rerr := or.nextPacket()
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			t.Fatalf("Ogg Opus encode: %v", rerr)
		}
		packets = append(packets, pkt)
	}
	enc.stop()
	if len(packets) < 8 {
		t.Fatalf("paquets Opus insuffisants: %d", len(packets))
	}
	dec, err := startOpusDecode(ctx, ff)
	if err != nil {
		t.Fatalf("startOpusDecode: %v", err)
	}
	defer dec.stop()
	writeErr := writeOggOpusAsync(dec, packets)
	decoded, err := io.ReadAll(dec.stdout)
	if err != nil {
		t.Fatalf("PCM decode: %v", err)
	}
	if err := <-writeErr; err != nil {
		t.Fatalf("ecriture Ogg Opus: %v", err)
	}
	if rms := realPCMRms(decoded); rms < 1000 {
		t.Fatalf("RMS PCM decode trop faible: %.1f", rms)
	}
}

func TestRealRelaiAudioRejectsInvalidArguments(t *testing.T) {
	exe := requireRealAudioExe(t)
	cmd := exec.Command(exe, "--duration-ms", "100")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("relai-audio sans cible doit echouer, sortie=%s", out)
	}
	if !bytes.Contains(out, []byte("RELAI_AUDIO_ERROR")) {
		t.Fatalf("message d'erreur audio absent: %s", out)
	}
}
