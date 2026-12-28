// Enumeration des sources de partage Windows (moniteurs physiques et
// fenetres visibles). Aucune dependance UI : utilise par le pont Qt.
package desktop

import (
	"fmt"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"relai/helper/internal/media"
)

// MonitorOption est un moniteur proposable comme source de partage.
type MonitorOption struct {
	Label  string              `json:"label"`
	Source media.CaptureSource `json:"source"`
}

type rect struct {
	Left, Top, Right, Bottom int32
}

type monitorInfoEx struct {
	CbSize    uint32
	RcMonitor rect
	RcWork    rect
	DwFlags   uint32
	SzDevice  [32]uint16
}

type monitorEntry struct {
	device  string
	hmon    uint64
	num     int
	primary bool
	left    int
	top     int
	width   int
	height  int
}

type monitorSource struct {
	Label  string
	Source media.CaptureSource
}

var (
	user32 = windows.NewLazySystemDLL("user32.dll")

	pEnumDisplayMonitors          = user32.NewProc("EnumDisplayMonitors")
	pGetMonitorInfoW              = user32.NewProc("GetMonitorInfoW")
	pSetThreadDpiAwarenessContext = user32.NewProc("SetThreadDpiAwarenessContext")

	pIsWindowVisible     = user32.NewProc("IsWindowVisible")
	pIsIconic            = user32.NewProc("IsIconic")
	pGetWindowLongPtrW   = user32.NewProc("GetWindowLongPtrW")
	pGetWindowThreadPid  = user32.NewProc("GetWindowThreadProcessId")
	pGetWindowTextLength = user32.NewProc("GetWindowTextLengthW")
	pGetWindowTextW      = user32.NewProc("GetWindowTextW")
	pEnumWindows         = user32.NewProc("EnumWindows")
)

// dpiAwarenessContextPerMonitorV2 = -4 (pseudo-handle).
const (
	dpiAwarenessContextPerMonitorV2 = ^uintptr(3)
	wsExToolWindow                  = 0x00000080
)

// MonitorSources enumere les moniteurs physiques (coordonnees PerMonitorV2).
func MonitorSources() []MonitorOption {
	list := listMonitorSources()
	out := make([]MonitorOption, 0, len(list))
	for _, m := range list {
		out = append(out, MonitorOption(m))
	}
	return out
}

// WindowTitles enumere les fenetres visibles partageables (hors processus
// courant, fenetres d'outils et fenetres sans titre).
func WindowTitles() []string {
	ownPID := uint32(os.Getpid()) //nolint:gosec // PID Windows tient dans uint32 (DWORD)
	titles := make([]string, 0, 32)
	cb := windows.NewCallback(func(hwnd, _ uintptr) uintptr {
		if len(titles) >= 80 {
			return 0
		}
		if v, _, _ := pIsWindowVisible.Call(hwnd); v == 0 {
			return 1
		}
		if v, _, _ := pIsIconic.Call(hwnd); v != 0 {
			return 1
		}
		ex, _, _ := pGetWindowLongPtrW.Call(hwnd, 0xFFFFFFEC) // GWL_EXSTYLE (-20)
		if ex&wsExToolWindow != 0 {
			return 1
		}
		var pid uint32
		_, _, _ = pGetWindowThreadPid.Call(hwnd, uintptr(unsafe.Pointer(&pid))) //nolint:gosec // appel Win32 GetWindowThreadProcessId verifie, pointeur local
		if pid == ownPID {
			return 1
		}
		n, _, _ := pGetWindowTextLength.Call(hwnd)
		if n == 0 || n > 400 {
			return 1
		}
		buf := make([]uint16, n+2)
		_, _, _ = pGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1) //nolint:gosec // appel Win32 GetWindowTextW verifie, buffer local
		title := windows.UTF16ToString(buf)
		if title == "" || title == "Program Manager" || title == "Relai" || title == "relai" || title == "RelaiRegieWindow" || title == "relaiRegieWindow" {
			return 1
		}
		titles = append(titles, title)
		return 1
	})
	_, _, _ = pEnumWindows.Call(cb, 0)
	runtime.KeepAlive(cb)
	return titles
}

// listMonitorSources enumere les moniteurs en coordonnees physiques
// (PerMonitorV2), comme ffmpeg/gdigrab : necessaire avec des moniteurs a des
// echelles DPI differentes. Le tri met le principal en premier puis suit le
// numero de peripherique Windows.
// findMonitorHandle retrouve le HMONITOR d'un moniteur par sa region.
// Si aucun rectangle ne correspond et qu'il n'y a qu'un seul moniteur,
// son handle est retourne (cas d'un changement de resolution avant partage).
func findMonitorHandle(list []monitorSource, left, top, width, height int) uint64 {
	for _, m := range list {
		s := m.Source
		if s.HMonitor != 0 && s.Left == left && s.Top == top && s.Width == width && s.Height == height {
			return s.HMonitor
		}
	}
	if len(list) == 1 {
		return list[0].Source.HMonitor
	}
	return 0
}

