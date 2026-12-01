package app

import (
	"image"

	"slideshoot/internal/win"
)

const barClass = "SlideShoot.ControlBar"

// controlBar is the small floating HUD used by scroll capture and GIF
// recording. It stays out of the captured region whenever possible.
type controlBar struct {
	app      *App
	hwnd     uintptr
	w, h     int
	title    string
	info     string
	accent   uint32
	btns     []previewBtn
	hover    int
	onAct    func(string)
	rect     image.Rectangle // screen rect
	excluded bool            // hidden from screen capture

	dragging bool
	dragOff  image.Point
}

func newControlBar(a *App, title string, actions [][2]string, onAct func(string)) (*controlBar, error) {
	ensureClass(barClass, win.LoadCursor(win.IDC_ARROW), 0)
	b := &controlBar{app: a, title: title, hover: -1, onAct: onAct, w: 380, h: 62, accent: colAccent}
	for _, act := range actions {
		b.btns = append(b.btns, previewBtn{action: act[0], label: act[1]})
	}
	b.hwnd = makeWindow(barClass, win.WS_EX_TOPMOST|win.WS_EX_TOOLWINDOW, win.WS_POPUP, 0, 0, int32(b.w), int32(b.h), b.proc)
	if b.hwnd == 0 {
		return nil, errCreateWindow
	}
	rgn := win.CreateRoundRectRgn(0, 0, int32(b.w)+1, int32(b.h)+1, 18, 18)
	win.SetWindowRgn(b.hwnd, rgn, true)
	// Keep the HUD out of the recording finished product where supported.
	b.excluded = win.SetWindowDisplayAffinity(b.hwnd, win.WDA_EXCLUDEFROMCAPTURE)
	b.layout()
	return b, nil
}

// monitorBounds returns the screen rectangle of the monitor containing r.
func monitorBounds(r image.Rectangle) image.Rectangle {
	c := r.Min.Add(image.Pt(r.Dx()/2, r.Dy()/2))
	var mi win.MONITORINFO
	if win.GetMonitorInfo(win.MonitorFromPoint(int32(c.X), int32(c.Y)), &mi) {
		return image.Rect(int(mi.RcMonitor.Left), int(mi.RcMonitor.Top), int(mi.RcMonitor.Right), int(mi.RcMonitor.Bottom))
	}
	return virtScreen()
}

// monitorWorkArea returns the usable (taskbar-free) rectangle of the monitor
// containing r.
func monitorWorkArea(r image.Rectangle) image.Rectangle {
	c := r.Min.Add(image.Pt(r.Dx()/2, r.Dy()/2))
	var mi win.MONITORINFO
	if win.GetMonitorInfo(win.MonitorFromPoint(int32(c.X), int32(c.Y)), &mi) {
		w := image.Rect(int(mi.RcWork.Left), int(mi.RcWork.Top), int(mi.RcWork.Right), int(mi.RcWork.Bottom))
		if !w.Empty() {
			return w
		}
	}
	return virtScreen()
}

// placeNear positions the bar based on the captured region rect (screen coords).
// It stays inside the monitor that hosts the region, which matters when the
// monitors have different sizes (the virtual desktop bounding box would put
// the bar in a dead zone below a shorter secondary screen).
func (b *controlBar) placeNear(region image.Rectangle) {
	mon := monitorBounds(region)
	work := monitorWorkArea(region)
	if work.Empty() {
		work = mon
	}
	x := region.Min.X
	if x+b.w > work.Max.X {
		x = work.Max.X - b.w
	}
	if x < work.Min.X {
		x = work.Min.X
	}
	y := region.Max.Y + 10
	if y+b.h > work.Max.Y {
		y = region.Min.Y - b.h - 10
	}
	if y < work.Min.Y {
		// No room above or below (region fills the screen): park it in the
		// top-left corner of the same monitor. It overlaps the capture area,
		// in which case the session hides it for each grab.
		y = work.Min.Y + 8
		if y+b.h > region.Min.Y {
			x = work.Min.X + 8
			if x+b.w > work.Max.X {
				x = work.Max.X - b.w - 8
			}
		}
	}
	if x < work.Min.X {
		x = work.Min.X
	}
	if y < work.Min.Y {
		y = work.Min.Y
	}
	b.rect = image.Rect(x, y, x+b.w, y+b.h)
	win.SetWindowPos(b.hwnd, win.HWND_TOPMOST, int32(x), int32(y), 0, 0, win.SWP_NOSIZE|win.SWP_NOACTIVATE|win.SWP_SHOWWINDOW)
	win.ShowWindow(b.hwnd, win.SW_SHOWNOACTIVATE)
}

