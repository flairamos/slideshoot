package app

import (
	"image"

	"slideshoot/internal/win"
)

const toastClass = "SlideShoot.Toast"

// toast is a small transient notification stacked at the bottom right.
type toast struct {
	app   *App
	hwnd  uintptr
	text  string
	w, h  int
	timer uintptr
	dead  bool
}

func newToast(a *App, text string) (*toast, error) {
	ensureClass(toastClass, win.LoadCursor(win.IDC_ARROW), 0)
	t := &toast{app: a, text: text}
	tw, th := measureTextNC(text, 13, win.FW_NORMAL)
	t.w = tw + 40
	t.h = th + 26
	if t.w > 760 {
		t.w = 760
	}
	t.hwnd = makeWindow(toastClass, win.WS_EX_TOPMOST|win.WS_EX_TOOLWINDOW|win.WS_EX_NOACTIVATE,
		win.WS_POPUP, -2000, -2000, int32(t.w), int32(t.h), t.proc)
	if t.hwnd == 0 {
		return nil, errCreateWindow
	}
	rgn := win.CreateRoundRectRgn(0, 0, int32(t.w)+1, int32(t.h)+1, 20, 20)
	win.SetWindowRgn(t.hwnd, rgn, true)
	t.timer = win.SetTimer(t.hwnd, 1, 3800)
	win.ShowWindow(t.hwnd, win.SW_SHOWNOACTIVATE)
	return t, nil
}

func (t *toast) layout() {
	wa := win.WorkArea()
	y := int(wa.Bottom) - 12
	for i, other := range t.app.toasts {
		if other == t {
			y -= i * (t.h + 8)
			break
		}
	}
	x := int(wa.Right) - t.w - 16
	win.SetWindowPos(t.hwnd, win.HWND_TOPMOST, int32(x), int32(y-t.h), 0, 0,
		win.SWP_NOSIZE|win.SWP_NOACTIVATE|win.SWP_SHOWWINDOW)
	win.InvalidateRect(t.hwnd, nil, false)
}

func (t *toast) close() {
	if t.dead {
		return
	}
	t.dead = true
	t.app.removeToast(t)
	win.KillTimer(t.hwnd, 1)
	win.DestroyWindow(t.hwnd)
}

func (t *toast) onTimer(id uintptr) {
	if id == 1 && t.hwnd != 0 {
		t.close()
	}
}

func (t *toast) proc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case win.WM_PAINT:
		var ps win.PAINTSTRUCT
		hdc := win.BeginPaint(hwnd, &ps)
		t.paint(hdc)
		win.EndPaint(hwnd, &ps)
		return 0
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_TIMER:
		if wp == 1 {
			t.close()
		}
		return 0
	case win.WM_LBUTTONDOWN, win.WM_RBUTTONDOWN:
		t.close()
		return 0
	case win.WM_DESTROY:
		t.dead = true
		return 0
	}
	return win.DefWindowProc(hwnd, msg, wp, lp)
}

func (t *toast) paint(hdc uintptr) {
	r := image.Rect(0, 0, t.w, t.h)
	win.SetViewportOrgEx(hdc, 0, 0)
	c, err := win.NewCanvas(t.w, t.h)
	if err != nil {
		return
	}
	defer c.Close()
	roundPanel(c.DC, r, win.RGB(0x2A, 0x2A, 0x2E), win.RGB(0x44, 0x44, 0x4A), 8)
	drawTextLabel(c.DC, r.Inset(12), t.text, win.RGB(0xF2, 0xF2, 0xF2), 13, win.FW_NORMAL)
	win.BitBlt(hdc, 0, 0, int32(t.w), int32(t.h), c.DC, 0, 0, win.SRCCOPY)
}