// findWindowHandleByTitle retrouve le HWND d'une fenetre visible non reduite
// a partir de son titre exact (meme filtre que WindowTitles).
func findWindowHandleByTitle(title string) uint64 {
	if strings.TrimSpace(title) == "" {
		return 0
	}
	var found uintptr
	cb := windows.NewCallback(func(hwnd, _ uintptr) uintptr {
		if v, _, _ := pIsWindowVisible.Call(hwnd); v == 0 {
			return 1
		}
		if v, _, _ := pIsIconic.Call(hwnd); v != 0 {
			return 1
		}
		n, _, _ := pGetWindowTextLength.Call(hwnd)
		if n == 0 || n > 400 {
			return 1
		}
		buf := make([]uint16, n+2)
		_, _, _ = pGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1) //nolint:gosec // appel Win32 GetWindowTextW verifie, buffer local
		if windows.UTF16ToString(buf) == title {
			found = hwnd
			return 0
		}
		return 1
	})
	_, _, _ = pEnumWindows.Call(cb, 0)
	runtime.KeepAlive(cb)
	return uint64(found)
}

// EnrichCaptureSource resout les handles Win32 non transportes par l'UI JSON
// (HMONITOR du moniteur partage, HWND de la fenetre choisie) pour gfxcapture,
// ainsi que l'index de sortie DXGI du moniteur pour ddagrab.
func EnrichCaptureSource(src media.CaptureSource) media.CaptureSource {
	switch src.Kind {
	case "window":
		if src.HWND == 0 && strings.TrimSpace(src.Title) != "" {
			src.HWND = findWindowHandleByTitle(src.Title)
		}
	case "monitor":
		if src.HMonitor == 0 {
			src.HMonitor = findMonitorHandle(listMonitorSources(), src.Left, src.Top, src.Width, src.Height)
		}
	case "screen":
		if src.HMonitor == 0 {
			list := listMonitorSources()
			if len(list) == 1 {
				src.HMonitor = list[0].Source.HMonitor
			}
		}
	}
	if (src.Kind == "monitor" || src.Kind == "screen") && src.HMonitor != 0 && !src.DXGIOutputSet {
		if idx, ok := resolveDXGIOutput(src.HMonitor); ok {
			src.DXGIOutput = idx
			src.DXGIOutputSet = true
		}
	}
	return src
}

func listMonitorSources() []monitorSource {
	var entries []monitorEntry
	enumerate := func() {
		cb := windows.NewCallback(func(hmon, _ uintptr, _ *rect, _ uintptr) uintptr {
			var mi monitorInfoEx
			mi.CbSize = uint32(unsafe.Sizeof(mi))
			r, _, _ := pGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi))) //nolint:gosec // appel Win32 GetMonitorInfoW verifie, structure locale
			if r == 0 {
				return 1
			}
			dev := windows.UTF16ToString(mi.SzDevice[:])
			entries = append(entries, monitorEntry{
				device:  dev,
				hmon:    uint64(hmon),
				num:     displayNumber(dev),
				primary: mi.DwFlags&1 != 0,
				left:    int(mi.RcMonitor.Left),
				top:     int(mi.RcMonitor.Top),
				width:   int(mi.RcMonitor.Right - mi.RcMonitor.Left),
				height:  int(mi.RcMonitor.Bottom - mi.RcMonitor.Top),
			})
			return 1
		})
		_, _, _ = pEnumDisplayMonitors.Call(0, 0, cb, 0)
		runtime.KeepAlive(cb)
	}
	restoreDpiContext(enumerate)
	return monitorSourcesFromEntries(entries)
}

func restoreDpiContext(fn func()) {
	if err := pSetThreadDpiAwarenessContext.Find(); err != nil {
		fn()
		return
	}
	prev, _, _ := pSetThreadDpiAwarenessContext.Call(dpiAwarenessContextPerMonitorV2)
	if prev != 0 {
		defer func() { _, _, _ = pSetThreadDpiAwarenessContext.Call(prev) }()
	}
	fn()
}

func displayNumber(device string) int {
	upper := strings.ToUpper(device)
	i := strings.LastIndex(upper, "DISPLAY")
	if i < 0 {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(upper[i+len("DISPLAY"):]))
	if err != nil {
		return 0
	}
	return n
}

func monitorSourcesFromEntries(entries []monitorEntry) []monitorSource {
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.primary != b.primary {
			return a.primary
		}
		if a.num != b.num {
			if a.num == 0 {
				return false
			}
			if b.num == 0 {
				return true
			}
			return a.num < b.num
		}
		if a.left != b.left {
			return a.left < b.left
		}
		return a.top < b.top
	})
	out := make([]monitorSource, 0, len(entries))
	for i, e := range entries {
		if e.width <= 0 || e.height <= 0 {
			continue
		}
		name := fmt.Sprintf("Ecran %d", e.num)
		if e.num <= 0 {
			name = fmt.Sprintf("Ecran %d", i+1)
		}
		if e.primary {
			name += " (principal)"
		}
		out = append(out, monitorSource{
			Label: fmt.Sprintf("%s - %dx%d", name, e.width, e.height),
			Source: media.CaptureSource{
				Kind:     "monitor",
				Left:     e.left,
				Top:      e.top,
				Width:    e.width,
				Height:   e.height,
				HMonitor: e.hmon,
			},
		})
	}
	return out
}
