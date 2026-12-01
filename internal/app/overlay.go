package app

import (
	"image"
	"strings"
	"unsafe"

	"slideshoot/internal/capture"
	"slideshoot/internal/win"
)

type overlayState int

const (
	stSelecting overlayState = iota
	stEditing
)

type overlayMode int

const (
	modeShot overlayMode = iota
	modeScroll
	modeGif
)

type dragKind int

const (
	dragNone dragKind = iota
	dragCreate
	dragMove
	dragResize
	dragShape
	dragPen
)

const overlayClass = "SlideShoot.Overlay"

// overlay is the full-screen capture window: dimmed desktop, rubber-band
// selection and the annotation editor.
type overlay struct {
	app  *App
	hwnd uintptr
	virt image.Rectangle
	bg   *win.Canvas // pristine screenshot
	work *win.Canvas // composite that gets blitted to the window

	state     overlayState
	startMode overlayMode

	anchor image.Point
	sel    image.Rectangle
	mouse  image.Point
	inside bool

	shapes []*Shape
	active *Shape
	st     toolState

	tb    *toolbar
	hover int

	drag      dragKind
	dragStart image.Point
	dragOrig  image.Rectangle
	dragIndex int
	dragPos   image.Point

	textIdx        int
	edit           uintptr
	editOldProc    uintptr
	textCommitting bool
	numNext        int

	closed bool

	hintUntil uint64
}

func newOverlay(a *App) (*overlay, error) {
	virt := capture.VirtualScreen()
	bg, err := capture.CanvasOf(virt)
	if err != nil {
		return nil, err
	}
	work, err := win.NewCanvas(virt.Dx(), virt.Dy())
	if err != nil {
		bg.Close()
		return nil, err
	}
	o := &overlay{
		app:     a,
		virt:    virt,
		bg:      bg,
		work:    work,
		state:   stSelecting,
		st:      toolState{tool: ToolNone, color: swatches[0].Color, width: 3},
		hover:   -1,
		textIdx: -1,
		numNext: 1,
	}

	ensureClass(overlayClass, win.LoadCursor(win.IDC_CROSS), 0)
	o.hwnd = makeWindow(overlayClass, win.WS_EX_TOPMOST|win.WS_EX_TOOLWINDOW,
		win.WS_POPUP|win.WS_CLIPCHILDREN, int32(virt.Min.X), int32(virt.Min.Y), int32(virt.Dx()), int32(virt.Dy()), o.proc)
	if o.hwnd == 0 {
		bg.Close()
		work.Close()
		return nil, errCreateWindow
	}
	win.ShowWindow(o.hwnd, win.SW_SHOW)
	win.SetForegroundWindow(o.hwnd)
	win.SetFocus(o.hwnd)
	o.repaint()
	return o, nil
}

var errCreateWindow = &winError{"创建窗口失败"}

type winError struct{ s string }

func (e *winError) Error() string { return e.s }

func (o *overlay) close() {
	if o.closed {
		return
	}
	o.closed = true
	if o.app.overlay == o {
		o.app.overlay = nil
	}
	win.KillTimer(o.hwnd, 1)
	win.DestroyWindow(o.hwnd)
	o.dispose()
}

// dispose frees the GDI resources. Safe to call twice.
func (o *overlay) dispose() {
	if o.app.overlay == o {
		o.app.overlay = nil
	}
	o.edit = 0
	if o.bg != nil {
		o.bg.Close()
		o.bg = nil
	}
	if o.work != nil {
		o.work.Close()
		o.work = nil
	}
}

func (o *overlay) repaint() {
	win.InvalidateRect(o.hwnd, nil, false)
}

// ---- window proc -----------------------------------------------------------

func (o *overlay) proc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case win.WM_PAINT:
		var ps win.PAINTSTRUCT
		hdc := win.BeginPaint(hwnd, &ps)
		o.paint(hdc)
		win.EndPaint(hwnd, &ps)
		return 0
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_MOUSEMOVE:
		o.onMouseMove(win.LParamX(lp), win.LParamY(lp))
		return 0
	case win.WM_LBUTTONDOWN:
		o.onMouseDown(win.LParamX(lp), win.LParamY(lp))
		return 0
	case win.WM_LBUTTONUP:
		o.onMouseUp(win.LParamX(lp), win.LParamY(lp))
		return 0
	case win.WM_LBUTTONDBLCLK:
		o.onDoubleClick(win.LParamX(lp), win.LParamY(lp))
		return 0
	case win.WM_RBUTTONUP:
		o.close()
		return 0
	case win.WM_MOUSEWHEEL:
		o.changeWidth(int(win.HiWord(wp)) / 120)
		return 0
	case win.WM_KEYDOWN:
		o.onKey(uint32(wp))
		return 0
	case win.WM_CTLCOLOREDIT:
		hdc := wp
		win.SetBkMode(hdc, win.TRANSPARENT)
		win.SetTextColor(hdc, o.st.color)
		return win.GetStockObject(win.NULL_BRUSH)
	case win.WM_COMMAND:
		return 0
	case win.WM_SETCURSOR:
		o.applyCursor()
		return 1
	case win.WM_DESTROY:
		o.dispose()
		return 0
	}
	return win.DefWindowProc(hwnd, msg, wp, lp)
}

