package app

import (
	"image"
	"os"
	"runtime"
	"syscall"
	"testing"

	"slideshoot/internal/win"
)

func enumerateMonitors(t *testing.T) []image.Rectangle {
	var out []image.Rectangle
	cb := syscall.NewCallback(func(hMon, hdc, lprc, data uintptr) uintptr {
		var mi win.MONITORINFO
		if win.GetMonitorInfo(hMon, &mi) {
			out = append(out, image.Rect(int(mi.RcMonitor.Left), int(mi.RcMonitor.Top), int(mi.RcMonitor.Right), int(mi.RcMonitor.Bottom)))
		}
		return 1
	})
	win.EnumDisplayMonitors(0, nil, cb, 0)
	return out
}

// TestControlBarPlacement checks the floating bar always lands on a real
// monitor. Regression: on a shorter secondary screen the bar used to be placed
// below the monitor (in the dead zone of the virtual desktop) and vanished.
func TestControlBarPlacement(t *testing.T) {
	if os.Getenv("SLIDESHOT_UITEST") == "" {
		t.Skip("set SLIDESHOT_UITEST=1 to run window tests")
	}
	runtime.LockOSThread()
	win.SetProcessDpiAwarenessContext(-4)
	a := &App{cfg: defaultConfig()}
	current = a
	ensureClass(appName+".Msg", win.LoadCursor(win.IDC_ARROW), 0)
	a.hwnd = makeWindow(appName+".Msg", 0, 0, 0, 0, 0, 0, a.msgProc)

	mons := enumerateMonitors(t)
	if len(mons) < 2 {
		t.Skip("needs at least two monitors")
	}
	t.Logf("monitors: %v", mons)

	bar, err := newControlBar(a, "录制 GIF", [][2]string{{"done", "停止"}, {"cancel", "取消"}}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	defer bar.close()

	inside := func(r image.Rectangle) bool {
		for _, m := range mons {
			if r.Min.X >= m.Min.X && r.Min.Y >= m.Min.Y && r.Max.X <= m.Max.X && r.Max.Y <= m.Max.Y {
				return true
			}
		}
		return false
	}

	var cases []image.Rectangle
	for _, m := range mons {
		// a region hugging each edge of every monitor
		cases = append(cases,
			image.Rect(m.Min.X+40, m.Max.Y-120, m.Max.X-40, m.Max.Y-2), // bottom
			image.Rect(m.Min.X+40, m.Min.Y+2, m.Max.X-40, m.Min.Y+120), // top
			image.Rect(m.Min.X+2, m.Min.Y+40, m.Min.X+120, m.Max.Y-40), // left
			image.Rect(m.Max.X-120, m.Min.Y+40, m.Max.X-2, m.Max.Y-40), // right
			image.Rect(m.Min.X+2, m.Min.Y+2, m.Max.X-2, m.Max.Y-2),     // full monitor
		)
	}
	for _, region := range cases {
		bar.placeNear(region)
		if !inside(bar.rect) {
			t.Errorf("bar %v for region %v is not fully on any monitor", bar.rect, region)
		}
		if bar.rect.Overlaps(region) && region != cases[len(cases)-1] {
			// Overlap is only acceptable when the region covers the whole screen.
			if region.Dx() < (bar.rect.Dx()+40) || region.Dy() < (bar.rect.Dy()+40) {
				continue
			}
			t.Logf("note: bar overlaps region %v (bar %v)", region, bar.rect)
		}
	}
}
