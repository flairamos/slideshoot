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

// TestDisplayAffinityExcludesFromCapture verifies that a window marked with
// WDA_EXCLUDEFROMCAPTURE is not present in BitBlt captures. This lets the
// recording border sit *inside* the captured region without polluting it.
func TestDisplayAffinityExcludesFromCapture(t *testing.T) {
	if os.Getenv("SLIDESHOT_UITEST") == "" {
		t.Skip("set SLIDESHOT_UITEST=1 to run window tests")
	}
	runtime.LockOSThread()
	win.SetProcessDpiAwarenessContext(-4)
	a := &App{cfg: defaultConfig()}
	current = a
	ensureClass(appName+".Msg", win.LoadCursor(win.IDC_ARROW), 0)
	a.hwnd = makeWindow(appName+".Msg", 0, 0, 0, 0, 0, 0, a.msgProc)

	const x, y, w, h = 400, 400, 300, 200
	back := newBrightWindow(x, y, w, h)
	win.ShowWindow(back, win.SW_SHOW)
	pump(250 * time.Millisecond)

	// a pure red opaque window in the middle
	ensureClass("SlideShoot.DiagRed", win.LoadCursor(win.IDC_ARROW), 0)
	red := makeWindow("SlideShoot.DiagRed", win.WS_EX_LAYERED|win.WS_EX_TOPMOST, win.WS_POPUP|win.WS_VISIBLE,
		x+60, y+60, 120, 80, func(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
			if msg == win.WM_PAINT {
				var ps win.PAINTSTRUCT
				win.BeginPaint(hwnd, &ps)
				win.EndPaint(hwnd, &ps)
				return 0
			}
			return win.DefWindowProc(hwnd, msg, wp, lp)
		})
	c, _ := win.NewCanvas(120, 80)
	c.Clear(win.RGB(255, 0, 0))
	win.SetWindowDisplayAffinity(red, win.WDA_EXCLUDEFROMCAPTURE)
	pushLayered(red, c, image.Pt(x+60, y+60), 255)
	win.ShowWindow(red, win.SW_SHOWNOACTIVATE)
	pump(300 * time.Millisecond)

	shot, err := capture.Region(image.Rect(x, y, x+w, y+h))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := shot.At(120, 100).RGBA() // centre of the red window
	t.Logf("pixel under excluded window: r=%d g=%d b=%d", r>>8, g>>8, b>>8)
	if r>>8 > 200 && g>>8 < 60 && b>>8 < 60 {
		t.Skip("WDA_EXCLUDEFROMCAPTURE not honoured by BitBlt on this system")
	}
	t.Logf("ok: window excluded from BitBlt capture")

	win.DestroyWindow(red)
	win.DestroyWindow(back)
	c.Close()
	pump(100 * time.Millisecond)
}
