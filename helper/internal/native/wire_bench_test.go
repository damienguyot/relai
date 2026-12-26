package native

import (
	"testing"
)

const benchClientLine = `notifyclientupdated clid=25 client_nickname=Bob client_unique_identifier=abc\sdef\sghi client_is_streaming=1 client_away=0 client_input_muted=0 client_output_muted=0 client_is_recording=0 return_code=0`

const benchStreamStartedLine = `notifystreamstarted clid=25 id=11111111-1111-4111-8111-111111111111 name=Demo\sstream type=3 access=1 mode=1 bitrate=50880 viewer_limit=0 audio=1 return_code=777`

const benchPacket = `notifyclientupdated clid=25 client_is_streaming=1 return_code=0` + "\n" +
	`notifystreaminfo id=11111111-1111-4111-8111-111111111111 clid=25 name=Demo\sstream type=3 return_code=0` + "\n" +
	`notifystreamsignaling id=11111111-1111-4111-8111-111111111111 clid=25 json={\"cmd\":\"iceCandidate\",\"args\":{\"candidate\":\"candidate:1 1 UDP 2122252543 192.0.2.20 51234 typ host\",\"sdpMid\":\"0\",\"sdpMLineIndex\":0}} return_code=0`

var (
	benchSinkName   string
	benchSinkParams map[string]string
	benchSinkLines  []string
	benchSinkStr    string
)

func BenchmarkParseLineClientUpdate(b *testing.B) {
	b.ReportAllocs()
	for range b.N {
		benchSinkName, benchSinkParams = parseLine(benchClientLine)
	}
}

func BenchmarkParseLineStreamStarted(b *testing.B) {
	b.ReportAllocs()
	for range b.N {
		benchSinkName, benchSinkParams = parseLine(benchStreamStartedLine)
	}
}

func BenchmarkSplitLinesPacket(b *testing.B) {
	b.ReportAllocs()
	for range b.N {
		benchSinkLines = splitLines(benchPacket)
	}
}

func BenchmarkBuildCommandStreamSignaling(b *testing.B) {
	b.ReportAllocs()
	for range b.N {
		benchSinkStr = buildCommand("streamsignaling",
			[2]string{"id", "11111111-1111-4111-8111-111111111111"},
			[2]string{"clid", "25"},
			[2]string{"json", `{"cmd":"iceCandidate","args":{"candidate":"candidate:1 1 UDP 2122252543 192.0.2.20 51234 typ host","sdpMid":"0","sdpMLineIndex":0}}`},
		)
	}
}