func (b *controlBar) layout() {
	bh := 32
	by := (b.h - bh) / 2
	x := b.w - 12
	for i := len(b.btns) - 1; i >= 0; i-- {
		tw, _ := measureTextNC(b.btns[i].label, 13, win.FW_NORMAL)
		bw := tw + 30
		x -= bw
		b.btns[i].rect = image.Rect(x, by, x+bw, by+bh)
		x -= 8
	}
}

func (b *controlBar) setInfo(s string) {
	if s == b.info {
		return
	}
	b.info = s
	win.InvalidateRect(b.hwnd, nil, false)
}

func (b *controlBar) close() {
	if b.hwnd != 0 {
		win.DestroyWindow(b.hwnd)
		b.hwnd = 0
	}
}

func (b *controlBar) hide() {
	if b.hwnd != 0 {
		win.ShowWindow(b.hwnd, win.SW_HIDE)
	}
}

func (b *controlBar) show() {
	if b.hwnd != 0 {
		win.ShowWindow(b.hwnd, win.SW_SHOWNOACTIVATE)
	}
}

func (b *controlBar) bringToFront() {
	if b.hwnd != 0 {
		win.SetForegroundWindow(b.hwnd)
		win.SetFocus(b.hwnd)
	}
}

func (b *controlBar) proc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case win.WM_PAINT:
		var ps win.PAINTSTRUCT
		hdc := win.BeginPaint(hwnd, &ps)
		b.paint(hdc)
		win.EndPaint(hwnd, &ps)
		return 0
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_MOUSEMOVE:
		pt := image.Pt(int(win.LParamX(lp)), int(win.LParamY(lp)))
		h := -1
		for i, btn := range b.btns {
			if pt.In(btn.rect) {
				h = i
			}
		}
		if h != b.hover {
			b.hover = h
			win.InvalidateRect(hwnd, nil, false)
		}
		if b.dragging {
			cp := win.GetCursorPos()
			np := image.Pt(int(cp.X), int(cp.Y)).Sub(b.dragOff)
			b.rect = b.rect.Add(np.Sub(b.rect.Min))
			win.SetWindowPos(hwnd, win.HWND_TOPMOST, int32(np.X), int32(np.Y), 0, 0, win.SWP_NOSIZE|win.SWP_NOACTIVATE)
		}
		return 0
	case win.WM_LBUTTONDOWN:
		pt := image.Pt(int(win.LParamX(lp)), int(win.LParamY(lp)))
		for _, btn := range b.btns {
			if pt.In(btn.rect) {
				if b.onAct != nil {
					b.onAct(btn.action)
				}
				return 0
			}
		}
		cp := win.GetCursorPos()
		b.dragging = true
		b.dragOff = image.Pt(int(cp.X), int(cp.Y)).Sub(b.rect.Min)
		win.SetCapture(hwnd)
		return 0
	case win.WM_LBUTTONUP:
		if b.dragging {
			b.dragging = false
			win.ReleaseCapture()
		}
		return 0
	case win.WM_SETCURSOR:
		win.SetCursor(win.LoadCursor(win.IDC_ARROW))
		return 1
	case win.WM_KEYDOWN:
		switch uint32(wp) {
		case win.VK_ESCAPE:
			if b.onAct != nil {
				b.onAct("cancel")
			}
		case win.VK_RETURN:
			if b.onAct != nil {
				b.onAct("done")
			}
		}
		return 0
	}
	return win.DefWindowProc(hwnd, msg, wp, lp)
}

func (b *controlBar) paint(hdc uintptr) {
	c, err := win.NewCanvas(b.w, b.h)
	if err != nil {
		return
	}
	defer c.Close()
	r := image.Rect(0, 0, b.w, b.h)
	roundPanel(c.DC, r, win.RGB(0x28, 0x28, 0x2D), win.RGB(0x48, 0x48, 0x50), 8)
	// accent stripe
	withSolid(c.DC, b.accent, func() {
		win.Rectangle(c.DC, 0, 10, 4, int32(b.h-10))
	})
	drawTextAt(c.DC, image.Pt(16, 10), b.title, win.RGB(0xF2, 0xF2, 0xF4), 14, win.FW_SEMIBOLD)
	drawTextAt(c.DC, image.Pt(16, 32), b.info, win.RGB(0xA8, 0xA8, 0xB2), 12, win.FW_NORMAL)
	for i, btn := range b.btns {
		bg := win.RGB(0x3C, 0x3C, 0x44)
		fg := win.RGB(0xEC, 0xEC, 0xF0)
		if btn.action == "done" {
			bg = b.accent
			fg = win.RGB(0xFF, 0xFF, 0xFF)
		}
		if btn.action == "cancel" {
			bg = win.RGB(0x3A, 0x3A, 0x40)
		}
		if i == b.hover {
			if btn.action == "cancel" {
				bg = win.RGB(0x4A, 0x4A, 0x54)
			} else {
				bg = colAccentDark
			}
		}
		fillRound(c.DC, btn.rect, bg, 5)
		drawTextLabel(c.DC, btn.rect, btn.label, fg, 13, win.FW_NORMAL)
	}
	win.BitBlt(hdc, 0, 0, int32(b.w), int32(b.h), c.DC, 0, 0, win.SRCCOPY)
}