// ---- painting --------------------------------------------------------------

func (o *overlay) paint(hdc uintptr) {
	if o.work == nil || o.bg == nil {
		return
	}
	win.SetViewportOrgEx(o.work.DC, 0, 0)
	win.SelectClipRgn(o.work.DC, 0)
	// 1. fresh background
	win.BitBlt(o.work.DC, 0, 0, int32(o.work.W), int32(o.work.H), o.bg.DC, 0, 0, win.SRCCOPY)
	// 2. dim everything, then punch a hole for the selection
	win.SetViewportOrgEx(o.work.DC, 0, 0)
	o.work.AlphaFill(o.work.Rect(), win.RGB(0, 0, 0), 105)
	if !o.sel.Empty() {
		win.BitBlt(o.work.DC, int32(o.sel.Min.X), int32(o.sel.Min.Y), int32(o.sel.Dx()), int32(o.sel.Dy()),
			o.bg.DC, int32(o.sel.Min.X), int32(o.sel.Min.Y), win.SRCCOPY)
	}
	// 3. annotations clipped to the selection
	if len(o.shapes) > 0 || o.active != nil {
		if !o.sel.Empty() {
			rgn := win.CreateRectRgn(int32(o.sel.Min.X), int32(o.sel.Min.Y), int32(o.sel.Max.X), int32(o.sel.Max.Y))
			win.SelectClipRgn(o.work.DC, rgn)
			all := append([]*Shape{}, o.shapes...)
			if o.active != nil {
				all = append(all, o.active)
			}
			drawShapes(o.work, o.bg, all, image.Point{})
			win.DeleteObject(rgn)
			win.SelectClipRgn(o.work.DC, 0)
		}
	}
	// 4. chrome
	if o.state == stSelecting && o.drag == dragNone {
		o.drawCrosshair()
	}
	if !o.sel.Empty() {
		o.drawSelectionChrome()
	}
	if o.state == stSelecting && o.sel.Empty() {
		o.drawStartHint()
	}
	if o.state == stEditing {
		o.tb = buildToolbar(o.work.DC, o.virt, o.sel, o.st, len(o.shapes) > 0)
		o.tb.hover = o.hover
		o.tb.draw(o.work.DC, o.st, len(o.shapes) > 0)
	}
	if o.state == stSelecting && o.app.cfg.ShowMagnifier {
		o.drawMagnifier()
	}

	win.BitBlt(hdc, 0, 0, int32(o.work.W), int32(o.work.H), o.work.DC, 0, 0, win.SRCCOPY)
}

func (o *overlay) drawCrosshair() {
	dc := o.work.DC
	p := o.mouse
	pen := win.CreatePen(win.PS_SOLID, 1, win.RGB(0x00, 0x9A, 0xE8))
	old := win.SelectObject(dc, pen)
	oldB := win.SelectObject(dc, win.GetStockObject(win.NULL_BRUSH))
	win.MoveToEx(dc, 0, int32(p.Y))
	win.LineTo(dc, int32(o.work.W), int32(p.Y))
	win.MoveToEx(dc, int32(p.X), 0)
	win.LineTo(dc, int32(p.X), int32(o.work.H))
	win.SelectObject(dc, oldB)
	win.SelectObject(dc, old)
	win.DeleteObject(pen)
}

func (o *overlay) drawSelectionChrome() {
	dc := o.work.DC
	r := o.sel
	// border: 1px accent, plus a 1px white halo for contrast
	pen := win.CreatePen(win.PS_SOLID, 1, win.RGB(0xFF, 0xFF, 0xFF))
	old := win.SelectObject(dc, pen)
	oldB := win.SelectObject(dc, win.GetStockObject(win.NULL_BRUSH))
	win.Rectangle(dc, int32(r.Min.X-2), int32(r.Min.Y-2), int32(r.Max.X+1), int32(r.Max.Y+1))
	win.SelectObject(dc, oldB)
	win.SelectObject(dc, old)
	win.DeleteObject(pen)

	pen = win.CreatePen(win.PS_SOLID, 1, colSelBorder)
	old = win.SelectObject(dc, pen)
	oldB = win.SelectObject(dc, win.GetStockObject(win.NULL_BRUSH))
	win.Rectangle(dc, int32(r.Min.X-1), int32(r.Min.Y-1), int32(r.Max.X), int32(r.Max.Y))
	win.SelectObject(dc, oldB)
	win.SelectObject(dc, old)
	win.DeleteObject(pen)

	if o.state != stEditing {
		o.drawSizeTag()
		return
	}
	// handles
	for _, p := range handlePoints(r) {
		hr := image.Rect(p.X-4, p.Y-4, p.X+4, p.Y+4)
		withSolid(dc, win.RGB(0xFF, 0xFF, 0xFF), func() {
			win.Ellipse(dc, int32(hr.Min.X), int32(hr.Min.Y), int32(hr.Max.X), int32(hr.Max.Y))
		})
		strokeRound(dc, hr, colSelBorder, 1, 4)
	}
	o.drawSizeTag()
}

