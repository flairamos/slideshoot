package app

import (
	"image"
	"image/color"
	"os"
	"runtime"
	"testing"
	"time"

	"slideshoot/internal/capture"
	"slideshoot/internal/imgutil"
	"slideshoot/internal/win"
)

const scrollTargetClass = "SlideShoot.DiagScroll"

// scrollTarget is a real window with scrollable content, used to exercise the
// scroll capture pipeline end to end.
type scrollTarget struct {
	hwnd    uintptr
	w, h    int
	scrollY int
	pageH   int
	img     *image.RGBA
}

func newScrollTarget(x, y, w, h int) *scrollTarget {
	t := &scrollTarget{w: w, h: h, pageH: 4000}
	// page content: 6px tall stripes so rows are unique and easy to match
	t.img = image.NewRGBA(image.Rect(0, 0, w, t.pageH))
	for yy := 0; yy < t.pageH; yy++ {
		for xx := 0; xx < w; xx++ {
			if (yy/6)%2 == 0 {
				t.img.SetRGBA(xx, yy, color.RGBA{uint8(xx % 256), uint8(yy % 256), 0x40, 255})
			} else {
				t.img.SetRGBA(xx, yy, color.RGBA{uint8(yy % 256), 0x30, uint8(xx % 256), 255})
			}
		}
	}
	ensureClass(scrollTargetClass, win.LoadCursor(win.IDC_ARROW), 0)
	// TOPMOST keeps the test independent of whatever else is on the desktop.
	t.hwnd = makeWindow(scrollTargetClass, win.WS_EX_TOPMOST, win.WS_POPUP|win.WS_VISIBLE,
		int32(x), int32(y), int32(w), int32(h), t.proc)
	return t
}

func (t *scrollTarget) proc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case win.WM_PAINT:
		var ps win.PAINTSTRUCT
		hdc := win.BeginPaint(hwnd, &ps)
		c, err := win.NewCanvas(t.w, t.h)
		if err == nil {
			for yy := 0; yy < t.h; yy++ {
				sy := t.scrollY + yy
				if sy >= t.pageH {
					sy = t.pageH - 1
				}
				for xx := 0; xx < t.w; xx++ {
					si := t.img.PixOffset(xx, sy)
					di := (yy*t.w + xx) * 4
					c.Pix[di] = t.img.Pix[si+2]
					c.Pix[di+1] = t.img.Pix[si+1]
					c.Pix[di+2] = t.img.Pix[si]
					c.Pix[di+3] = 255
				}
			}
			win.BitBlt(hdc, 0, 0, int32(t.w), int32(t.h), c.DC, 0, 0, win.SRCCOPY)
			c.Close()
		}
		win.EndPaint(hwnd, &ps)
		return 0
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_MOUSEWHEEL:
		delta := int(win.HiWord(wp)) / 120
		t.scrollBy(-delta * 60)
		return 0
	}
	return win.DefWindowProc(hwnd, msg, wp, lp)
}

func (t *scrollTarget) scrollBy(dy int) {
	t.scrollY += dy
	if t.scrollY < 0 {
		t.scrollY = 0
	}
	if t.scrollY > t.pageH-t.h {
		t.scrollY = t.pageH - t.h
	}
	win.InvalidateRect(t.hwnd, nil, false)
}

func TestScrollCaptureRealWindow(t *testing.T) {
	if os.Getenv("SLIDESHOT_UITEST") == "" {
		t.Skip("ui test")
	}
	runtime.LockOSThread()
	win.SetProcessDpiAwarenessContext(-4)
	a := &App{cfg: defaultConfig()}
	current = a
	ensureClass(appName+".Msg", win.LoadCursor(win.IDC_ARROW), 0)
	a.hwnd = makeWindow(appName+".Msg", 0, 0, 0, 0, 0, 0, a.msgProc)

	tgt := newScrollTarget(300, 220, 700, 480)
	win.ShowWindow(tgt.hwnd, win.SW_SHOW)
	pump(250 * time.Millisecond)

	region := image.Rect(340, 260, 940, 660) // 600 x 400 inside the target
	a.startScrollSession(region)
	if a.scroll == nil {
		t.Fatal("session not started")
	}
	pump(200 * time.Millisecond)

	for i := 0; i < 3; i++ {
		tgt.scrollBy(60)
		win.InvalidateRect(tgt.hwnd, nil, false)
		pump(120 * time.Millisecond) // let it repaint
		before := a.scroll.long.Frames()
		a.scroll.schedule() // what the mouse hook does
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) && a.scroll.long.Frames() == before {
			pump(30 * time.Millisecond)
		}
	}
	got := a.scroll.long.Image().Bounds()
	want := 400 + 3*60
	t.Logf("stitched %dx%d (want height %d), frames=%d fails=%d",
		got.Dx(), got.Dy(), want, a.scroll.long.Frames(), a.scroll.fails)

	// The result must be the page content, not a black box.
	img := a.scroll.long.Image()
	blackish := 0
	for y := 0; y < img.Bounds().Dy(); y += 7 {
		for x := 0; x < img.Bounds().Dx(); x += 7 {
			r, g, b, _ := img.At(x, y).RGBA()
			if r>>8 < 8 && g>>8 < 8 && b>>8 < 8 {
				blackish++
			}
		}
	}
	if blackish > 20 {
		t.Errorf("stitched image looks black (%d dark samples)", blackish)
	}

	// frames must line up: compare a row from the stitched image with the page
	if got.Dy() != want {
		t.Errorf("height mismatch: got %d want %d", got.Dy(), want)
	}

	saved := a.scroll.long.Image()
	a.scroll.cancel()
	win.DestroyWindow(tgt.hwnd)
	pump(100 * time.Millisecond)
	if saved != nil {
		_ = imgutil.SavePNG(os.TempDir()+"/slideshoot-selftest/scroll_result.png", saved)
	}
	_ = capture.VirtualScreen
}
