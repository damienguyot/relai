package desktop

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// dxgi.go resout l'index de sortie DXGI (utilise par ddagrab) a partir du
// HMONITOR d'un moniteur. L'enumeration reproduit celle de FFmpeg : un device
// D3D11 par defaut, son IDXGIAdapter, puis IDXGIAdapter::EnumOutputs.

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type comOut struct {
	ptr unsafe.Pointer
}

var iidIDXGIDevice = comGUID{
	Data1: 0x54ec77fa, Data2: 0x1377, Data3: 0x44e6,
	Data4: [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c},
}

type dxgiOutputDesc struct {
	DeviceName        [32]uint16
	Left              int32
	Top               int32
	Right             int32
	Bottom            int32
	AttachedToDesktop int32
	Rotation          uint32
	Monitor           uintptr
}

var (
	d3d11DLL           = windows.NewLazySystemDLL("d3d11.dll")
	pD3D11CreateDevice = d3d11DLL.NewProc("D3D11CreateDevice")
)

const (
	comReleaseMethod       = 2
	dxgiDeviceGetAdapter   = 7
	dxgiAdapterEnumOutputs = 7
	dxgiOutputGetDesc      = 7
	d3d11DriverTypeHW      = 1
	d3d11SDKVersion        = 7
)

func comCall(obj unsafe.Pointer, method int, args ...uintptr) uintptr {
	if obj == nil {
		return 0x80004003 // E_POINTER
	}
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(method)*unsafe.Sizeof(uintptr(0))))
	callArgs := make([]uintptr, 0, len(args)+1)
	callArgs = append(callArgs, uintptr(obj))
	callArgs = append(callArgs, args...)
	r, _, _ := syscall.SyscallN(fn, callArgs...)
	return r
}

func hresultFailed(r uintptr) bool {
	return int32(r) < 0 //nolint:gosec // HRESULT reinterpreté en int32 comme dans l API Win32
}

func d3d11CreateDefaultDevice() (unsafe.Pointer, bool) {
	if err := pD3D11CreateDevice.Find(); err != nil {
		return nil, false
	}
	out := new(comOut)
	r, _, _ := pD3D11CreateDevice.Call(
		0,
		d3d11DriverTypeHW,
		0,
		0,
		0,
		0,
		d3d11SDKVersion,
		uintptr(unsafe.Pointer(out)), //nolint:gosec // appel Win32 D3D11CreateDevice verifie, structure locale
		0,
		0,
	)
	if hresultFailed(r) || out.ptr == nil {
		return nil, false
	}
	return out.ptr, true
}

// findDXGIOutputIndex retrouve l'index de sortie correspondant au HMONITOR
// dans la liste ordonnee des sorties DXGI d'un adaptateur.
func findDXGIOutputIndex(monitors []uint64, hmonitor uint64) (int, bool) {
	if hmonitor == 0 {
		return 0, false
	}
	for i, m := range monitors {
		if m == hmonitor {
			return i, true
		}
	}
	return 0, false
}

// resolveDXGIOutput interroge DXGI pour l'adaptateur du device D3D11 par
// defaut et renvoie l'index de sortie dont le HMONITOR correspond.
func resolveDXGIOutput(hmonitor uint64) (int, bool) {
	if hmonitor == 0 {
		return 0, false
	}
	device, ok := d3d11CreateDefaultDevice()
	if !ok {
		return 0, false
	}
	defer comCall(device, comReleaseMethod)
	dxgiOut := new(comOut)
	riid := iidIDXGIDevice
	if hresultFailed(comCall(device, 0, uintptr(unsafe.Pointer(&riid)), uintptr(unsafe.Pointer(dxgiOut)))) || dxgiOut.ptr == nil { //nolint:gosec // appel COM Win32 verifie, structures locales
		return 0, false
	}
	dxgi := dxgiOut.ptr
	defer comCall(dxgi, comReleaseMethod)
	adapterOut := new(comOut)
	if hresultFailed(comCall(dxgi, dxgiDeviceGetAdapter, uintptr(unsafe.Pointer(adapterOut)))) || adapterOut.ptr == nil { //nolint:gosec // appel COM Win32 verifie, structures locales
		return 0, false
	}
	adapter := adapterOut.ptr
	defer comCall(adapter, comReleaseMethod)
	monitors := make([]uint64, 0, 4)
	for idx := range 64 {
		outputOut := new(comOut)
		if hresultFailed(comCall(adapter, dxgiAdapterEnumOutputs, uintptr(idx), uintptr(unsafe.Pointer(outputOut)))) || outputOut.ptr == nil { //nolint:gosec // appel COM Win32 verifie, structures locales
			break
		}
		output := outputOut.ptr
		desc := new(dxgiOutputDesc)
		if !hresultFailed(comCall(output, dxgiOutputGetDesc, uintptr(unsafe.Pointer(desc)))) { //nolint:gosec // appel COM Win32 verifie, structures locales
			monitors = append(monitors, uint64(desc.Monitor))
		}
		comCall(output, comReleaseMethod)
	}
	return findDXGIOutputIndex(monitors, hmonitor)
}
