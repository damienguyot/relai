package media

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
)

func TestAudioPlaybackDoesNotRespawnDecoderAfterPlayerFailure(t *testing.T) {
	exe := testHelperExe(t)
	t.Setenv("RELAI_TEST_HELPER_MODE", "ffmpeg-decode")
	origOpenPlayer := openAudioPlayer
	t.Cleanup(func() { openAudioPlayer = origOpenPlayer })

	calls := 0
	openAudioPlayer = func() (*Player, error) {
		calls++
		return nil, errors.New("pas de sortie audio")
	}
	ap := newAudioPlayback(new(atomic.Int32))
	for range 20 {
		ap.writePacket(context.Background(), exe, []byte{1, 2, 3})
	}
	ap.close()
	if calls != 1 {
		t.Fatalf("openAudioPlayer appele %d fois, attendu 1 (pas de relance par paquet)", calls)
	}
}
