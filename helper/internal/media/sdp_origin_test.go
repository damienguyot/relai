package media

import (
	"strings"
	"testing"

	"github.com/pion/webrtc/v4"
)

func TestAlignAnswerOriginCopiesOfferVersion(t *testing.T) {
	offer := "v=0\r\no=- 7686141164113936046 3 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\n"
	answer := "v=0\r\no=- 6158523948148198713 1798012600 IN IP4 0.0.0.0\r\ns=-\r\nt=0 0\r\nm=video 9 UDP/TLS/RTP/SAVPF 96\r\n"
	got := alignAnswerOrigin(answer, offer)
	want := "v=0\r\no=- 7686141164113936046 3 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\nm=video 9 UDP/TLS/RTP/SAVPF 96\r\n"
	if got != want {
		t.Fatalf("answer alignee =\n%q\nattendu\n%q", got, want)
	}
	if !strings.HasSuffix(got, "m=video 9 UDP/TLS/RTP/SAVPF 96\r\n") {
		t.Fatalf("reste de la reponse modifie: %q", got)
	}
}

func TestAlignAnswerOriginKeepsLFAndOtherLines(t *testing.T) {
	offer := "v=0\no=- 42 7 IN IP4 0.0.0.0\ns=-\n"
	answer := "v=0\no=- 99 1798000000 IN IP4 0.0.0.0\nm=audio 9 UDP/TLS/RTP/SAVPF 111\n"
	got := alignAnswerOrigin(answer, offer)
	want := "v=0\no=- 42 7 IN IP4 0.0.0.0\nm=audio 9 UDP/TLS/RTP/SAVPF 111\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestAlignAnswerOriginUnchangedWithoutOrigin(t *testing.T) {
	answer := "v=0\no=- 1 2 IN IP4 0.0.0.0\ns=-\n"
	if got := alignAnswerOrigin(answer, "v=0\ns=-\n"); got != answer {
		t.Fatalf("sans o= offre, got %q", got)
	}
	if got := alignAnswerOrigin("v=0\ns=-\n", "v=0\no=- 1 2 IN IP4 0.0.0.0\n"); got != "v=0\ns=-\n" {
		t.Fatalf("sans o= reponse, got %q", got)
	}
}

func TestPublishOfferSectionsAreSendOnly(t *testing.T) {
	m := New(Options{Logger: discardLogger(), NoNetwork: true})
	pc, err := m.newPublishPC("vp8")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pc.Close() }()
	info := videoCodecInfoFor("vp8")
	vt, _ := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: info.Mime, ClockRate: 90000, SDPFmtpLine: info.Fmtp}, "video", "relai")
	at, _ := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: opusFmtp}, "audio", "relai")
	if _, err := addSendOnlyTrack(pc, vt); err != nil {
		t.Fatal(err)
	}
	if _, err := addSendOnlyTrack(pc, at); err != nil {
		t.Fatal(err)
	}
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	// Pas de SetLocalDescription/gather : aucun socket UDP en test.
	sdp := offer.SDP
	if strings.Contains(sdp, "a=sendrecv") {
		t.Fatalf("offre publieur contient sendrecv:\n%s", sdp)
	}
	if n := strings.Count(sdp, "a=sendonly"); n != 2 {
		t.Fatalf("offre publieur sendonly = %d, attendu 2:\n%s", n, sdp)
	}
	if strings.Index(sdp, "m=video 9") > strings.Index(sdp, "m=audio 9") {
		t.Fatalf("video doit preceder audio:\n%s", sdp)
	}
}
