package app

import (
	"image"
	"unsafe"

	"slideshoot/internal/imgutil"
	"slideshoot/internal/win"
)

const previewClass = "SlideShoot.Preview"

type previewKind int

const (
	pkImage previewKind = iota
	pkGif
)

type previewBtn struct {
	action string
	label  string
	rect   image.Rectangle
}

const (
	previewBarH   = 46
	previewTitleH = 30
)

// previewWindow shows a finished capture: a still image or an animated GIF.
//
// It is deliberately borderless: a native caption would be re-scaled by the OS
// when the window is dragged to a monitor with different DPI, shrinking the
// client area and clipping the image / action bar. Drawing everything ourselves
// keeps the layout stable across mixed-DPI monitors.
type previewWindow struct {
	app  *App
	hwnd uintptr
	kind previewKind
	img  *image.RGBA
	rec  *imgutil.GifRecorder
	path string

	disp      *win.Canvas
	dw, dh    int
	clientW   int
	clientH   int
	imgRect   image.Rectangle
	barRect   image.Rectangle
	titleRect image.Rectangle
	closeRect image.Rectangle
	btns      []previewBtn
	hover     int
	hoverCls  bool
	frameIdx  int
	title     string

	dragging bool
	dragOff  image.Point
}

func fitSize(w, h int) (int, int) {
	sw := win.GetSystemMetrics(win.SM_CXSCREEN)
	sh := win.GetSystemMetrics(win.SM_CYSCREEN)
	maxW := int(float64(sw) * 0.7)
	maxH := int(float64(sh) * 0.72)
	if maxW < 320 {
		maxW = 320
	}
	if maxH < 240 {
		maxH = 240
	}
	if w <= maxW && h <= maxH {
		return w, h
	}
	sx := float64(maxW) / float64(w)
	sy := float64(maxH) / float64(h)
	s := sx
	if sy < s {
		s = sy
	}
	return max(64, int(float64(w)*s)), max(64, int(float64(h)*s))
}

// monitorDPIAt is kept for diagnostics/tests.
func monitorDPIAt(pt image.Point) uint32 {
	if dpi, _, ok := win.GetDpiForMonitor(win.MonitorFromPoint(int32(pt.X), int32(pt.Y))); ok && dpi > 0 {
		return dpi
	}
	return 96
}

func newPreview(a *App, img *image.RGBA, hint image.Point) (*previewWindow, error) {
	bd := img.Bounds()
	p := &previewWindow{app: a, kind: pkImage, img: img, hover: -1, frameIdx: -1}
	p.dw, p.dh = fitSize(bd.Dx(), bd.Dy())
	p.title = "截图预览  " + itoa(bd.Dx()) + " × " + itoa(bd.Dy())
	return p.init(hint)
}

func newGifPreview(a *App, rec *imgutil.GifRecorder, path string, hint image.Point) (*previewWindow, error) {
	p := &previewWindow{app: a, kind: pkGif, rec: rec, path: path, hover: -1, frameIdx: 0}
	if len(rec.Frames) > 0 {
		bd := rec.Frames[0].Bounds()
		p.dw, p.dh = fitSize(bd.Dx(), bd.Dy())
		p.title = "GIF 已保存  " + itoa(bd.Dx()) + " × " + itoa(bd.Dy()) + "  " + itoa(len(rec.Frames)) + " 帧"
	} else {
		p.dw, p.dh = 320, 200
		p.title = "GIF"
	}
	return p.init(hint)
}

