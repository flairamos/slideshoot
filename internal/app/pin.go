package app

import (
	"image"

	"slideshoot/internal/imgutil"
	"slideshoot/internal/win"
)

const pinClass = "SlideShoot.Pin"

// pinWindow is a floating, always-on-top image pinned to the desktop, in the
// spirit of Snipaste's F3 paste.
type pinWindow struct {
	app   *App
	hwnd  uintptr
	img   *image.RGBA // source image
	zoom  float64
	angle int
	alpha byte

	pos  image.Point
	w, h int
	surf *win.Canvas // layered surface (opaque BGRA)

	dragging  bool
	dragOff   image.Point
	clickThru bool

	// proportional resize by dragging an edge/corner
	resizing   int // -1 = idle, otherwise zone 0..7
	resizeRect image.Rectangle
	lastRender uint64
}

func newPin(a *App, img *image.RGBA, at image.Point) (*pinWindow, error) {
	ensureClass(pinClass, win.LoadCursor(win.IDC_SIZEALL), win.CS_DBLCLKS)
	p := &pinWindow{app: a, img: img, zoom: 1, alpha: 255}
	bd := img.Bounds()
	p.w, p.h = bd.Dx(), bd.Dy()
	p.pos = at.Sub(image.Pt(p.w/2, p.h/2))
	// keep the pin on the monitor the cursor is on
	vs := monitorBounds(image.Rect(at.X, at.Y, at.X+1, at.Y+1))
	if p.pos.X < vs.Min.X {
		p.pos.X = vs.Min.X
	}
	if p.pos.Y < vs.Min.Y {
		p.pos.Y = vs.Min.Y
	}
	if p.pos.X+p.w > vs.Max.X {
		p.pos.X = vs.Max.X - p.w
	}
	if p.pos.Y+p.h > vs.Max.Y {
		p.pos.Y = vs.Max.Y - p.h
	}

	p.hwnd = makeWindow(pinClass, win.WS_EX_LAYERED|win.WS_EX_TOPMOST|win.WS_EX_TOOLWINDOW,
		win.WS_POPUP, int32(p.pos.X), int32(p.pos.Y), int32(p.w), int32(p.h), p.proc)
	if p.hwnd == 0 {
		return nil, errCreateWindow
	}
	p.render(false)
	win.ShowWindow(p.hwnd, win.SW_SHOWNOACTIVATE)
	return p, nil
}

func (p *pinWindow) close() {
	win.DestroyWindow(p.hwnd)
}

func (p *pinWindow) proc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case win.WM_PAINT:
		var ps win.PAINTSTRUCT
		win.BeginPaint(hwnd, &ps)
		win.EndPaint(hwnd, &ps)
		return 0
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_LBUTTONDOWN:
		if p.clickThru {
			return 0
		}
		cp := win.GetCursorPos()
		cur := image.Pt(int(cp.X), int(cp.Y))
		if zone := p.zoneAt(cur); zone >= 0 {
			// start a proportional resize
			p.resizing = zone
			p.resizeRect = image.Rect(p.pos.X, p.pos.Y, p.pos.X+p.w, p.pos.Y+p.h)
			win.SetCapture(hwnd)
			return 0
		}
		p.dragging = true
		p.dragOff = cur.Sub(p.pos)
		win.SetCapture(hwnd)
		return 0
	case win.WM_MOUSEMOVE:
		if p.resizing >= 0 {
			cp := win.GetCursorPos()
			p.resizeTo(image.Pt(int(cp.X), int(cp.Y)), true)
			return 0
		}
		if p.dragging {
			cp := win.GetCursorPos()
			p.pos = image.Pt(int(cp.X), int(cp.Y)).Sub(p.dragOff)
			win.SetWindowPos(hwnd, win.HWND_TOPMOST, int32(p.pos.X), int32(p.pos.Y), 0, 0,
				win.SWP_NOSIZE|win.SWP_NOACTIVATE)
			return 0
		}
		// live cursor feedback for the resize zones
		win.SetCursor(win.LoadCursor(p.cursorForZone(p.zoneAt(image.Pt(int(win.GetCursorPos().X), int(win.GetCursorPos().Y))))))
		return 0
	case win.WM_LBUTTONUP:
		if p.resizing >= 0 {
			p.resizing = -1
			win.ReleaseCapture()
			cp := win.GetCursorPos()
			p.resizeTo(image.Pt(int(cp.X), int(cp.Y)), false) // final quality pass
			return 0
		}
		if p.dragging {
			p.dragging = false
			win.ReleaseCapture()
		}
		return 0
	case win.WM_LBUTTONDBLCLK:
		p.close()
		return 0
	case win.WM_RBUTTONUP:
		p.showMenu()
		return 0
	case win.WM_MOUSEWHEEL:
		d := int(win.HiWord(wp)) / 120
		if win.KeyDown(win.VK_CONTROL) {
			nv := int(p.alpha) + d*25
			if nv < 20 {
				nv = 20
			}
			if nv > 255 {
				nv = 255
			}
			p.alpha = byte(nv)
			p.render(false)
		} else if d != 0 {
			// zoom around the cursor so the point under it stays put
			factor := 1.0
			if d > 0 {
				factor = 1.12
			} else {
				factor = 1 / 1.12
			}
			if d > 1 || d < -1 {
				for i := 0; i < abs(d)-1; i++ {
					factor *= factor
				}
			}
			cp := win.GetCursorPos()
			p.zoomAt(image.Pt(int(cp.X), int(cp.Y)), p.zoom*factor)
		}
		return 0
	case win.WM_KEYDOWN:
		switch uint32(wp) {
		case win.VK_ESCAPE:
			p.close()
		case win.VK_DELETE:
			p.close()
		}
		if win.KeyDown(win.VK_CONTROL) && uint32(wp) == win.VK_C {
			p.copyToClipboard()
		}
		return 0
	case win.WM_SETCURSOR:
		if p.clickThru {
			return 0
		}
		cp := win.GetCursorPos()
		win.SetCursor(win.LoadCursor(p.cursorForZone(p.zoneAt(image.Pt(int(cp.X), int(cp.Y))))))
		return 1
	case win.WM_DESTROY:
		p.dispose()
		return 0
	}
	return win.DefWindowProc(hwnd, msg, wp, lp)
}

