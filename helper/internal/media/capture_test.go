package media

import (
	"reflect"
	"testing"
)

func TestVideoInputArgsMonitorRegion(t *testing.T) {
	got := videoInputArgs(CaptureSource{Kind: "monitor", Left: -1920, Top: 0, Width: 1920, Height: 1080}, 30)
	want := []string{
		"-f", "gdigrab", "-framerate", "30",
		"-offset_x", "-1920", "-offset_y", "0", "-video_size", "1920x1080",
		"-i", "desktop",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args = %q\nattendu %q", got, want)
	}
}

func TestVideoInputArgsHideCursor(t *testing.T) {
	got := videoInputArgs(CaptureSource{Kind: "monitor", Left: 0, Top: 0, Width: 1920, Height: 1080, HideCursor: true}, 30)
	want := []string{
		"-f", "gdigrab", "-framerate", "30", "-draw_mouse", "0",
		"-offset_x", "0", "-offset_y", "0", "-video_size", "1920x1080",
		"-i", "desktop",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("moniteur sans curseur = %q\nattendu %q", got, want)
	}
	all := videoInputArgs(CaptureSource{Kind: "screen", HideCursor: true}, 30)
	if !reflect.DeepEqual(all, []string{"-f", "gdigrab", "-framerate", "30", "-draw_mouse", "0", "-i", "desktop"}) {
		t.Fatalf("tous ecrans sans curseur = %q", all)
	}
	win := videoInputArgs(CaptureSource{Kind: "window", Title: "Bloc-notes", HideCursor: true}, 30)
	if !reflect.DeepEqual(win, []string{"-f", "gdigrab", "-framerate", "30", "-draw_mouse", "0", "-i", "title=Bloc-notes"}) {
		t.Fatalf("fenetre sans curseur = %q", win)
	}
	shown := videoInputArgs(CaptureSource{Kind: "screen"}, 30)
	for _, a := range shown {
		if a == "-draw_mouse" {
			t.Fatalf("draw_mouse present alors que le curseur est visible: %q", shown)
		}
	}
}

func TestVideoInputArgsGfxCapture(t *testing.T) {
	got := gfxCaptureInputArgs(CaptureSource{Kind: "monitor", HMonitor: 65537, HideCursor: true}, 30, 1920, 1080)
	want := []string{
		"-f", "lavfi", "-i",
		"gfxcapture=hmonitor=65537:max_framerate=30:capture_cursor=0:display_border=0:width=1920:height=1080:resize_mode=scale,hwdownload,format=bgra",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args gfx moniteur = %q\nattendu %q", got, want)
	}
	win := gfxCaptureInputArgs(CaptureSource{Kind: "window", HWND: 74565}, 60, 1280, 720)
	wantWin := []string{
		"-f", "lavfi", "-i",
		"gfxcapture=hwnd=74565:max_framerate=60:capture_cursor=1:display_border=0:width=1280:height=720:resize_mode=scale,hwdownload,format=bgra",
	}
	if !reflect.DeepEqual(win, wantWin) {
		t.Fatalf("args gfx fenetre = %q\nattendu %q", win, wantWin)
	}
	if gfxCaptureInputArgs(CaptureSource{Kind: "monitor"}, 30, 1920, 1080) != nil {
		t.Fatal("sans HMONITOR gfxcapture doit etre refuse")
	}
	if gfxCaptureInputArgs(CaptureSource{Kind: "window"}, 30, 1920, 1080) != nil {
		t.Fatal("sans HWND gfxcapture doit etre refuse")
	}
	if gfxCaptureInputArgs(CaptureSource{Kind: "screen"}, 30, 0, 0) != nil {
		t.Fatal("sans HMONITOR screen gfxcapture doit etre refuse")
	}
}

