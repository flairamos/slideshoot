package app

import (
	"image"
	"os"
	"runtime"
	"testing"
	"time"

	"slideshoot/internal/win"
)

func placePreview(t *testing.T, a *App, img *image.RGBA, hint image.Point) *previewWindow {
	t.Helper()
	p, err := newPreview(a, img, hint)
	if err != nil {
		t.Fatal(err)
	}
	a.previews = append(a.previews, p)
	return p
}

func previewFits(t *testing.T, p *previewWindow, label string) {
	t.Helper()
	cr, _ := win.GetClientRect(p.hwnd)
	gotW, gotH := int(cr.Right-cr.Left), int(cr.Bottom-cr.Top)
	t.Logf("%s: client %dx%d, need %dx%d, dpi=%d", label, gotW, gotH, p.dw, p.dh+previewBarH, win.GetDpiForWindow(p.hwnd))
	if gotW < p.dw || gotH < p.dh+previewBarH {
		t.Errorf("%s: client %dx%d does not fit the image + action bar (%dx%d)",
			label, gotW, gotH, p.dw, p.dh+previewBarH)
	}
}

// TestPreviewOnMixedDPI makes sure the preview keeps a client area large enough
// for the image and its action bar, no matter which monitor it opens on or is
// dragged to. Regression: the frame size used the thread DPI, so on a monitor
// with different scaling the bottom bar / right edge were clipped.
func TestPreviewOnMixedDPI(t *testing.T) {
	if os.Getenv("SLIDESHOT_UITEST") == "" {
		t.Skip("ui test")
	}
	runtime.LockOSThread()
	win.SetProcessDpiAwarenessContext(-4)
	a := &App{cfg: defaultConfig()}
	current = a
	ensureClass(appName+".Msg", win.LoadCursor(win.IDC_ARROW), 0)
	a.hwnd = makeWindow(appName+".Msg", 0, 0, 0, 0, 0, 0, a.msgProc)

	mons := enumerateMonitors(t)
	if len(mons) < 2 {
		t.Skip("needs two monitors")
	}
	img := testImage(1726, 895)

	// open on every monitor, then drag to every other monitor
	for _, m := range mons {
		hint := image.Pt(m.Min.X+m.Dx()/2, m.Min.Y+m.Dy()/2)
		p := placePreview(t, a, img, hint)
		previewFits(t, p, "opened on "+m.String())
		for _, m2 := range mons {
			win.SetWindowPos(p.hwnd, 0, int32(m2.Min.X+40), int32(m2.Min.Y+40), 0, 0,
				win.SWP_NOSIZE|win.SWP_NOZORDER|win.SWP_NOACTIVATE)
			pump(350 * time.Millisecond)
			previewFits(t, p, "dragged to "+m2.String())
			p.layoutButtons()
		}
		p.close()
	}
}