// zoneAt returns the resize zone under a screen point, or -1.
// 0=top-left 1=top 2=top-right 3=right 4=bottom-right 5=bottom 6=bottom-left 7=left
func (p *pinWindow) zoneAt(c image.Point) int {
	const m = 6
	r := image.Rect(p.pos.X, p.pos.Y, p.pos.X+p.w, p.pos.Y+p.h)
	if c.X < r.Min.X-m || c.X > r.Max.X+m || c.Y < r.Min.Y-m || c.Y > r.Max.Y+m {
		return -1
	}
	left := c.X <= r.Min.X+m
	right := c.X >= r.Max.X-m
	top := c.Y <= r.Min.Y+m
	bottom := c.Y >= r.Max.Y-m
	switch {
	case top && left:
		return 0
	case top && right:
		return 2
	case bottom && right:
		return 4
	case bottom && left:
		return 6
	case top:
		return 1
	case right:
		return 3
	case bottom:
		return 5
	case left:
		return 7
	}
	return -1
}

func (p *pinWindow) cursorForZone(zone int) uintptr {
	switch zone {
	case 0, 4:
		return win.LoadCursor(win.IDC_SIZENWSE)
	case 2, 6:
		return win.LoadCursor(win.IDC_SIZENESW)
	case 1, 5:
		return win.LoadCursor(win.IDC_SIZENS)
	case 3, 7:
		return win.LoadCursor(win.IDC_SIZEWE)
	}
	return win.LoadCursor(win.IDC_SIZEALL)
}

// baseSize is the displayed size at zoom 1 (after rotation).
func (p *pinWindow) baseSize() (int, int) {
	bd := p.img.Bounds()
	w, h := bd.Dx(), bd.Dy()
	if p.angle == 90 || p.angle == 270 {
		w, h = h, w
	}
	return w, h
}