func (o *overlay) drawSizeTag() {
	dc := o.work.DC
	txt := itoa(o.sel.Dx()) + " × " + itoa(o.sel.Dy())
	tw, th := measureText(dc, txt, 12, win.FW_NORMAL)
	if o.state == stSelecting && o.drag == dragNone {
		return
	}
	r := image.Rect(0, 0, tw+14, th+8)
	// prefer above the selection, otherwise inside the top-left corner
	x := o.sel.Min.X
	r = r.Add(image.Pt(x, o.sel.Min.Y-r.Dy()-6))
	if r.Min.Y < o.virt.Min.Y+2 {
		r = image.Rect(0, 0, tw+14, th+8).Add(image.Pt(o.sel.Min.X+2, o.sel.Min.Y+2))
	}
	// keep on screen horizontally
	if r.Max.X > o.virt.Max.X-2 {
		r = r.Sub(image.Pt(r.Max.X-(o.virt.Max.X-2), 0))
	}
	roundPanel(dc, r, win.RGB(0x1E, 0x1E, 0x1E), 0, 3)
	drawTextLabel(dc, r, txt, colWhite, 12, win.FW_NORMAL)
}

func (o *overlay) drawStartHint() {
	dc := o.work.DC
	txt := "拖拽鼠标选择截图区域 · 右键取消"
	switch o.startMode {
	case modeScroll:
		txt = "拖拽选择滚动截图区域 · 选好后滚动鼠标滚轮"
	case modeGif:
		txt = "拖拽选择录制区域 · Esc 取消"
	}
	tw, th := measureText(dc, txt, 13, win.FW_NORMAL)
	r := image.Rect(0, 0, tw+36, th+20)
	r = r.Add(image.Pt(o.virt.Min.X+(o.virt.Dx()-r.Dx())/2, o.virt.Min.Y+52))
	roundPanel(dc, r, win.RGB(0x1E, 0x1E, 0x1E), 0, 8)
	drawTextLabel(dc, r, txt, colWhite, 13, win.FW_NORMAL)
}

func (o *overlay) drawMagnifier() {
	dc := o.work.DC
	p := o.mouse
	const zoom = 8
	const cells = 13
	srcR := image.Rect(p.X-cells/2, p.Y-cells/2, p.X-cells/2+cells, p.Y-cells/2+cells)
	srcR = srcR.Intersect(image.Rect(0, 0, o.bg.W, o.bg.H))
	if srcR.Empty() {
		return
	}
	px := o.bg.PixelAt(p.X, p.Y)
	txt := "(" + itoa(p.X+o.virt.Min.X) + ", " + itoa(p.Y+o.virt.Min.Y) + ")  #" + hex(px)
	tw, _ := measureText(dc, txt, 11, win.FW_NORMAL)
	imgSide := cells * zoom
	boxW := imgSide + 8
	if tw+12 > boxW {
		boxW = tw + 12
	}
	box := image.Rect(0, 0, boxW, imgSide+26)
	x := p.X + 18
	y := p.Y + 18
	if x+box.Dx() > o.virt.Max.X-4 {
		x = p.X - 18 - box.Dx()
	}
	if y+box.Dy() > o.virt.Max.Y-4 {
		y = p.Y - 18 - box.Dy()
	}
	if x < o.virt.Min.X+4 {
		x = o.virt.Min.X + 4
	}
	if y < o.virt.Min.Y+4 {
		y = o.virt.Min.Y + 4
	}
	dst := image.Rect(x, y, x+box.Dx(), y+box.Dy())
	roundPanel(dc, dst, win.RGB(0x14, 0x14, 0x14), win.RGB(0x46, 0x46, 0x46), 4)
	imgR := image.Rect(dst.Min.X+4+(boxW-8-imgSide)/2, dst.Min.Y+4,
		dst.Min.X+4+(boxW-8-imgSide)/2+imgSide, dst.Min.Y+4+imgSide)
	win.SetStretchBltMode(dc, win.COLORONCOLOR)
	win.StretchBlt(dc, int32(imgR.Min.X), int32(imgR.Min.Y), int32(imgR.Dx()), int32(imgR.Dy()),
		o.bg.DC, int32(srcR.Min.X), int32(srcR.Min.Y), int32(srcR.Dx()), int32(srcR.Dy()), win.SRCCOPY)
	// crosshair over the centre cell
	cx := imgR.Min.X + imgR.Dx()/2
	cy := imgR.Min.Y + imgR.Dy()/2
	pen := win.CreatePen(win.PS_SOLID, 1, win.RGB(0xFF, 0x30, 0x30))
	old := win.SelectObject(dc, pen)
	win.MoveToEx(dc, int32(cx-zoom), int32(cy))
	win.LineTo(dc, int32(cx+zoom+1), int32(cy))
	win.MoveToEx(dc, int32(cx), int32(cy-zoom))
	win.LineTo(dc, int32(cx), int32(cy+zoom+1))
	win.SelectObject(dc, old)
	win.DeleteObject(pen)
	// label
	lab := image.Rect(dst.Min.X+4, imgR.Max.Y+3, dst.Max.X-4, dst.Max.Y-2)
	drawTextLabel(dc, lab, txt, win.RGB(0xDC, 0xDC, 0xDC), 11, win.FW_NORMAL)
}

