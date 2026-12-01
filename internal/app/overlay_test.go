package app

import (
	"image"
	imagecolor "image/color"
	"math"
	"os"
	"runtime"
	"testing"
	"time"

	"slideshoot/internal/capture"
	"slideshoot/internal/imgutil"
	"slideshoot/internal/win"
)

func pump(d time.Duration) {
	var msg win.MSG
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		for win.PeekMessage(&msg, 0, 0, 0, 1) {
			win.TranslateMessage(&msg)
			win.DispatchMessage(&msg)
		}
		win.Sleep(5)
	}
}

func sendMouse(hwnd uintptr, msg uint32, x, y int32) {
	win.SendMessage(hwnd, msg, 0, win.MakeIntAtomResource(x, y))
}

// TestOverlayCaptureFlow drives the real overlay window: rubber-band select,
// annotate, press Enter, then verify the clipboard image.
// Run with: SLIDESHOT_UITEST=1 go test ./internal/app -run OverlayCaptureFlow -v
func TestOverlayCaptureFlow(t *testing.T) {
	if os.Getenv("SLIDESHOT_UITEST") == "" {
		t.Skip("set SLIDESHOT_UITEST=1 to run the interactive overlay test")
	}
	runtime.LockOSThread()
	win.SetProcessDpiAwarenessContext(-4)
	a := &App{cfg: defaultConfig()}
	current = a
	ensureClass(appName+".Msg", win.LoadCursor(win.IDC_ARROW), 0)
	a.hwnd = makeWindow(appName+".Msg", 0, 0, 0, 0, 0, 0, a.msgProc)

	ov, err := newOverlay(a)
	if err != nil {
		t.Fatal(err)
	}
	defer ov.close()
	pump(120 * time.Millisecond)

	sendMouse(ov.hwnd, win.WM_LBUTTONDOWN, 300, 300)
	sendMouse(ov.hwnd, win.WM_MOUSEMOVE, 500, 500)
	sendMouse(ov.hwnd, win.WM_MOUSEMOVE, 900, 700)
	sendMouse(ov.hwnd, win.WM_LBUTTONUP, 900, 700)
	pump(60 * time.Millisecond)

	if ov.state != stEditing {
		t.Fatalf("expected editing state, got %v", ov.state)
	}
	if ov.sel.Dx() != 600 || ov.sel.Dy() != 400 {
		t.Fatalf("unexpected selection %v", ov.sel)
	}
	// draw an annotation: select rect tool, drag inside
	ov.tb = buildToolbar(ov.work.DC, ov.virt, ov.sel, ov.st, false)
	idx := -1
	for i, b := range ov.tb.btns {
		if b.kind == btnTool && b.tool == ToolRect {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("rect tool not found in toolbar")
	}
	b := ov.tb.btns[idx]
	cx, cy := b.rect.Min.X+2, b.rect.Min.Y+2
	sendMouse(ov.hwnd, win.WM_LBUTTONDOWN, int32(cx), int32(cy))
	if ov.st.tool != ToolRect {
		t.Fatalf("tool not selected, got %v", ov.st.tool)
	}
	ov.st.color = win.RGB(0xFF, 0x00, 0x00)
	ov.st.width = 4
	sendMouse(ov.hwnd, win.WM_LBUTTONDOWN, 350, 350)
	sendMouse(ov.hwnd, win.WM_MOUSEMOVE, 450, 450)
	sendMouse(ov.hwnd, win.WM_LBUTTONUP, 450, 450)
	pump(40 * time.Millisecond)
	if len(ov.shapes) != 1 {
		t.Fatalf("expected 1 shape, got %d", len(ov.shapes))
	}

	// text tool with the native EDIT control
	ov.tb = buildToolbar(ov.work.DC, ov.virt, ov.sel, ov.st, false)
	for i, b := range ov.tb.btns {
		if b.kind == btnTool && b.tool == ToolText {
			idx = i
			break
		}
	}
	b = ov.tb.btns[idx]
	sendMouse(ov.hwnd, win.WM_LBUTTONDOWN, int32(b.rect.Min.X+2), int32(b.rect.Min.Y+2))
	if ov.st.tool != ToolText {
		t.Fatalf("text tool not selected")
	}
	sendMouse(ov.hwnd, win.WM_LBUTTONDOWN, 500, 320)
	if ov.edit == 0 {
		t.Fatal("text editor not created")
	}
	win.SetWindowText(ov.edit, "Hello 中文标注")
	win.SendMessage(ov.edit, win.WM_KEYDOWN, win.VK_RETURN, 0)
	pump(40 * time.Millisecond)
	if ov.textIdx != -1 {
		t.Fatal("text was not committed")
	}
	if len(ov.shapes) != 2 {
		t.Fatalf("expected 2 shapes after text, got %d", len(ov.shapes))
	}
	if ov.shapes[1].Text != "Hello 中文标注" {
		t.Fatalf("text shape mismatch: %q", ov.shapes[1].Text)
	}

	// snapshot what the real window looks like on screen
	pump(60 * time.Millisecond)
	shot, _ := capture.Region(ov.virt.Intersect(image.Rect(0, 0, 1400, 900)))
	if shot != nil {
		_ = imgutil.SavePNG(os.TempDir()+"/slideshoot-selftest/overlay_live.png", shot)
	}

	// export preview (without closing) and inspect
	c := ov.export()
	if c == nil {
		t.Fatal("export failed")
	}
	img := c.Image()
	c.Close()
	if img.Bounds().Dx() != 600 || img.Bounds().Dy() != 400 {
		t.Fatalf("export size %v", img.Bounds())
	}
	red := 0
	bd := img.Bounds()
	for y := bd.Min.Y; y < bd.Max.Y; y++ {
		for x := bd.Min.X; x < bd.Max.X; x++ {
			i := img.PixOffset(x, y)
			if img.Pix[i] > 200 && img.Pix[i+1] < 60 && img.Pix[i+2] < 60 {
				red++
			}
		}
	}
	if red < 100 {
		t.Errorf("annotation not found in export (red pixels: %d)", red)
	}

	// Enter copies and closes
	win.SendMessage(ov.hwnd, win.WM_KEYDOWN, win.VK_RETURN, 0)
	pump(80 * time.Millisecond)
	clip, err := win.ClipboardImage()
	if err != nil {
		t.Fatalf("clipboard: %v", err)
	}
	if clip.Bounds().Dx() != 600 || clip.Bounds().Dy() != 400 {
		t.Fatalf("clipboard image %v", clip.Bounds())
	}
	if a.overlay != nil {
		t.Fatal("overlay was not closed after copying")
	}
}

func TestScrollSessionStitching(t *testing.T) {
	// A fake "page" that scrolls 40px with every grabbed frame.
	const w, h, step = 300, 400, 40
	page := image.NewRGBA(image.Rect(0, 0, w, h+step*4))
	for y := 0; y < page.Bounds().Dy(); y++ {
		for x := 0; x < w; x++ {
			hv := uint32(y)*73856093 ^ uint32(x)*19349663
			page.SetRGBA(x, y, imagecolor.RGBA{uint8(hv % 256), uint8((hv >> 8) % 256), uint8((hv >> 16) % 256), 255})
		}
	}
	offset := 0
	fake := func(r image.Rectangle) (*image.RGBA, error) {
		out := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			sy := offset + y
			if sy >= page.Bounds().Dy() {
				sy = page.Bounds().Dy() - 1
			}
			copy(out.Pix[y*out.Stride:(y+1)*out.Stride], page.Pix[sy*page.Stride:(sy+1)*page.Stride])
		}
		return out, nil
	}
	a := &App{cfg: defaultConfig()}
	s := &scrollSession{app: a, region: image.Rect(0, 0, w, h), grabFn: fake, maxHeight: 20000}
	first, _ := s.grabImage()
	s.long = imgutil.NewLongImage(first)
	for i := 0; i < 4; i++ {
		offset += step
		s.grab()
	}
	got := s.long.Image().Bounds().Dy()
	want := h + step*4
	if got != want {
		t.Fatalf("stitched height = %d, want %d (frames=%d, fails=%d)", got, want, s.long.Frames(), s.fails)
	}
}

