package media

import (
	"errors"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	winmm                      = syscall.NewLazyDLL("winmm.dll")
	procWaveOutOpen            = winmm.NewProc("waveOutOpen")
	procWaveOutClose           = winmm.NewProc("waveOutClose")
	procWaveOutPrepareHeader   = winmm.NewProc("waveOutPrepareHeader")
	procWaveOutUnprepareHeader = winmm.NewProc("waveOutUnprepareHeader")
	procWaveOutWrite           = winmm.NewProc("waveOutWrite")
	procWaveOutReset           = winmm.NewProc("waveOutReset")
)

var (
	waveOutOpen = func(hwo *uintptr, format *waveFormatEx) uintptr {
		r, _, _ := procWaveOutOpen.Call(uintptr(unsafe.Pointer(hwo)), uintptr(waveMapper), uintptr(unsafe.Pointer(format)), 0, 0, 0) //nolint:gosec // appel Win32 waveOutOpen verifie, structures locales
		return r
	}
	waveOutClose = func(hwo uintptr) uintptr {
		r, _, _ := procWaveOutClose.Call(hwo)
		return r
	}
	waveOutPrepareHeader = func(hwo uintptr, hdr *waveHdr) uintptr {
		r, _, _ := procWaveOutPrepareHeader.Call(hwo, uintptr(unsafe.Pointer(hdr)), unsafe.Sizeof(*hdr)) //nolint:gosec // appel Win32 waveOutPrepareHeader verifie, structure locale
		return r
	}
	waveOutUnprepareHeader = func(hwo uintptr, hdr *waveHdr) uintptr {
		r, _, _ := procWaveOutUnprepareHeader.Call(hwo, uintptr(unsafe.Pointer(hdr)), unsafe.Sizeof(*hdr)) //nolint:gosec // appel Win32 waveOutUnprepareHeader verifie, structure locale
		return r
	}
	waveOutWrite = func(hwo uintptr, hdr *waveHdr) uintptr {
		r, _, _ := procWaveOutWrite.Call(hwo, uintptr(unsafe.Pointer(hdr)), unsafe.Sizeof(*hdr)) //nolint:gosec // appel Win32 waveOutWrite verifie, structure locale
		return r
	}
	waveOutReset = func(hwo uintptr) uintptr {
		r, _, _ := procWaveOutReset.Call(hwo)
		return r
	}
)

const (
	waveMapper          = 0xFFFFFFFF
	whdrDone            = 0x00000001
	waveErrStillPlaying = 33
)

type waveFormatEx struct {
	wFormatTag      uint16
	nChannels       uint16
	nSamplesPerSec  uint32
	nAvgBytesPerSec uint32
	nBlockAlign     uint16
	wBitsPerSample  uint16
	cbSize          uint16
}

type waveHdr struct {
	lpData          uintptr
	dwBufferLength  uint32
	dwBytesRecorded uint32
	dwUser          uintptr
	dwFlags         uint32
	dwLoops         uint32
	lpNext          uintptr
	reserved        uintptr
}

type pcmBuf struct {
	data []byte
	hdr  waveHdr
}

// Player joue du PCM s16le stereo 48 kHz via waveOut (WinMM).
type Player struct {
	mu     sync.Mutex
	hwo    uintptr
	open   bool
	silent bool
	active []*pcmBuf
}

func OpenPlayer() (*Player, error) {
	if AudioOutputSilenced() {
		return &Player{silent: true}, nil
	}
	p := &Player{}
	fmt := waveFormatEx{
		wFormatTag:      1, // PCM
		nChannels:       2,
		nSamplesPerSec:  48000,
		nAvgBytesPerSec: 192000,
		nBlockAlign:     4,
		wBitsPerSample:  16,
	}
	r1 := waveOutOpen(&p.hwo, &fmt)
	if r1 != 0 {
		return nil, errors.New("waveOutOpen a echoue")
	}
	p.open = true
	return p, nil
}

func (p *Player) Write(pcm []byte) {
	if p == nil || p.silent || len(pcm) < 4 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.open {
		return
	}
	// Recolter les buffers termines.
	kept := p.active[:0]
	for _, b := range p.active {
		if b.hdr.dwFlags&whdrDone != 0 {
			_ = waveOutUnprepareHeader(p.hwo, &b.hdr)
		} else {
			kept = append(kept, b)
		}
	}
	p.active = kept
	// Limiter la file (~6 buffers de 20 ms) pour borner la latence.
	if len(p.active) >= 8 {
		return
	}
	b := &pcmBuf{data: make([]byte, len(pcm))}
	copy(b.data, pcm)
	b.hdr.lpData = uintptr(unsafe.Pointer(&b.data[0])) //nolint:gosec // appel Win32 waveOutPrepareHeader verifie, buffer epingle
	b.hdr.dwBufferLength = uint32(len(b.data))         //nolint:gosec // taille PCM bornee par la file audio locale
	r := waveOutPrepareHeader(p.hwo, &b.hdr)
	if r != 0 {
		return
	}
	r = waveOutWrite(p.hwo, &b.hdr)
	if r != 0 {
		_ = waveOutUnprepareHeader(p.hwo, &b.hdr)
		return
	}
	p.active = append(p.active, b)
}

func (p *Player) Close() {
	if p == nil || p.silent {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.open {
		return
	}
	_ = waveOutReset(p.hwo)
	deadline := time.Now().Add(500 * time.Millisecond)
	for _, b := range p.active {
		for time.Now().Before(deadline) {
			if waveOutUnprepareHeader(p.hwo, &b.hdr) != waveErrStillPlaying {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	p.active = nil
	_ = waveOutClose(p.hwo)
	p.open = false
}
