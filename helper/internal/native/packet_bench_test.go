package native

import "testing"

const benchNoopPacket = `notifyclientupdated clid=25 client_nickname=alpha client_is_away=0 client_input_muted=0 return_code=0` + "\n" +
	`notifyclientupdated clid=26 client_nickname=bravo client_is_away=0 client_output_muted=0 return_code=0` + "\n" +
	`notifyclientupdated clid=27 client_nickname=charlie client_is_away=0 client_is_recording=0 return_code=0`

const benchNoopBatchedPacket = `notifyclientupdated clid=25 client_nickname=alpha client_is_away=0 client_input_muted=0 return_code=0|` +
	`clid=26 client_nickname=bravo client_is_away=0 client_output_muted=0 return_code=0|` +
	`clid=27 client_nickname=charlie client_is_away=0 client_is_recording=0 return_code=0`

func newBenchmarkApp() *App {
	return New(Options{})
}

func BenchmarkOnPacketNoop(b *testing.B) {
	a := newBenchmarkApp()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		a.OnPacket(benchNoopPacket)
	}
}

func BenchmarkOnPacketBatchedNoop(b *testing.B) {
	a := newBenchmarkApp()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		a.OnPacket(benchNoopBatchedPacket)
	}
}