func (p *previewWindow) init(hint image.Point) (_ *previewWindow, err error) {
	p.clientW = p.dw
	p.clientH = previewTitleH + p.dh + previewBarH
	work := monitorWorkArea(image.Rect(hint.X, hint.Y, hint.X+1, hint.Y+1))
	x := work.Min.X + (work.Dx()-p.clientW)/2
	y := work.Min.Y + (work.Dy()-p.clientH)/2
	if y < work.Min.Y {
		y = work.Min.Y
	}
	if x < work.Min.X {
		x = work.Min.X
	}

	ensureClass(previewClass, win.LoadCursor(win.IDC_ARROW), 0)
	p.hwnd = makeWindow(previewClass, win.WS_EX_TOOLWINDOW, win.WS_POPUP,
		int32(x), int32(y), int32(p.clientW), int32(p.clientH), p.proc)
	if p.hwnd == 0 {
		return nil, errCreateWindow
	}
	win.SetWindowIcon(p.hwnd, appIconBig, appIconSmall)

	p.disp, err = win.NewCanvas(p.dw, p.dh)
	if err != nil {
		win.DestroyWindow(p.hwnd)
		return nil, err
	}
	p.layout()
	p.refresh()
	win.ShowWindow(p.hwnd, win.SW_SHOW)
	win.SetForegroundWindow(p.hwnd)
	if p.kind == pkGif && len(p.rec.Frames) > 1 {
		delay := 100
		if len(p.rec.Delays) > 0 {
			delay = max(20, p.rec.Delays[0]*10)
		}
		win.SetTimer(p.hwnd, 1, uint32(delay))
	}
	return p, nil
}

func (p *previewWindow) layout() {
	p.titleRect = image.Rect(0, 0, p.clientW, previewTitleH)
	p.closeRect = image.Rect(p.clientW-36, 3, p.clientW-6, previewTitleH-3)
	p.imgRect = image.Rect(0, previewTitleH, p.dw, previewTitleH+p.dh)
	p.barRect = image.Rect(0, previewTitleH+p.dh, p.clientW, previewTitleH+p.dh+previewBarH)
	p.layoutButtons()
}

func (p *previewWindow) layoutButtons() {
	var labels [][2]string
	if p.kind == pkImage {
		labels = [][2]string{{"copy", "复制"}, {"save", "保存"}, {"pin", "贴图"}, {"close", "关闭"}}
	} else {
		labels = [][2]string{{"copyfile", "复制文件"}, {"openfile", "打开"}, {"open", "打开目录"}, {"close", "关闭"}}
	}
	p.btns = nil
	x := p.clientW - 12
	bh := 30
	by := p.barRect.Min.Y + (previewBarH-bh)/2
	for i := len(labels) - 1; i >= 0; i-- {
		tw, _ := measureTextNC(labels[i][1], 13, win.FW_NORMAL)
		bw := tw + 28
		x -= bw
		p.btns = append(p.btns, previewBtn{action: labels[i][0], label: labels[i][1],
			rect: image.Rect(x, by, x+bw, by+bh)})
		x -= 8
	}
}

func (p *previewWindow) refresh() {
	if p.kind == pkGif {
		if len(p.rec.Frames) == 0 {
			return
		}
		if p.frameIdx < 0 || p.frameIdx >= len(p.rec.Frames) {
			p.frameIdx = 0
		}
		p.blitPaletted(p.rec.Frames[p.frameIdx])
		return
	}
	if p.img != nil {
		scaled := imgutil.Resize(p.img, p.dw, p.dh)
		p.disp.SetImage(scaled, image.Point{})
	}
}

// blitPaletted scales a paletted frame into the display canvas using nearest
// neighbour (fast enough to animate at capture rate).
func (p *previewWindow) blitPaletted(fr *image.Paletted) {
	sb := fr.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	pal := fr.Palette
	lut := make([][3]byte, len(pal))
	for i, c := range pal {
		r, g, b, _ := c.RGBA()
		lut[i] = [3]byte{byte(b >> 8), byte(g >> 8), byte(r >> 8)}
	}
	dw, dh := p.dw, p.dh
	for y := 0; y < dh; y++ {
		sy := y * sh / dh
		si := fr.PixOffset(sb.Min.X, sb.Min.Y+sy)
		di := y * dw * 4
		for x := 0; x < dw; x++ {
			sx := x * sw / dw
			idx := fr.Pix[si+sx]
			if int(idx) < len(lut) {
				c := lut[idx]
				p.disp.Pix[di+0] = c[0]
				p.disp.Pix[di+1] = c[1]
				p.disp.Pix[di+2] = c[2]
				p.disp.Pix[di+3] = 255
			}
			di += 4
		}
	}
}

func (p *previewWindow) close() {
	if p.hwnd != 0 {
		win.DestroyWindow(p.hwnd)
	}
}

func (p *previewWindow) dispose() {
	p.app.removePreview(p)
	if p.disp != nil {
		p.disp.Close()
		p.disp = nil
	}
	p.hwnd = 0
}

