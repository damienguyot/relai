//go:build windows

package perftest

import (
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	// unsafe est limite a l'adresse de variables int64 locales passees aux API
	// Win32 QueryPerformanceCounter/Frequency (pas de memoire partagee ni de cast
	// de pointeur arbitraire). Couvert par TestMeasureBatchedUsesHighResolutionClock.
	qpcOnce      sync.Once
	qpcFrequency uint64
	qpcCounter   = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryPerformanceCounter")
	qpcFreqProc  = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryPerformanceFrequency")
)

func initClock() {
	var freq int64
	r, _, _ := qpcFreqProc.Call(uintptr(unsafe.Pointer(&freq))) //nolint:gosec // appel Win32 QueryPerformanceFrequency verifie, pointeur local
	if r != 0 && freq > 0 {
		qpcFrequency = uint64(freq)
	}
}

// Now retourne un compteur haute resolution (QueryPerformanceCounter).
func Now() uint64 {
	qpcOnce.Do(initClock)
	if qpcFrequency == 0 {
		return uint64(time.Now().UnixNano())
	}
	var counter int64
	_, _, _ = qpcCounter.Call(uintptr(unsafe.Pointer(&counter))) //nolint:gosec // appel Win32 QueryPerformanceCounter verifie, pointeur local
	return uint64(counter)                                       //nolint:gosec // compteur QPC non negatif
}

// Since convertit l'ecart entre start et maintenant en duree.
func Since(start uint64) time.Duration { return Between(start, Now()) }

// Between convertit l'ecart entre deux compteurs en duree.
func Between(start, end uint64) time.Duration {
	if end < start {
		return 0
	}
	delta := end - start
	if qpcFrequency == 0 {
		return time.Duration(int64(delta)) //nolint:gosec // delta QPC non negatif
	}
	freq := qpcFrequency
	sec := delta / freq
	rem := delta % freq
	return time.Duration(sec)*time.Second + time.Duration(rem)*time.Second/time.Duration(freq) //nolint:gosec // secondes et reste QPC non negatifs
}