func hex(c uint32) string {
	const digits = "0123456789ABCDEF"
	b := []byte{'#'}
	for i := 2; i >= 0; i-- {
		v := byte((c >> (i * 8)) & 0xFF)
		b = append(b, digits[v>>4], digits[v&0xF])
	}
	return string(b)
}

// ---- hit testing -----------------------------------------------------------

func handlePoints(r image.Rectangle) []image.Point {
	cx := (r.Min.X + r.Max.X) / 2
	cy := (r.Min.Y + r.Max.Y) / 2
	return []image.Point{
		{r.Min.X, r.Min.Y}, {cx, r.Min.Y}, {r.Max.X, r.Min.Y},
		{r.Max.X, cy}, {r.Max.X, r.Max.Y}, {cx, r.Max.Y},
		{r.Min.X, r.Max.Y}, {r.Min.X, cy},
	}
}

func (o *overlay) hitHandle(p image.Point) int {
	if o.sel.Empty() {
		return -1
	}
	for i, hp := range handlePoints(o.sel) {
		if abs(p.X-hp.X) <= 5 && abs(p.Y-hp.Y) <= 5 {
			return i
		}
	}
	return -1
}

// ---- input -----------------------------------------------------------------

func (o *overlay) onMouseMove(x, y int32) {
	p := image.Pt(int(x), int(y))
	o.mouse = p
	o.inside = p.In(o.virt)

	switch o.drag {
	case dragCreate:
		o.sel = rectFrom(o.anchor, p).Canon().Intersect(o.virt)
		o.repaint()
		return
	case dragMove:
		d := p.Sub(o.dragStart)
		r := o.dragOrig.Add(d)
		if r.Min.X < o.virt.Min.X {
			r = r.Sub(image.Pt(r.Min.X-o.virt.Min.X, 0))
		}
		if r.Min.Y < o.virt.Min.Y {
			r = r.Sub(image.Pt(0, r.Min.Y-o.virt.Min.Y))
		}
		if r.Max.X > o.virt.Max.X {
			r = r.Sub(image.Pt(r.Max.X-o.virt.Max.X, 0))
		}
		if r.Max.Y > o.virt.Max.Y {
			r = r.Sub(image.Pt(0, r.Max.Y-o.virt.Max.Y))
		}
		dd := r.Min.Sub(o.sel.Min)
		o.sel = r
		for _, s := range o.shapes {
			s.A = s.A.Add(dd)
			s.B = s.B.Add(dd)
			for i := range s.Points {
				s.Points[i] = s.Points[i].Add(dd)
			}
		}
		o.repaint()
		return
	case dragResize:
		o.resizeTo(p)
		o.repaint()
		return
	case dragShape:
		if o.active != nil {
			o.active.B = p
			o.repaint()
		}
		return
	case dragPen:
		if o.active != nil {
			n := len(o.active.Points)
			if n == 0 || dist2(o.active.Points[n-1], p) >= 4 {
				o.active.Points = append(o.active.Points, p)
				o.repaint()
			}
		}
		return
	}

	// hover feedback
	if o.state == stEditing {
		o.tb = buildToolbar(o.work.DC, o.virt, o.sel, o.st, len(o.shapes) > 0)
		h := o.tb.hit(p)
		if h != o.hover {
			o.hover = h
			o.repaint()
		}
		return
	}
	o.repaint()
}