func TestDDAGrabInputArgs(t *testing.T) {
	src := CaptureSource{Kind: "monitor", HMonitor: 65537, DXGIOutput: 1, DXGIOutputSet: true, HideCursor: true}
	got := ddagrabInputArgs(src, 60)
	want := []string{
		"-f", "lavfi", "-i",
		"ddagrab=output_idx=1:framerate=60:draw_mouse=0:dup_frames=1:cpu_output=1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args ddagrab = %q\nattendu %q", got, want)
	}
	debug := ddagrabInputArgsDebug(src, 30, true)
	if !reflect.DeepEqual(debug, []string{"-f", "lavfi", "-i",
		"ddagrab=output_idx=1:framerate=30:draw_mouse=0:dup_frames=1:cpu_output=1,showinfo"}) {
		t.Fatalf("args ddagrab debug = %q", debug)
	}
	if ddagrabInputArgs(CaptureSource{Kind: "monitor", HMonitor: 65537}, 60) != nil {
		t.Fatal("sans index DXGI ddagrab doit etre refuse")
	}
	if ddagrabInputArgs(CaptureSource{Kind: "window", HWND: 74565, DXGIOutputSet: true}, 60) != nil {
		t.Fatal("ddagrab ne capture pas une fenetre")
	}
	if ddagrabInputArgs(CaptureSource{Kind: "test", DXGIOutputSet: true}, 60) != nil {
		t.Fatal("ddagrab refuse une source test")
	}
	screen := CaptureSource{Kind: "screen", DXGIOutput: 0, DXGIOutputSet: true}
	if out := ddagrabInputArgs(screen, 30); !reflect.DeepEqual(out, []string{"-f", "lavfi", "-i",
		"ddagrab=output_idx=0:framerate=30:draw_mouse=1:dup_frames=1:cpu_output=1"}) {
		t.Fatalf("args ddagrab ecran = %q", out)
	}
}

func TestCaptureBackendChain(t *testing.T) {
	mon := CaptureSource{Kind: "monitor", HMonitor: 7}
	monDXGI := CaptureSource{Kind: "monitor", HMonitor: 7, DXGIOutput: 0, DXGIOutputSet: true}
	withFilters := func(names ...string) func(string, string) bool {
		set := map[string]bool{}
		for _, n := range names {
			set[n] = true
		}
		return func(_ string, name string) bool { return set[name] }
	}
	allFilters := withFilters("gfxcapture", "ddagrab")
	cases := []struct {
		name     string
		supports func(string, string) bool
		src      CaptureSource
		want     []captureBackend
	}{
		{"aucun filtre", withFilters(), monDXGI, []captureBackend{captureBackendGDIGrab}},
		{"moniteur sans dda", withFilters("gfxcapture"), monDXGI, []captureBackend{captureBackendGDIGrab}},
		{"moniteur dxgi", allFilters, monDXGI, []captureBackend{captureBackendDDAGrab, captureBackendGDIGrab}},
		{"moniteur sans index", allFilters, mon, []captureBackend{captureBackendGDIGrab}},
		{"fenetre wgc", allFilters, CaptureSource{Kind: "window", HWND: 9}, []captureBackend{captureBackendGfxCapture, captureBackendGDIGrab}},
		{"fenetre sans wgc", withFilters("ddagrab"), CaptureSource{Kind: "window", HWND: 9}, []captureBackend{captureBackendGDIGrab}},
		{"source test", allFilters, CaptureSource{Kind: "test"}, []captureBackend{captureBackendGDIGrab}},
		{"screen mono dxgi", allFilters, CaptureSource{Kind: "screen", HMonitor: 9, DXGIOutputSet: true}, []captureBackend{captureBackendDDAGrab, captureBackendGDIGrab}},
		{"screen multi", allFilters, CaptureSource{Kind: "screen"}, []captureBackend{captureBackendGDIGrab}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := captureBackendChainFor(tc.supports, "ffmpeg", tc.src)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("chaine = %v, attendu %v", got, tc.want)
			}
		})
	}
	if got := captureBackendChainFor(allFilters, "ffmpeg", monDXGI)[0]; got != captureBackendDDAGrab {
		t.Fatalf("premier backend moniteur = %v", got)
	}
}

func TestVideoInputArgsAllScreensAndWindow(t *testing.T) {
	all := videoInputArgs(CaptureSource{Kind: "screen"}, 0)
	wantAll := []string{"-f", "gdigrab", "-framerate", "30", "-i", "desktop"}
	if !reflect.DeepEqual(all, wantAll) {
		t.Fatalf("tous ecrans = %q", all)
	}
	win := videoInputArgs(CaptureSource{Kind: "window", Title: "Bloc-notes"}, 60)
	wantWin := []string{"-f", "gdigrab", "-framerate", "60", "-i", "title=Bloc-notes"}
	if !reflect.DeepEqual(win, wantWin) {
		t.Fatalf("fenetre = %q", win)
	}
	bad := videoInputArgs(CaptureSource{Kind: "monitor"}, 30)
	if !reflect.DeepEqual(bad, wantAll) {
		t.Fatalf("moniteur sans taille = %q", bad)
	}
}