func (p *previewWindow) proc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case win.WM_PAINT:
		var ps win.PAINTSTRUCT
		hdc := win.BeginPaint(hwnd, &ps)
		p.paint(hdc)
		win.EndPaint(hwnd, &ps)
		return 0
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_SIZE:
		p.clientW = int(win.LoWord(lp))
		p.clientH = int(win.HiWord(lp))
		p.layout()
		win.InvalidateRect(hwnd, nil, false)
		return 0
	case win.WM_MOUSEMOVE:
		pt := image.Pt(int(win.LParamX(lp)), int(win.LParamY(lp)))
		h := -1
		for i, b := range p.btns {
			if pt.In(b.rect) {
				h = i
			}
		}
		hc := pt.In(p.closeRect)
		if h != p.hover || hc != p.hoverCls {
			p.hover = h
			p.hoverCls = hc
			win.InvalidateRect(hwnd, nil, false)
		}
		if p.dragging {
			cp := win.GetCursorPos()
			np := image.Pt(int(cp.X), int(cp.Y)).Sub(p.dragOff)
			win.SetWindowPos(hwnd, 0, int32(np.X), int32(np.Y), 0, 0, win.SWP_NOSIZE|win.SWP_NOACTIVATE)
		}
		return 0
	case win.WM_LBUTTONDOWN:
		pt := image.Pt(int(win.LParamX(lp)), int(win.LParamY(lp)))
		if pt.In(p.closeRect) {
			p.close()
			return 0
		}
		if pt.Y < previewTitleH {
			cp := win.GetCursorPos()
			wr, _ := win.GetWindowRect(hwnd)
			p.dragging = true
			p.dragOff = image.Pt(int(cp.X)-int(wr.Left), int(cp.Y)-int(wr.Top))
			win.SetCapture(hwnd)
			return 0
		}
		for _, b := range p.btns {
			if pt.In(b.rect) {
				p.action(b.action)
				return 0
			}
		}
		return 0
	case win.WM_LBUTTONUP:
		if p.dragging {
			p.dragging = false
			win.ReleaseCapture()
		}
		return 0
	case win.WM_LBUTTONDBLCLK:
		if int(win.LParamY(lp)) < previewTitleH {
			p.close()
		}
		return 0
	case win.WM_SETCURSOR:
		if p.hover >= 0 || p.hoverCls {
			win.SetCursor(win.LoadCursor(win.IDC_HAND))
			return 1
		}
		win.SetCursor(win.LoadCursor(win.IDC_ARROW))
		return 1
	case win.WM_KEYDOWN:
		if uint32(wp) == win.VK_ESCAPE {
			p.close()
		}
		if win.KeyDown(win.VK_CONTROL) && uint32(wp) == win.VK_C {
			p.action("copy")
		}
		return 0
	case win.WM_TIMER:
		if wp == 1 && p.kind == pkGif && len(p.rec.Frames) > 0 {
			n := len(p.rec.Frames)
			p.frameIdx = (p.frameIdx + 1) % n
			p.refresh()
			win.InvalidateRect(hwnd, nil, false)
			delay := 10
			if p.frameIdx < len(p.rec.Delays) {
				delay = p.rec.Delays[p.frameIdx] * 10
			}
			if delay < 20 {
				delay = 20
			}
			win.SetTimer(hwnd, 1, uint32(delay))
		}
		return 0
	case win.WM_DESTROY:
		p.dispose()
		return 0
	}
	return win.DefWindowProc(hwnd, msg, wp, lp)
}

func (p *previewWindow) action(a string) {
	switch a {
	case "copy":
		if p.img != nil {
			if err := p.app.CopyImage(p.img); err != nil {
				p.app.Toast("复制失败: " + err.Error())
			} else {
				p.app.Toast("已复制到剪贴板")
			}
		}
	case "save":
		if p.img != nil {
			if path, err := p.app.SaveImage(p.img, "Shot"); err != nil {
				p.app.Toast("保存失败: " + err.Error())
			} else {
				p.app.Toast("已保存: " + path)
			}
		}
	case "pin":
		if p.img != nil {
			p.app.AddPin(p.img, p.pinPos())
			p.close()
		}
	case "copyfile":
		if p.path != "" {
			if err := win.SetClipboardFiles([]string{p.path}); err != nil {
				p.app.Toast("复制失败: " + err.Error())
			} else {
				p.app.Toast("GIF 文件已复制")
			}
		}
	case "openfile":
		if p.path != "" {
			win.ShellExecute(0, "open", p.path, "", "", 1)
		}
	case "open":
		if p.path != "" {
			win.ShellExecute(0, "open", "explorer.exe", "/select,"+p.path, "", 1)
		}
	case "close":
		p.close()
	}
}