func (o *overlay) onMouseDown(x, y int32) {
	p := image.Pt(int(x), int(y))
	o.mouse = p
	if o.state == stSelecting {
		o.anchor = p
		o.drag = dragCreate
		o.sel = image.Rectangle{}
		o.repaint()
		return
	}

	// text editing: any click commits the current text first
	if o.textIdx >= 0 {
		o.commitText()
	}

	// toolbar first
	if o.tb != nil {
		if idx := o.tb.hit(p); idx >= 0 {
			o.activateButton(idx)
			return
		}
	}
	// handles
	if h := o.hitHandle(p); h >= 0 {
		o.drag = dragResize
		o.dragIndex = h
		o.dragOrig = o.sel
		win.SetCapture(o.hwnd)
		return
	}
	if !p.In(o.sel) {
		// start a fresh selection
		o.shapes = nil
		o.textIdx = -1
		o.state = stSelecting
		o.anchor = p
		o.drag = dragCreate
		o.sel = image.Rectangle{}
		o.repaint()
		return
	}

	// near the border -> move
	if p.X-o.sel.Min.X <= 4 || o.sel.Max.X-p.X <= 4 || p.Y-o.sel.Min.Y <= 4 || o.sel.Max.Y-p.Y <= 4 {
		o.drag = dragMove
		o.dragStart = p
		o.dragOrig = o.sel
		win.SetCapture(o.hwnd)
		return
	}

	switch o.st.tool {
	case ToolNone:
		o.drag = dragMove
		o.dragStart = p
		o.dragOrig = o.sel
		win.SetCapture(o.hwnd)
	case ToolPen, ToolHighlight:
		o.active = &Shape{Tool: o.st.tool, Color: o.st.color, Width: o.st.width, Points: []image.Point{p}}
		o.drag = dragPen
		win.SetCapture(o.hwnd)
		o.repaint()
	case ToolText:
		o.startText(p)
	case ToolNumber:
		o.shapes = append(o.shapes, &Shape{Tool: ToolNumber, Color: o.st.color, Width: o.st.width, A: p, Num: o.numNext})
		o.numNext++
		o.repaint()
	default:
		o.active = &Shape{Tool: o.st.tool, Color: o.st.color, Width: o.st.width, A: p, B: p}
		o.drag = dragShape
	}
}

// windowRectAt finds the top-level window under a client-space point of the
// overlay and returns its bounds in virtual-screen canvas coordinates.
func (o *overlay) windowRectAt(p image.Point) (image.Rectangle, bool) {
	screen := p.Add(o.virt.Min)
	// Make ourselves transparent to hit-testing for a moment so
	// WindowFromPoint reports the window underneath.
	ex := win.GetWindowLongPtr(o.hwnd, win.GWL_EXSTYLE)
	win.SetWindowLongPtr(o.hwnd, win.GWL_EXSTYLE, ex|win.WS_EX_TRANSPARENT)
	hwnd := win.WindowFromPoint(int32(screen.X), int32(screen.Y))
	win.SetWindowLongPtr(o.hwnd, win.GWL_EXSTYLE, ex)
	if hwnd == 0 || hwnd == o.hwnd {
		return image.Rectangle{}, false
	}
	if root := win.GetAncestor(hwnd, 2 /*GA_ROOT*/); root != 0 {
		hwnd = root
	}
	if hwnd == o.hwnd {
		return image.Rectangle{}, false
	}
	var r win.RECT
	if win.DwmGetWindowAttribute(hwnd, 9 /*DWMWA_EXTENDED_FRAME_BOUNDS*/, unsafe.Pointer(&r), uint32(unsafe.Sizeof(r))) != 0 {
		var ok bool
		r, ok = win.GetWindowRect(hwnd)
		if !ok {
			return image.Rectangle{}, false
		}
	}
	rect := image.Rect(int(r.Left), int(r.Top), int(r.Right), int(r.Bottom))
	rect = rect.Intersect(o.virt)
	rect = rect.Sub(o.virt.Min).Add(image.Point{}) // canvas space
	if rect.Dx() < 16 || rect.Dy() < 16 {
		return image.Rectangle{}, false
	}
	return rect, true
}

