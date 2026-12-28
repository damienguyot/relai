package media

import (
	"errors"
	"fmt"
	"sync"
	"syscall"
	"unsafe"
)

type nativeVideoConfig struct {
	OutputIdx    int32
	FPS          int32
	Bitrate      int32
	TargetWidth  int32
	TargetHeight int32
	DrawMouse    int32
	Debug        int32
}

type nativeVideoStats struct {
	Captured          uint64
	Encoded           uint64
	Dropped           uint64
	BufferNotWritable uint64
	CaptureSkipped    uint64
	Width             int32
	Height            int32
	FPS               int32
}

type nativeVideoAPI struct {
	dll            *syscall.DLL
	create         *syscall.Proc
	start          *syscall.Proc
	stop           *syscall.Proc
	destroy        *syscall.Proc
	readFrame      *syscall.Proc
	getStats       *syscall.Proc
	getCaptureSize *syscall.Proc
	lastError      *syscall.Proc
}

var (
	nativeVideoOnce sync.Once
	nativeVideoLib  *nativeVideoAPI
	nativeVideoErr  error
)

func loadNativeVideoAPI() (*nativeVideoAPI, error) {
	nativeVideoOnce.Do(func() {
		path := findTool("relai-video.dll")
		if path == "" {
			nativeVideoErr = errors.New("relai-video.dll introuvable")
			return
		}
		dll, err := syscall.LoadDLL(path)
		if err != nil {
			nativeVideoErr = fmt.Errorf("chargement relai-video.dll: %w", err)
			return
		}
		api := &nativeVideoAPI{dll: dll}
		procs := []struct {
			name string
			dst  **syscall.Proc
		}{
			{"rv_create", &api.create},
			{"rv_start", &api.start},
			{"rv_stop", &api.stop},
			{"rv_destroy", &api.destroy},
			{"rv_read_frame", &api.readFrame},
			{"rv_get_stats", &api.getStats},
			{"rv_get_capture_size", &api.getCaptureSize},
			{"rv_last_error", &api.lastError},
		}
		for _, p := range procs {
			proc, err := dll.FindProc(p.name)
			if err != nil {
				nativeVideoErr = fmt.Errorf("symbole %s absent de relai-video.dll: %w", p.name, err)
				return
			}
			*p.dst = proc
		}
		nativeVideoLib = api
	})
	return nativeVideoLib, nativeVideoErr
}

type nativeVideo struct {
	api     *nativeVideoAPI
	handle  uintptr
	readBuf []byte
	closed  bool
	closeMu sync.Mutex
}

func newNativeVideo(cfg nativeVideoConfig) (*nativeVideo, error) {
	api, err := loadNativeVideoAPI()
	if err != nil {
		return nil, err
	}
	r1, _, _ := syscall.SyscallN(api.create.Addr(), uintptr(unsafe.Pointer(&cfg))) //nolint:gosec // appel syscall relai-video verifie, config par pointeur
	handle := r1
	if handle == 0 {
		return nil, errors.New("rv_create a echoue")
	}
	return &nativeVideo{
		api:     api,
		handle:  handle,
		readBuf: make([]byte, 8*1024*1024),
	}, nil
}

func (n *nativeVideo) lastError() string {
	if n == nil || n.api == nil || n.handle == 0 {
		return ""
	}
	buf := make([]byte, 256)
	r1, _, _ := syscall.SyscallN(n.api.lastError.Addr(), n.handle,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))) //nolint:gosec // appel syscall relai-video verifie, buffer local
	if int32(r1) != 0 { //nolint:gosec // retour BOOL Win32 reinterpreté en int32
		return ""
	}
	for i, b := range buf {
		if b == 0 {
			return string(buf[:i])
		}
	}
	return string(buf)
}

func (n *nativeVideo) start() error {
	if n == nil || n.handle == 0 {
		return errors.New("relai-video non initialise")
	}
	r1, _, _ := syscall.SyscallN(n.api.start.Addr(), n.handle)
	if int32(r1) != 0 { //nolint:gosec // retour BOOL Win32 reinterpreté en int32
		if msg := n.lastError(); msg != "" {
			return errors.New(msg)
		}
		return errors.New("rv_start a echoue")
	}
	return nil
}

func (n *nativeVideo) stop() {
	if n == nil || n.handle == 0 {
		return
	}
	_, _, _ = syscall.SyscallN(n.api.stop.Addr(), n.handle)
}

func (n *nativeVideo) destroy() {
	if n == nil {
		return
	}
	n.closeMu.Lock()
	defer n.closeMu.Unlock()
	if n.closed || n.handle == 0 {
		return
	}
	n.closed = true
	_, _, _ = syscall.SyscallN(n.api.destroy.Addr(), n.handle)
	n.handle = 0
}

func (n *nativeVideo) readFrame(timeoutMs int) ([]byte, error) {
	if n == nil || n.handle == 0 {
		return nil, errors.New("relai-video ferme")
	}
	r1, _, _ := syscall.SyscallN(n.api.readFrame.Addr(), n.handle,
		uintptr(unsafe.Pointer(&n.readBuf[0])), uintptr(len(n.readBuf)), uintptr(timeoutMs)) //nolint:gosec // appel syscall relai-video verifie, buffer local
	ret := int32(r1) //nolint:gosec // retour de taille relai-video reinterpreté en int32
	if ret > 0 {
		return n.readBuf[:ret], nil
	}
	if ret == 0 {
		return nil, nil
	}
	if ret == -2 {
		return nil, errors.New("trame encodee plus grande que le tampon relai-video")
	}
	return nil, errors.New("relai-video ferme")
}

func (n *nativeVideo) stats() nativeVideoStats {
	var st nativeVideoStats
	if n == nil || n.handle == 0 {
		return st
	}
	_, _, _ = syscall.SyscallN(n.api.getStats.Addr(), n.handle, uintptr(unsafe.Pointer(&st))) //nolint:gosec // appel syscall relai-video verifie, structure locale
	return st
}

func (n *nativeVideo) captureSize() (int, int) {
	var w, h int32
	if n == nil || n.handle == 0 {
		return 0, 0
	}
	r1, _, _ := syscall.SyscallN(n.api.getCaptureSize.Addr(), n.handle,
		uintptr(unsafe.Pointer(&w)), uintptr(unsafe.Pointer(&h))) //nolint:gosec // appel syscall relai-video verifie, pointeurs locaux
	if int32(r1) != 0 { //nolint:gosec // retour BOOL Win32 reinterpreté en int32
		return 0, 0
	}
	return int(w), int(h)
}