func TestGifSessionFlow(t *testing.T) {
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

	region := image.Rect(120, 120, 320, 240)
	a.startGifSession(region)
	if a.gif == nil {
		t.Fatal("gif session did not start")
	}
	pump(500 * time.Millisecond)
	if a.gif == nil {
		t.Fatal("gif session ended early")
	}
	if a.gif.captured < 3 {
		t.Fatalf("expected several captures, got %d", a.gif.captured)
	}
	a.gif.finish()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) && len(a.previews) == 0 {
		pump(40 * time.Millisecond)
	}
	if len(a.previews) == 0 {
		for _, ts := range a.toasts {
			t.Logf("toast: %s", ts.text)
		}
		gifJobsMu.Lock()
		t.Logf("pending gif jobs: %d", len(gifJobs))
		gifJobsMu.Unlock()
		t.Fatal("gif preview did not open")
	}
	p := a.previews[0]
	if p.path == "" {
		t.Fatal("gif path empty")
	}
	if st, err := os.Stat(p.path); err != nil || st.Size() == 0 {
		t.Fatalf("gif file missing: %v", err)
	}
	p.close()
	for _, ts := range a.toasts {
		ts.close()
	}
}

func TestScrollSessionStartStop(t *testing.T) {
	if os.Getenv("SLIDESHOT_UITEST") == "" {
		t.Skip("set SLIDESHOT_UITEST=1 to run window tests")
	}
	runtime.LockOSThread()
	win.SetProcessDpiAwarenessContext(-4)
	a := &App{cfg: defaultConfig()}
	current = a
	ensureClass(appName+".Msg", win.LoadCursor(win.IDC_ARROW), 0)
	a.hwnd = makeWindow(appName+".Msg", 0, 0, 0, 0, 0, 0, a.msgProc)

	region := image.Rect(140, 160, 420, 360)
	a.startScrollSession(region)
	if a.scroll == nil {
		t.Fatal("scroll session did not start")
	}
	pump(150 * time.Millisecond)
	if a.scroll.hook == 0 {
		t.Error("mouse hook not installed")
	}
	if a.scroll.long == nil || a.scroll.long.Image().Bounds().Dy() != region.Dy() {
		t.Fatal("initial frame not captured")
	}
	a.scroll.cancel()
	pump(60 * time.Millisecond)
	if a.scroll != nil {
		t.Fatal("scroll session not cleaned up")
	}
}