func (p *previewWindow) pinPos() image.Point {
	wr, _ := win.GetWindowRect(p.hwnd)
	return image.Pt(int(wr.Left)+p.dw/2, int(wr.Top)+previewTitleH+p.dh/2)
}

func (p *previewWindow) paint(hdc uintptr) {
	win.SetViewportOrgEx(hdc, 0, 0)
	c, err := win.NewCanvas(p.clientW, p.clientH)
	if err != nil {
		return
	}
	defer c.Close()
	c.Clear(win.RGB(0x1E, 0x1E, 0x22))

	// --- title bar ---
	withSolid(c.DC, win.RGB(0x2A, 0x2A, 0x31), func() {
		win.Rectangle(c.DC, 0, 0, int32(p.clientW), int32(previewTitleH+1))
	})
	drawTextAt(c.DC, image.Pt(12, (previewTitleH-17)/2), p.title, win.RGB(0xEC, 0xEC, 0xF0), 13, win.FW_SEMIBOLD)
	// close button
	if p.hoverCls {
		fillRound(c.DC, p.closeRect, win.RGB(0xC4, 0x2B, 0x1C), 4)
	}
	cx, cy := p.closeRect.Min.X+11, p.closeRect.Min.Y+6
	pen := win.CreatePen(win.PS_SOLID, 2, win.RGB(0xE8, 0xE8, 0xEC))
	old := win.SelectObject(c.DC, pen)
	win.MoveToEx(c.DC, int32(cx-5), int32(cy))
	win.LineTo(c.DC, int32(cx+5), int32(cy+p.closeRect.Dy()-12))
	win.MoveToEx(c.DC, int32(cx+5), int32(cy))
	win.LineTo(c.DC, int32(cx-5), int32(cy+p.closeRect.Dy()-12))
	win.SelectObject(c.DC, old)
	win.DeleteObject(pen)

	// --- image ---
	if p.disp != nil {
		ix := (p.clientW - p.dw) / 2
		if ix < 0 {
			ix = 0
		}
		win.BitBlt(c.DC, int32(ix), previewTitleH, int32(p.dw), int32(p.dh), p.disp.DC, 0, 0, win.SRCCOPY)
	}

	// --- action bar ---
	withSolid(c.DC, win.RGB(0x26, 0x26, 0x2A), func() {
		win.Rectangle(c.DC, int32(p.barRect.Min.X), int32(p.barRect.Min.Y), int32(p.barRect.Max.X), int32(p.barRect.Max.Y))
	})
	info := "尺寸 " + itoa(p.dw) + " × " + itoa(p.dh)
	if p.kind == pkGif {
		info = "GIF · " + itoa(len(p.rec.Frames)) + " 帧"
		if p.path != "" {
			info += " · " + fileBase(p.path)
		}
	}
	drawTextAt(c.DC, image.Pt(14, p.barRect.Min.Y+(previewBarH-16)/2), info, win.RGB(0xA8, 0xA8, 0xB0), 12, win.FW_NORMAL)
	for i, b := range p.btns {
		hover := i == p.hover
		bg := win.RGB(0x3A, 0x3A, 0x40)
		fg := win.RGB(0xEC, 0xEC, 0xEC)
		if b.action == "close" {
			bg = win.RGB(0x34, 0x34, 0x3A)
		}
		if hover {
			bg = colAccent
			fg = win.RGB(0xFF, 0xFF, 0xFF)
		}
		fillRound(c.DC, b.rect, bg, 5)
		drawTextLabel(c.DC, b.rect, b.label, fg, 13, win.FW_NORMAL)
	}
	win.BitBlt(hdc, 0, 0, int32(p.clientW), int32(p.clientH), c.DC, 0, 0, win.SRCCOPY)
}

func fileBase(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '\\' || path[i] == '/' {
			return path[i+1:]
		}
	}
	return path
}

var _ = unsafe.Pointer(nil)