func (o *overlay) onMouseUp(x, y int32) {
	p := image.Pt(int(x), int(y))
	switch o.drag {
	case dragCreate:
		o.drag = dragNone
		win.ReleaseCapture()
		if o.sel.Dx() >= 4 && o.sel.Dy() >= 4 {
			o.enterEditing()
		} else if r, ok := o.windowRectAt(o.mouse); ok {
			// A plain click selects the window underneath, like Snipaste.
			o.sel = r
			o.enterEditing()
		} else {
			o.sel = image.Rectangle{}
			o.repaint()
		}
	case dragShape:
		o.drag = dragNone
		win.ReleaseCapture()
		if o.active != nil {
			o.active.B = p
			r := rectFrom(o.active.A, o.active.B).Canon()
			if r.Dx() > 3 || r.Dy() > 3 {
				o.shapes = append(o.shapes, o.active)
			}
			o.active = nil
		}
		o.repaint()
	case dragPen:
		o.drag = dragNone
		win.ReleaseCapture()
		if o.active != nil {
			if len(o.active.Points) >= 2 {
				o.shapes = append(o.shapes, o.active)
			}
			o.active = nil
		}
		o.repaint()
	case dragMove, dragResize:
		o.drag = dragNone
		win.ReleaseCapture()
		if o.sel.Dx() < 4 || o.sel.Dy() < 4 {
			o.sel = o.dragOrig
		}
		o.repaint()
	}
}

func (o *overlay) onDoubleClick(x, y int32) {
	if o.state == stEditing && o.sel.Dx() > 0 {
		o.doCopy()
	}
}

func (o *overlay) resizeTo(p image.Point) {
	r := o.dragOrig
	switch o.dragIndex {
	case 0:
		r.Min = p
	case 1:
		r.Min.Y = p.Y
	case 2:
		r.Max.X, r.Min.Y = p.X, p.Y
	case 3:
		r.Max.X = p.X
	case 4:
		r.Max = p
	case 5:
		r.Max.Y = p.Y
	case 6:
		r.Min.X, r.Max.Y = p.X, p.Y
	case 7:
		r.Min.X = p.X
	}
	r = r.Canon()
	// clamp to the virtual screen
	if r.Min.X < o.virt.Min.X {
		r.Min.X = o.virt.Min.X
	}
	if r.Min.Y < o.virt.Min.Y {
		r.Min.Y = o.virt.Min.Y
	}
	if r.Max.X > o.virt.Max.X {
		r.Max.X = o.virt.Max.X
	}
	if r.Max.Y > o.virt.Max.Y {
		r.Max.Y = o.virt.Max.Y
	}
	if r.Dx() < 4 {
		r.Max.X = r.Min.X + 4
	}
	if r.Dy() < 4 {
		r.Max.Y = r.Min.Y + 4
	}
	o.sel = r
}

func (o *overlay) enterEditing() {
	o.state = stEditing
	o.st.tool = ToolNone
	o.hover = -1
	o.repaint()
}

func (o *overlay) changeWidth(delta int) {
	if delta == 0 {
		return
	}
	idx := 0
	for i, w := range widths {
		if w == o.st.width {
			idx = i
		}
	}
	idx += delta
	if idx < 0 {
		idx = 0
	}
	if idx >= len(widths) {
		idx = len(widths) - 1
	}
	o.st.width = widths[idx]
	o.repaint()
}

func (o *overlay) applyCursor() {
	if o.state == stSelecting {
		win.SetCursor(win.LoadCursor(win.IDC_CROSS))
		return
	}
	p := o.mouse
	if o.tb != nil && o.tb.hit(p) >= 0 {
		win.SetCursor(win.LoadCursor(win.IDC_ARROW))
		return
	}
	switch o.hitHandle(p) {
	case 0, 4:
		win.SetCursor(win.LoadCursor(win.IDC_SIZENWSE))
		return
	case 2, 6:
		win.SetCursor(win.LoadCursor(win.IDC_SIZENESW))
		return
	case 1, 5:
		win.SetCursor(win.LoadCursor(win.IDC_SIZENS))
		return
	case 3, 7:
		win.SetCursor(win.LoadCursor(win.IDC_SIZEWE))
		return
	}
	if p.In(o.sel) {
		if o.st.tool == ToolNone {
			win.SetCursor(win.LoadCursor(win.IDC_SIZEALL))
		} else {
			win.SetCursor(win.LoadCursor(win.IDC_CROSS))
		}
		return
	}
	win.SetCursor(win.LoadCursor(win.IDC_ARROW))
}

// ---- toolbar actions -------------------------------------------------------

func (o *overlay) activateButton(idx int) {
	if idx < 0 || idx >= len(o.tb.btns) {
		return
	}
	b := o.tb.btns[idx]
	switch b.kind {
	case btnTool:
		o.st.tool = b.tool
		o.hover = -1
	case btnColor:
		o.st.color = b.color
	case btnWidth:
		if b.action == "thin" {
			o.changeWidth(-1)
		} else {
			o.changeWidth(1)
		}
		return
	case btnAction:
		switch b.action {
		case "undo":
			o.undo()
		case "scroll":
			o.finish(modeScroll)
			return
		case "gif":
			o.finish(modeGif)
			return
		case "save":
			o.doSave()
			return
		case "copy":
			o.doCopy()
			return
		case "dock":
			o.doPin()
			return
		case "close":
			o.close()
			return
		}
	}
	o.repaint()
}

