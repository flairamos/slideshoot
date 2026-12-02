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

const diagClass = "SlideShoot.DiagTarget"

// newBrightWindow paints bright stripes so any opaque overlay is obvious.
func newBrightWindow(x, y, w, h int) uintptr {
	ensureClass(diagClass, win.LoadCursor(win.IDC_ARROW), 0)
	return makeWindow(diagClass, win.WS_EX_TOPMOST, win.WS_POPUP|win.WS_VISIBLE, int32(x), int32(y), int32(w), int32(h),
		func(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
			switch msg {
			case win.WM_PAINT:
				var ps win.PAINTSTRUCT
				hdc := win.BeginPaint(hwnd, &ps)
				if c, err := win.NewCanvas(w, h); err == nil {
					for i := 0; i < 10; i++ {
						c.Fill(image.Rect(0, i*h/10, w, (i+1)*h/10),
							win.RGB(uint32(30+i*20), uint32(200-i*15), uint32(120+i*10)))
					}
					win.BitBlt(hdc, 0, 0, int32(w), int32(h), c.DC, 0, 0, win.SRCCOPY)
					c.Close()
				}
				win.EndPaint(hwnd, &ps)
				return 0
			case win.WM_ERASEBKGND:
				return 1
			}
			return win.DefWindowProc(hwnd, msg, wp, lp)
		})
}

func isAccent(r, g, b uint32) bool {
	// accent is #0078D4 rendered at 190/255 alpha over the background
	return b > 120 && b > r+40
}

// TestRegionFrameStaysTransparent guards two regressions:
//   - the ring must never be an opaque black box over the capture area
//   - the ring must not leak into the captured image
//
// The frame is drawn inside the region and excluded from screen capture, so
// captures must show only the underlying content.
func TestRegionFrameStaysTransparent(t *testing.T) {
	if os.Getenv("SLIDESHOT_UITEST") == "" {
		t.Skip("set SLIDESHOT_UITEST=1 to run window tests")
	}
	runtime.LockOSThread()
	win.SetProcessDpiAwarenessContext(-4)
	a := &App{cfg: defaultConfig()}
	current = a
	ensureClass(appName+".Msg", win.LoadCursor(win.IDC_ARROW), 0)
	a.hwnd = makeWindow(appName+".Msg", 0, 0, 0, 0, 0, 0, a.msgProc)

	back := newBrightWindow(300, 260, 800, 560)
	win.ShowWindow(back, win.SW_SHOW)
	pump(250 * time.Millisecond)

	region := image.Rect(360, 320, 1000, 760)
	frame := newRegionFrame(region, colAccent)
	if frame == nil {
		t.Fatal("region frame not created")
	}
	defer frame.close()
	pump(250 * time.Millisecond)

	// the surface carries the ring
	if frame.surf != nil {
		at := func(x, y int) (byte, byte, byte, byte) {
			i := (y*frame.surf.W + x) * 4
			return frame.surf.Pix[i], frame.surf.Pix[i+1], frame.surf.Pix[i+2], frame.surf.Pix[i+3]
		}
		b0, g0, r0, _ := at(1, 1)
		if r0 > 100 || b0 < 120 {
			t.Errorf("ring colour wrong at corner: r=%d g=%d b=%d (r/b swapped?)", r0, g0, b0)
		}
		if _, _, _, a0 := at(frame.surf.W/2, frame.surf.H/2); a0 != 0 {
			t.Errorf("frame interior must be transparent, alpha=%d", a0)
		}
	}

	if !frame.excluded {
		t.Skip("WDA_EXCLUDEFROMCAPTURE unsupported; fallback ring lives outside the region")
	}

	// Compare captures with and without the frame: they must be identical, i.e.
	// the ring is completely invisible to screen capture.
	before, err := capture.Region(region)
	if err != nil {
		t.Fatalf("capture: %v", err)
	}
	frame.close()
	pump(120 * time.Millisecond)
	after, err := capture.Region(region)
	if err != nil {
		t.Fatalf("capture: %v", err)
	}
	maxDiff, diffCount := 0, 0
	for i := 0; i+3 < len(before.Pix) && i+3 < len(after.Pix); i += 4 {
		for k := 0; k < 3; k++ {
			d := int(before.Pix[i+k]) - int(after.Pix[i+k])
			if d < 0 {
				d = -d
			}
			if d > maxDiff {
				maxDiff = d
			}
			if d > 8 {
				diffCount++
			}
		}
	}
	t.Logf("max pixel diff with/without frame: %d (%d channel samples > 8)", maxDiff, diffCount)
	if diffCount > 50 {
		t.Errorf("recording ring leaked into the capture (%d differing samples, max %d)", diffCount, maxDiff)
	}

	win.DestroyWindow(back)
	pump(60 * time.Millisecond)
}
