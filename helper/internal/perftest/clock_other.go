//go:build !windows

package perftest

import "time"

// Now retourne l'horloge monotone en nanosecondes.
func Now() uint64 { return uint64(time.Now().UnixNano()) }

// Since convertit l'ecart entre start et maintenant en duree.
func Since(start uint64) time.Duration { return Between(start, Now()) }

// Between convertit l'ecart entre deux compteurs en duree.
func Between(start, end uint64) time.Duration {
	if end < start {
		return 0
	}
	return time.Duration(int64(end - start))
}
