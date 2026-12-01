package app

import (
	"image"
	"os"
	"runtime"
	"testing"
	"time"

	"slideshoot/internal/capture"
	"slideshoot/internal/win"
)

// TestGifOnSecondMonitorBottom is the regression test for the reported bug:
// recording on a shorter secondary monitor placed the floating bar below that
// monitor (in the virtual-desktop dead zone), so it was invisible, and the
// frame lost the border edges that touched the screen boundary.
func TestGifOnSecondMonitorBottom(t *testing.T) {
	if os.Getenv("SLIDESHOT_UITEST") == "" {
		t.Skip("set SLIDESHOT_UITEST=1 to run window tests")
	}
	runtime.LockOSThread()
	win.SetProcessDpiAwarenessContext(-4)
	a := &App{cfg: defaultConfig()}
	a.cfg.SaveDir = t.TempDir()
	current = a
	ensureClass(appName+".Msg", win.LoadCursor(win.IDC_ARROW), 0)
	a.hwnd = makeWindow(appName+".Msg", 0, 0, 0, 0, 0, 0, a.msgProc)

	mons := enumerateMonitors(t)
	if len(mons) < 2 {
		t.Skip("needs two monitors")
	}
	// pick the non-primary monitor and hug its bottom edge
	m := mons[1]
	for _, cand := range mons[1:] {
		if cand.Dy() < m.Dy() {
			m = cand
		}
	}
	region := image.Rect(m.Min.X+100, m.Max.Y-260, m.Max.X-100, m.Max.Y-6)
	back := newBrightWindow(m.Min.X+20, m.Min.Y+20, m.Dx()-40, m.Dy()-40)
	win.ShowWindow(back, win.SW_SHOW)
	pump(300 * time.Millisecond)

	a.startGifSession(region)
	if a.gif == nil {
		t.Fatal("gif session did not start")
	}
	defer func() {
		if a.gif != nil {
			a.gif.cancel()
		}
	}()
	pump(250 * time.Millisecond)

	// 1. the bar must be fully inside the monitor that holds the region
	mons = enumerateMonitors(t)
	barRect := a.gif.bar.rect
	onMonitor := false
	for _, mm := range mons {
		if barRect.Min.X >= mm.Min.X && barRect.Min.Y >= mm.Min.Y &&
			barRect.Max.X <= mm.Max.X && barRect.Max.Y <= mm.Max.Y {
			onMonitor = true
		}
	}
	if !onMonitor {
		t.Errorf("control bar %v is not fully on any monitor (region %v)", barRect, region)
	}
	if barRect.Overlaps(region) {
		t.Errorf("control bar overlaps the recording area: bar %v region %v", barRect, region)
	}
	if !win.IsWindowVisible(a.gif.bar.hwnd) {
		t.Error("control bar window is not visible")
	}
	if wr, ok := win.GetWindowRect(a.gif.bar.hwnd); ok {
		actual := image.Rect(int(wr.Left), int(wr.Top), int(wr.Right), int(wr.Bottom))
		if actual.Dx() < barRect.Dx()/2 || actual.Dy() < barRect.Dy()/2 {
			t.Errorf("bar window has collapsed: %v", actual)
		}
		t.Logf("bar placed at %v (window %v)", barRect, actual)
	}

	// 2. the border window must be fully inside the monitor as well
	fr := a.gif.frame
	if fr == nil {
		t.Fatal("frame missing")
	}
	if fr.rect.Min.X < m.Min.X || fr.rect.Min.Y < m.Min.Y || fr.rect.Max.X > m.Max.X || fr.rect.Max.Y > m.Max.Y {
		t.Errorf("frame rect %v exceeds monitor %v", fr.rect, m)
	}

	// 3. the recorded content must be the bright window, not black/partial
	shot, err := capture.Region(region)
	if err != nil {
		t.Fatalf("capture: %v", err)
	}
	bad := 0
	for _, p := range []image.Point{{20, 20}, {shot.Bounds().Dx() - 20, 20}, {20, shot.Bounds().Dy() - 20}, {shot.Bounds().Dx() - 20, shot.Bounds().Dy() - 20}, {shot.Bounds().Dx() / 2, shot.Bounds().Dy() / 2}} {
		r, g, b, _ := shot.At(p.X, p.Y).RGBA()
		if r>>8 < 10 && g>>8 < 10 && b>>8 < 10 {
			bad++
		}
	}
	if bad > 0 {
		t.Errorf("%d/5 sampled corners are black (capture region %v)", bad, region)
	}

	// 4. stop and make sure the gif gets produced
	a.gif.finish()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) && len(a.previews) == 0 {
		pump(40 * time.Millisecond)
	}
	if len(a.previews) == 0 {
		t.Fatal("gif preview did not open")
	}
	if st, err := os.Stat(a.previews[0].path); err != nil || st.Size() == 0 {
		t.Errorf("gif file missing: %v", err)
	}
	a.previews[0].close()
	for _, ts := range a.toasts {
		ts.close()
	}
	win.DestroyWindow(back)
	pump(80 * time.Millisecond)
}