// ---- region frame ----------------------------------------------------------

const frameClass = "SlideShoot.RegionFrame"

// regionFrame draws a border around a capture region. Preferred mode: the
// ring sits *inside* the region and the window is excluded from screen
// capture, so the border is always fully visible (even when the selection
// touches a monitor edge) and never ends up in the captured image. If the OS
// cannot exclude the window, it falls back to drawing the ring outside.
type regionFrame struct {
	hwnd     uintptr
	surf     *win.Canvas
	rect     image.Rectangle
	excluded bool
}

func newRegionFrame(region image.Rectangle, color uint32) *regionFrame {
	ensureClass(frameClass, 0, 0)
	if region.Empty() {
		return nil
	}

	// --- preferred: ring inside + capture exclusion ---
	if surf, err := win.NewCanvas(region.Dx(), region.Dy()); err == nil {
		paintRing(surf, color, 3, 190)
		hwnd := makeWindow(frameClass,
			win.WS_EX_LAYERED|win.WS_EX_TRANSPARENT|win.WS_EX_TOOLWINDOW|win.WS_EX_NOACTIVATE|win.WS_EX_TOPMOST,
			win.WS_POPUP, int32(region.Min.X), int32(region.Min.Y), int32(region.Dx()), int32(region.Dy()), nil)
		if hwnd != 0 && win.SetWindowDisplayAffinity(hwnd, win.WDA_EXCLUDEFROMCAPTURE) {
			f := &regionFrame{hwnd: hwnd, surf: surf, rect: region, excluded: true}
			pushLayered(hwnd, surf, region.Min, 255)
			win.ShowWindow(hwnd, win.SW_SHOWNOACTIVATE)
			return f
		}
		if hwnd != 0 {
			win.DestroyWindow(hwnd)
		}
		surf.Close()
	}

	// --- fallback: ring just outside (may be clipped at screen edges) ---
	r := region.Inset(-3)
	surf, err := win.NewCanvas(r.Dx(), r.Dy())
	if err != nil {
		return nil
	}
	paintRing(surf, color, 3, 255)
	hwnd := makeWindow(frameClass,
		win.WS_EX_LAYERED|win.WS_EX_TRANSPARENT|win.WS_EX_TOOLWINDOW|win.WS_EX_NOACTIVATE|win.WS_EX_TOPMOST,
		win.WS_POPUP, int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()), nil)
	if hwnd == 0 {
		surf.Close()
		return nil
	}
	f := &regionFrame{hwnd: hwnd, surf: surf, rect: r}
	pushLayered(hwnd, surf, r.Min, 255)
	win.ShowWindow(hwnd, win.SW_SHOWNOACTIVATE)
	return f
}

// paintRing draws a thick border around the edge of the canvas.
func paintRing(c *win.Canvas, color uint32, thickness int, alpha byte) {
	// COLORREF is 0x00BBGGRR and the DIB is BGRA, so the byte order flips.
	r := byte(color)
	g := byte(color >> 8)
	b := byte(color >> 16)
	w, h := c.W, c.H
	set := func(x, y int) {
		if x < 0 || y < 0 || x >= w || y >= h {
			return
		}
		i := (y*w + x) * 4
		c.Pix[i+0] = b
		c.Pix[i+1] = g
		c.Pix[i+2] = r
		c.Pix[i+3] = alpha
	}
	for t := 0; t < thickness; t++ {
		for x := 0; x < w; x++ {
			set(x, t)
			set(x, h-1-t)
		}
		for y := 0; y < h; y++ {
			set(t, y)
			set(w-1-t, y)
		}
	}
}

func (f *regionFrame) close() {
	if f == nil {
		return
	}
	if f.hwnd != 0 {
		win.DestroyWindow(f.hwnd)
		f.hwnd = 0
	}
	if f.surf != nil {
		f.surf.Close()
		f.surf = nil
	}
}

func (f *regionFrame) hide() {
	if f != nil && f.hwnd != 0 {
		win.ShowWindow(f.hwnd, win.SW_HIDE)
	}
}

func (f *regionFrame) show() {
	if f != nil && f.hwnd != 0 {
		win.ShowWindow(f.hwnd, win.SW_SHOWNOACTIVATE)
	}
}