// computeResize returns the new top-left position and size for a proportional
// resize drag. Kept free of window state so it can be unit tested.
func computeResize(zone int, cur image.Point, r image.Rectangle, baseW, baseH int) (image.Point, int, int) {
	if baseW <= 0 || baseH <= 0 {
		return r.Min, r.Dx(), r.Dy()
	}
	aspect := float64(baseW) / float64(baseH)
	// For corners, pick the size on the aspect ratio diagonal that is closest
	// to the cursor: this keeps the dragged corner near the pointer instead of
	// jumping to the dominant axis.
	project := func(dx, dy int) (int, int) {
		w := (float64(dx) + float64(dy)/aspect) / (1 + 1/(aspect*aspect))
		if w < 1 {
			w = 1
		}
		return int(w + 0.5), int(w/aspect + 0.5)
	}
	left, top, right, bottom := r.Min.X, r.Min.Y, r.Max.X, r.Max.Y
	w, h := right-left, bottom-top
	nx, ny := left, top
	switch zone {
	case 0: // top-left, anchor bottom-right
		w, h = project(right-cur.X, bottom-cur.Y)
		nx, ny = right-w, bottom-h
	case 2: // top-right, anchor bottom-left
		w, h = project(cur.X-left, bottom-cur.Y)
		nx, ny = left, bottom-h
	case 4: // bottom-right, anchor top-left
		w, h = project(cur.X-left, cur.Y-top)
		nx, ny = left, top
	case 6: // bottom-left, anchor top-right
		w, h = project(right-cur.X, cur.Y-top)
		nx, ny = right-w, top
	case 1: // top edge, anchor bottom, keep horizontal centre
		h = bottom - cur.Y
		if h < 16 {
			h = 16
		}
		w = int(float64(h) * aspect)
		nx, ny = (left+right)/2-w/2, bottom-h
	case 5: // bottom edge
		h = cur.Y - top
		if h < 16 {
			h = 16
		}
		w = int(float64(h) * aspect)
		nx, ny = (left+right)/2-w/2, top
	case 7: // left edge, anchor right, keep vertical centre
		w = right - cur.X
		if w < 16 {
			w = 16
		}
		h = int(float64(w) / aspect)
		nx, ny = right-w, (top+bottom)/2-h/2
	case 3: // right edge
		w = cur.X - left
		if w < 16 {
			w = 16
		}
		h = int(float64(w) / aspect)
		nx, ny = left, (top+bottom)/2-h/2
	default:
		return r.Min, r.Dx(), r.Dy()
	}
	if w < 24 {
		w = 24
		h = int(float64(w) / aspect)
	}
	if w > 8000 {
		w = 8000
		h = int(float64(w) / aspect)
	}
	if h < 16 {
		h = 16
		w = int(float64(h) * aspect)
	}
	return image.Pt(nx, ny), w, h
}

// resizeTo applies a proportional resize for the active zone.
func (p *pinWindow) resizeTo(cur image.Point, fast bool) {
	baseW, baseH := p.baseSize()
	pos, w, _ := computeResize(p.resizing, cur, p.resizeRect, baseW, baseH)
	p.pos = pos
	p.zoom = float64(w) / float64(baseW)
	p.render(fast)
}

// zoomAt scales around a screen point (the point under the cursor stays put).
func (p *pinWindow) zoomAt(anchor image.Point, zoom float64) {
	if zoom < 0.05 {
		zoom = 0.05
	}
	if zoom > 20 {
		zoom = 20
	}
	baseW, baseH := p.baseSize()
	oldW := int(float64(baseW) * p.zoom)
	oldH := int(float64(baseH) * p.zoom)
	if oldW < 1 {
		oldW = 1
	}
	if oldH < 1 {
		oldH = 1
	}
	relX := float64(anchor.X-p.pos.X) / float64(oldW)
	relY := float64(anchor.Y-p.pos.Y) / float64(oldH)
	p.zoom = zoom
	newW := int(float64(baseW) * zoom)
	newH := int(float64(baseH) * zoom)
	p.pos = image.Pt(anchor.X-int(relX*float64(newW)), anchor.Y-int(relY*float64(newH)))
	p.render(false)
}

// setZoomCentered changes the zoom while keeping the pin's centre fixed.
func (p *pinWindow) setZoomCentered(zoom float64) {
	cx := p.pos.X + p.w/2
	cy := p.pos.Y + p.h/2
	p.zoomAt(image.Pt(cx, cy), zoom)
}

// fitToScreen scales the pin down so it fits the work area of its monitor.
func (p *pinWindow) fitToScreen() {
	wa := monitorWorkArea(image.Rect(p.pos.X, p.pos.Y, p.pos.X+1, p.pos.Y+1))
	baseW, baseH := p.baseSize()
	if baseW <= 0 || baseH <= 0 {
		return
	}
	maxW := wa.Dx() - 40
	maxH := wa.Dy() - 40
	if maxW < 64 {
		maxW = 64
	}
	if maxH < 64 {
		maxH = 64
	}
	z := float64(maxW) / float64(baseW)
	if zh := float64(maxH) / float64(baseH); zh < z {
		z = zh
	}
	if z > 1 {
		z = 1
	}
	p.setZoomCentered(z)
	// keep it on screen
	p.pos.X = wa.Min.X + (wa.Dx()-p.w)/2
	p.pos.Y = wa.Min.Y + (wa.Dy()-p.h)/2
	p.render(false)
}