func (o *overlay) undo() {
	if o.textIdx >= 0 {
		o.cancelText()
	}
	if len(o.shapes) == 0 {
		return
	}
	o.shapes = o.shapes[:len(o.shapes)-1]
	o.repaint()
}

func (o *overlay) finish(mode overlayMode) {
	if o.sel.Empty() {
		return
	}
	sel := o.sel.Add(o.virt.Min) // to screen coordinates
	o.close()
	switch mode {
	case modeScroll:
		o.app.startScrollSession(sel)
	case modeGif:
		o.app.startGifSession(sel)
	}
}

// ---- keyboard --------------------------------------------------------------

func (o *overlay) onKey(vk uint32) {
	ctrl := win.KeyDown(win.VK_CONTROL)
	if o.textIdx >= 0 {
		// Keyboard input belongs to the text editor.
		return
	}
	switch {
	case vk == win.VK_ESCAPE:
		if o.state == stEditing {
			if o.st.tool != ToolNone {
				o.st.tool = ToolNone
				o.repaint()
				return
			}
			o.close()
			return
		}
		o.close()
	case vk == win.VK_RETURN:
		if o.state == stEditing {
			o.doCopy()
		}
	case ctrl && vk == win.VK_C:
		if o.state == stEditing {
			o.doCopy()
		}
	case ctrl && vk == win.VK_S:
		if o.state == stEditing {
			o.doSave()
		}
	case ctrl && vk == win.VK_Z:
		o.undo()
	case ctrl && vk == win.VK_A:
		if o.state == stEditing {
			o.sel = o.virt
			o.repaint()
		}
	case vk == win.VK_LEFT || vk == win.VK_RIGHT || vk == win.VK_UP || vk == win.VK_DOWN:
		o.nudge(vk, ctrl)
	case vk == win.VK_OEM_PLUS || vk == 0x6B: // '+'
		o.changeWidth(1)
	case vk == win.VK_OEM_MINUS || vk == 0x6D:
		o.changeWidth(-1)
	case vk == win.VK_C && !ctrl:
		// Copy the colour under the cursor (Snipaste's "C" shortcut).
		if o.state == stSelecting {
			px := o.bg.PixelAt(o.mouse.X, o.mouse.Y)
			_ = win.SetClipboardText(hex(px))
			o.app.Toast("颜色 " + hex(px) + " 已复制")
			o.close()
		}
	case vk == win.VK_F1:
		o.close()
	}
}

func (o *overlay) nudge(vk uint32, big bool) {
	step := 1
	if big {
		step = 10
	}
	if o.state == stSelecting {
		return
	}
	d := image.Point{}
	switch vk {
	case win.VK_LEFT:
		d.X = -step
	case win.VK_RIGHT:
		d.X = step
	case win.VK_UP:
		d.Y = -step
	case win.VK_DOWN:
		d.Y = step
	}
	r := o.sel.Add(d)
	if r.Min.X >= o.virt.Min.X && r.Min.Y >= o.virt.Min.Y && r.Max.X <= o.virt.Max.X && r.Max.Y <= o.virt.Max.Y {
		o.sel = r
		for _, s := range o.shapes {
			s.A = s.A.Add(d)
			s.B = s.B.Add(d)
			for i := range s.Points {
				s.Points[i] = s.Points[i].Add(d)
			}
		}
	}
	o.repaint()
}

// ---- text shapes -----------------------------------------------------------

// startText opens a native EDIT control on top of the selection so that IME
// input (e.g. Chinese pinyin) works exactly like in any other app.
func (o *overlay) startText(p image.Point) {
	size := 16 + o.st.width*3
	s := &Shape{Tool: ToolText, Color: o.st.color, Width: o.st.width, A: p, Text: "", FontSize: size}
	o.shapes = append(o.shapes, s)
	o.textIdx = len(o.shapes) - 1
	o.openTextEdit(p, size)
	o.repaint()
}

func (o *overlay) openTextEdit(p image.Point, size int) {
	w := 320
	if p.X+w > o.sel.Max.X {
		w = o.sel.Max.X - p.X - 4
	}
	if w < 60 {
		w = 60
	}
	h := size * 2
	if p.Y+h > o.sel.Max.Y {
		h = o.sel.Max.Y - p.Y - 2
	}
	if h < 24 {
		h = 24
	}
	const (
		esLeft      = 0x0000
		esMultiline = 0x0004
		esNoHideSel = 0x0100
	)
	hwnd := win.CreateWindowEx(0, win.UTF16("EDIT"), win.UTF16(""),
		win.WS_CHILD|win.WS_VISIBLE|esLeft|esMultiline|esNoHideSel,
		int32(p.X), int32(p.Y), int32(w), int32(h), o.hwnd, 0, win.GetModuleHandle())
	if hwnd == 0 {
		return
	}
	f := getFont(size, win.FW_NORMAL)
	win.SetWindowFont(hwnd, f.H)
	o.edit = hwnd
	registerWnd(hwnd, o.editProc)
	o.editOldProc = win.SetWindowLongPtr(hwnd, win.GWLP_WNDPROC, wndCallback)
	win.SetFocus(hwnd)
}

