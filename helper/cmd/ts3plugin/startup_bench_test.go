package main

import (
	"testing"

	"relai/helper/internal/config"
)

func BenchmarkStartupRouterInit(b *testing.B) {
	dir := b.TempDir()
	if err := config.Save(dir, config.Config{ShareAudio: true, ExcludeTeamSpeak: true, Volume: 75}); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if newHostRouter(dir) == nil {
			b.Fatal("routeur nil")
		}
	}
}