func (p *pinWindow) dispose() {
	p.app.removePin(p)
	if p.surf != nil {
		p.surf.Close()
		p.surf = nil
	}
}

func (p *pinWindow) showMenu() {
	menu := win.CreatePopupMenu()
	defer win.DestroyMenu(menu)
	win.AppendMenu(menu, win.MF_STRING|win.MF_DEFAULT, 200, "复制")
	win.AppendMenu(menu, win.MF_STRING, 201, "另存为 PNG")
	win.AppendMenu(menu, win.MF_SEPARATOR, 0, "")
	sub := win.CreatePopupMenu()
	for _, v := range []int{100, 80, 60, 40, 20} {
		flags := uint32(win.MF_STRING)
		if int(p.alpha) == v*255/100 {
			flags |= win.MF_CHECKED
		}
		win.AppendMenu(sub, flags, uintptr(300+v), itoa(v)+"%")
	}
	win.AppendMenu(menu, win.MF_POPUP, sub, "不透明度")

	// proportional scale presets
	zsub := win.CreatePopupMenu()
	curPct := int(p.zoom*100 + 0.5)
	for _, v := range []int{25, 50, 75, 100, 125, 150, 200, 300} {
		flags := uint32(win.MF_STRING)
		if curPct == v {
			flags |= win.MF_CHECKED
		}
		win.AppendMenu(zsub, flags, uintptr(400+v), itoa(v)+"%")
	}
	win.AppendMenu(zsub, win.MF_SEPARATOR, 0, "")
	win.AppendMenu(zsub, win.MF_STRING, 500, "适应屏幕")
	win.AppendMenu(zsub, win.MF_STRING, 501, "还原 100%")
	win.AppendMenu(menu, win.MF_POPUP, zsub, "缩放比例")

	win.AppendMenu(menu, win.MF_STRING, 202, "旋转 90°")
	flags := uint32(win.MF_STRING)
	if p.clickThru {
		flags |= win.MF_CHECKED
	}
	win.AppendMenu(menu, flags, 204, "鼠标穿透")
	win.AppendMenu(menu, win.MF_SEPARATOR, 0, "")
	win.AppendMenu(menu, win.MF_STRING, 205, "关闭")

	cp := win.GetCursorPos()
	win.SetForegroundWindow(p.hwnd)
	cmd := int(win.TrackPopupMenu(menu, win.TPM_RETURNCMD|win.TPM_RIGHTBUTTON, cp.X, cp.Y, p.hwnd))
	win.PostMessage(p.hwnd, win.WM_NULL, 0, 0)
	switch {
	case cmd == 200:
		p.copyToClipboard()
	case cmd == 201:
		p.saveAs()
	case cmd == 202:
		p.angle = (p.angle + 90) % 360
		p.render(false)
	case cmd == 204:
		p.setClickThrough(!p.clickThru)
	case cmd == 205:
		p.close()
	case cmd >= 300 && cmd < 400:
		p.alpha = byte((cmd - 300) * 255 / 100)
		p.render(false)
	case cmd >= 400 && cmd < 500:
		p.setZoomCentered(float64(cmd-400) / 100)
	case cmd == 500:
		p.fitToScreen()
	case cmd == 501:
		p.setZoomCentered(1)
	}
}

// setClickThrough toggles WS_EX_TRANSPARENT so the pin ignores the mouse.
func (p *pinWindow) setClickThrough(v bool) {
	p.clickThru = v
	ex := win.GetWindowLongPtr(p.hwnd, win.GWL_EXSTYLE)
	if v {
		ex |= win.WS_EX_TRANSPARENT
	} else {
		ex &^= win.WS_EX_TRANSPARENT
	}
	win.SetWindowLongPtr(p.hwnd, win.GWL_EXSTYLE, ex)
}

func (p *pinWindow) copyToClipboard() {
	p.app.CopyImage(p.displayImage())
	p.app.Toast("贴图已复制")
}

func (p *pinWindow) saveAs() {
	path, err := p.app.SaveImage(p.displayImage(), "Pin")
	if err != nil {
		p.app.Toast("保存失败: " + err.Error())
		return
	}
	p.app.Toast("已保存: " + path)
}

func (p *pinWindow) displayImage() *image.RGBA { return p.displayImageQuality(true) }

