// Package capture grabs pixels from the desktop with GDI BitBlt.
package capture

import (
	"errors"
	"image"

	"slideshoot/internal/win"
)

// VirtualScreen returns the bounding rectangle of all monitors in physical
// pixels. Requires per-monitor DPI awareness to be set first.
func VirtualScreen() image.Rectangle {
	x := win.GetSystemMetrics(win.SM_XVIRTUALSCREEN)
	y := win.GetSystemMetrics(win.SM_YVIRTUALSCREEN)
	w := win.GetSystemMetrics(win.SM_CXVIRTUALSCREEN)
	h := win.GetSystemMetrics(win.SM_CYVIRTUALSCREEN)
	if w <= 0 || h <= 0 {
		w = win.GetSystemMetrics(win.SM_CXSCREEN)
		h = win.GetSystemMetrics(win.SM_CYSCREEN)
		x, y = 0, 0
	}
	return image.Rect(int(x), int(y), int(x)+int(w), int(y)+int(h))
}

// Screen captures the entire virtual desktop.
func Screen() (*image.RGBA, error) {
	return Region(VirtualScreen())
}

// Region captures an arbitrary screen rectangle.
func Region(r image.Rectangle) (*image.RGBA, error) {
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return nil, errors.New("capture: empty region")
	}
	canvas, err := win.NewCanvas(r.Dx(), r.Dy())
	if err != nil {
		return nil, err
	}
	defer canvas.Close()

	src := win.GetDC(0)
	if src == 0 {
		return nil, errors.New("capture: GetDC failed")
	}
	defer win.ReleaseDC(0, src)

	ok := win.BitBlt(canvas.DC, 0, 0, int32(r.Dx()), int32(r.Dy()), src, int32(r.Min.X), int32(r.Min.Y),
		win.SRCCOPY|win.CAPTUREBLT)
	if !ok {
		ok = win.BitBlt(canvas.DC, 0, 0, int32(r.Dx()), int32(r.Dy()), src, int32(r.Min.X), int32(r.Min.Y), win.SRCCOPY)
	}
	if !ok {
		return nil, errors.New("capture: BitBlt failed")
	}
	return canvas.Image(), nil
}

// CanvasOf captures the virtual desktop into a Canvas, which is cheaper when
// the caller is going to composite with GDI anyway.
func CanvasOf(r image.Rectangle) (*win.Canvas, error) {
	c, err := win.NewCanvas(r.Dx(), r.Dy())
	if err != nil {
		return nil, err
	}
	src := win.GetDC(0)
	if src == 0 {
		c.Close()
		return nil, errors.New("capture: GetDC failed")
	}
	defer win.ReleaseDC(0, src)
	if !win.BitBlt(c.DC, 0, 0, int32(r.Dx()), int32(r.Dy()), src, int32(r.Min.X), int32(r.Min.Y), win.SRCCOPY|win.CAPTUREBLT) {
		win.BitBlt(c.DC, 0, 0, int32(r.Dx()), int32(r.Dy()), src, int32(r.Min.X), int32(r.Min.Y), win.SRCCOPY)
	}
	return c, nil
}