func TestPinWindow(t *testing.T) {
	if os.Getenv("SLIDESHOT_UITEST") == "" {
		t.Skip("set SLIDESHOT_UITEST=1 to run window tests")
	}
	runtime.LockOSThread()
	win.SetProcessDpiAwarenessContext(-4)
	a := &App{cfg: defaultConfig()}
	current = a
	img := testImage(240, 160)
	p, err := newPin(a, img, image.Pt(400, 300))
	if err != nil {
		t.Fatal(err)
	}
	p.zoom = 1.5
	p.render(false)
	p.angle = 90
	p.render(false)
	p.alpha = 120
	p.render(false)
	// proportional resize through the same path the mouse uses
	p.resizing = 4
	p.resizeRect = image.Rect(p.pos.X, p.pos.Y, p.pos.X+p.w, p.pos.Y+p.h)
	p.resizeTo(image.Pt(p.resizeRect.Min.X+320, p.resizeRect.Min.Y+240), false)
	if p.w <= 0 || p.h <= 0 {
		t.Fatalf("resize produced %dx%d", p.w, p.h)
	}
	baseW, baseH := p.baseSize()
	got := float64(p.w) / float64(p.h)
	want := float64(baseW) / float64(baseH)
	if math.Abs(got-want) > 0.02 {
		t.Errorf("resize aspect %.3f, want %.3f", got, want)
	}
	p.setZoomCentered(0.5)
	p.fitToScreen()
	pump(100 * time.Millisecond)
	p.close()
}