func (p *pinWindow) displayImageQuality(high bool) *image.RGBA {
	src := p.img
	if p.angle != 0 {
		src = rotate90(src, p.angle)
	}
	w := int(float64(src.Bounds().Dx()) * p.zoom)
	h := int(float64(src.Bounds().Dy()) * p.zoom)
	if w == src.Bounds().Dx() && h == src.Bounds().Dy() {
		return src
	}
	if !high {
		return imgutil.ResizeNearest(src, max(1, w), max(1, h))
	}
	return imgutil.Resize(src, max(1, w), max(1, h))
}

// render rebuilds the layered surface and pushes it to the window.
// fast=true uses nearest-neighbour sampling and is throttled, so dragging a
// resize handle stays responsive; the caller does a final quality pass on
// mouse-up.
func (p *pinWindow) render(fast bool) {
	if fast {
		now := win.GetTickCount64()
		if now-p.lastRender < 30 {
			return
		}
		p.lastRender = now
	}
	img := p.displayImageQuality(!fast)
	bd := img.Bounds()
	w, h := bd.Dx(), bd.Dy()
	if w < 1 || h < 1 {
		return
	}
	// UpdateLayeredWindow is practical up to a few thousand pixels; refuse
	// absurd zoom levels instead of exhausting memory.
	if w > 8000 || h > 8000 {
		p.zoom = 8000.0 / float64(max(w, h)) * p.zoom
		img = p.displayImageQuality(!fast)
		bd = img.Bounds()
		w, h = bd.Dx(), bd.Dy()
	}
	if p.surf != nil {
		p.surf.Close()
	}
	c, err := win.NewCanvas(w, h)
	if err != nil {
		return
	}
	p.surf = c
	for y := 0; y < h; y++ {
		si := img.PixOffset(bd.Min.X, bd.Min.Y+y)
		di := y * w * 4
		for x := 0; x < w; x++ {
			c.Pix[di+0] = img.Pix[si+2]
			c.Pix[di+1] = img.Pix[si+1]
			c.Pix[di+2] = img.Pix[si+0]
			c.Pix[di+3] = 255
			si += 4
			di += 4
		}
	}
	p.w, p.h = w, h
	// Keep the pin anchored at the top-left when zooming.
	vs := monitorBounds(image.Rect(p.pos.X, p.pos.Y, p.pos.X+w, p.pos.Y+h))
	if p.pos.X+p.w > vs.Max.X {
		p.pos.X = vs.Max.X - p.w
	}
	if p.pos.Y+p.h > vs.Max.Y {
		p.pos.Y = vs.Max.Y - p.h
	}
	if p.pos.X < vs.Min.X {
		p.pos.X = vs.Min.X
	}
	if p.pos.Y < vs.Min.Y {
		p.pos.Y = vs.Min.Y
	}
	p.alpha = byte(max(20, int(p.alpha)))
	pushLayered(p.hwnd, c, p.pos, p.alpha)
}

func pushLayered(hwnd uintptr, c *win.Canvas, pos image.Point, alpha byte) {
	ptDst := win.POINT{X: int32(pos.X), Y: int32(pos.Y)}
	size := win.SIZE{Cx: int32(c.W), Cy: int32(c.H)}
	src := win.POINT{X: 0, Y: 0}
	bf := win.BLENDFUNCTION{BlendOp: win.AC_SRC_OVER, BlendFlags: 0, SourceConstantAlpha: alpha, AlphaFormat: win.AC_SRC_ALPHA}
	win.UpdateLayeredWindow(hwnd, 0, &ptDst, &size, c.DC, &src, 0, &bf, win.ULW_ALPHA)
}

func rotate90(src *image.RGBA, angle int) *image.RGBA {
	bd := src.Bounds()
	w, h := bd.Dx(), bd.Dy()
	steps := (angle / 90) % 4
	if steps < 0 {
		steps += 4
	}
	cur := src
	cw, ch := w, h
	for i := 0; i < steps; i++ {
		// clockwise 90°: dst(h-1-y, x) = src(x, y)
		dst := image.NewRGBA(image.Rect(0, 0, ch, cw))
		for y := 0; y < ch; y++ {
			for x := 0; x < cw; x++ {
				si := cur.PixOffset(bd.Min.X+x, bd.Min.Y+y)
				di := dst.PixOffset(ch-1-y, x)
				dst.Pix[di+0] = cur.Pix[si+0]
				dst.Pix[di+1] = cur.Pix[si+1]
				dst.Pix[di+2] = cur.Pix[si+2]
				dst.Pix[di+3] = 255
			}
		}
		cur = dst
		cw, ch = ch, cw
		bd = dst.Bounds()
	}
	return cur
}