func (o *overlay) editProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case win.WM_KEYDOWN:
		switch uint32(wp) {
		case win.VK_ESCAPE:
			o.cancelText()
			return 0
		case win.VK_RETURN:
			if win.KeyDown(win.VK_SHIFT) {
				break // insert a line break
			}
			o.commitText()
			return 0
		}
	case win.WM_CHAR:
		if wp == 27 || wp == 13 {
			return 0
		}
	case win.WM_KILLFOCUS:
		// Clicking elsewhere commits the text.
		if o.textIdx >= 0 && !o.textCommitting {
			o.commitText()
		}
	}
	return win.CallWindowProc(o.editOldProc, hwnd, msg, wp, lp)
}

func (o *overlay) closeTextEdit() {
	if o.edit != 0 {
		h := o.edit
		o.edit = 0
		win.DestroyWindow(h)
	}
	if !o.closed {
		win.SetFocus(o.hwnd)
	}
}

func (o *overlay) commitText() {
	if o.textCommitting {
		return
	}
	o.textCommitting = true
	defer func() { o.textCommitting = false }()
	if o.textIdx < 0 || o.textIdx >= len(o.shapes) {
		o.closeTextEdit()
		o.textIdx = -1
		return
	}
	txt := ""
	if o.edit != 0 {
		txt = win.GetWindowText(o.edit)
		txt = strings.ReplaceAll(txt, "\r\n", "\n")
		txt = strings.TrimRight(txt, "\n")
	}
	s := o.shapes[o.textIdx]
	if txt == "" {
		o.shapes = append(o.shapes[:o.textIdx], o.shapes[o.textIdx+1:]...)
	} else {
		s.Text = txt
	}
	o.textIdx = -1
	o.closeTextEdit()
	o.repaint()
}

func (o *overlay) cancelText() {
	if o.textCommitting {
		return
	}
	o.textCommitting = true
	defer func() { o.textCommitting = false }()
	if o.textIdx >= 0 && o.textIdx < len(o.shapes) {
		o.shapes = append(o.shapes[:o.textIdx], o.shapes[o.textIdx+1:]...)
	}
	o.textIdx = -1
	o.closeTextEdit()
	o.repaint()
}

// ---- export ----------------------------------------------------------------

func (o *overlay) export() *win.Canvas {
	r := o.sel
	c, err := win.NewCanvas(r.Dx(), r.Dy())
	if err != nil {
		return nil
	}
	win.SetViewportOrgEx(c.DC, int32(-r.Min.X), int32(-r.Min.Y))
	win.BitBlt(c.DC, int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()),
		o.bg.DC, int32(r.Min.X), int32(r.Min.Y), win.SRCCOPY)
	// Clip regions are in device coordinates, so the export canvas is already
	// exactly the selection: no extra clipping is needed.
	drawShapes(c, o.bg, o.shapes, r.Min)
	win.SetViewportOrgEx(c.DC, 0, 0)
	return c
}

func (o *overlay) doCopy() {
	if o.textIdx >= 0 {
		o.commitText()
	}
	c := o.export()
	if c == nil {
		return
	}
	img := c.Image()
	c.Close()
	if err := o.app.CopyImage(img); err != nil {
		o.app.Toast("复制失败: " + err.Error())
		return
	}
	o.close()
	o.app.Toast("已复制到剪贴板")
}

func (o *overlay) doSave() {
	if o.textIdx >= 0 {
		o.commitText()
	}
	c := o.export()
	if c == nil {
		return
	}
	img := c.Image()
	c.Close()
	path, err := o.app.SaveImage(img, "Shot")
	if err != nil {
		o.app.Toast("保存失败: " + err.Error())
		return
	}
	if o.app.cfg.CopyOnSave {
		_ = o.app.CopyImage(img)
	}
	o.close()
	o.app.Toast("已保存: " + path)
}

func (o *overlay) doPin() {
	if o.textIdx >= 0 {
		o.commitText()
	}
	c := o.export()
	if c == nil {
		return
	}
	img := c.Image()
	c.Close()
	at := o.sel.Min.Add(o.virt.Min)
	o.close()
	o.app.AddPin(img, at)
}

func dist2(a, b image.Point) int {
	dx, dy := a.X-b.X, a.Y-b.Y
	return dx*dx + dy*dy
}
