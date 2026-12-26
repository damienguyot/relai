//go:build real_audio

package media

import (
	"bytes"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func parseSelfTestMetric(t *testing.T, output, key string) float64 {
	t.Helper()
	for _, field := range strings.Fields(output) {
		if strings.HasPrefix(field, key+"=") {
			v, err := strconv.ParseFloat(strings.TrimPrefix(field, key+"="), 64)
			if err != nil {
				t.Fatalf("%s invalide dans %q: %v", key, output, err)
			}
			return v
		}
	}
	t.Fatalf("%s absent de la sortie: %q", key, output)
	return 0
}

// TestRealAudioLoopbackSelfTest valide la capture WASAPI process loopback sans
// aucun son audible : relai-audio mute le point de rendu par defaut avant de
// jouer le ton synthetique, verifie que le mute est actif, capture en mode
// inclus puis exclu, et restaure l'etat de mute initial dans tous les cas.
func TestRealAudioLoopbackSelfTest(t *testing.T) {
	exe := requireRealAudioExe(t)
	cmd := exec.Command(exe, "--self-test-loopback", "--duration-ms", "400")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("autotest loopback audio: %v\n%s", err, stderr.String())
	}
	out := stderr.String()
	rmsIn := parseSelfTestMetric(t, out, "rms_in")
	rmsEx := parseSelfTestMetric(t, out, "rms_ex")
	pcmIn := parseSelfTestMetric(t, out, "pcm_in")
	if rmsIn < 500 || pcmIn < 48000 {
		t.Fatalf("capture incluse insuffisante: rms_in=%.1f pcm_in=%.0f\n%s", rmsIn, pcmIn, out)
	}
	if rmsEx >= 100 || rmsEx*8 >= rmsIn {
		t.Fatalf("exclusion insuffisante: rms_in=%.1f rms_ex=%.1f\n%s", rmsIn, rmsEx, out)
	}
	t.Logf("loopback WASAPI: rms_in=%.1f rms_ex=%.1f pcm_in=%.0f", rmsIn, rmsEx, pcmIn)
}
