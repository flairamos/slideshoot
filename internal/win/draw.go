package win

import (
	"errors"
	"image"
	"image/color"
	"unsafe"
)

// Canvas is a 32bpp top-down DIB plus a memory DC. Pixels are stored as
// BGRA, exactly as GDI expects, and Pix aliases the DIB memory so drawing
// with GDI and reading pixels from Go both work on the same buffer.
type Canvas struct {
	W, H int
	DC   uintptr
	Bmp  uintptr
	Old  uintptr
	Pix  []byte
}

func NewCanvas(w, h int) (*Canvas, error) {
	if w <= 0 || h <= 0 {
		return nil, errors.New("win: invalid canvas size")
	}
	dc := CreateCompatibleDC(0)
	if dc == 0 {
		return nil, errors.New("win: CreateCompatibleDC failed")
	}
	bmi := BITMAPINFO{}
	bmi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bmi.BmiHeader))
	bmi.BmiHeader.BiWidth = int32(w)
	bmi.BmiHeader.BiHeight = -int32(h) // top-down
	bmi.BmiHeader.BiPlanes = 1
	bmi.BmiHeader.BiBitCount = 32
	bmi.BmiHeader.BiCompression = BI_RGB

	var bits unsafe.Pointer
	bmp := CreateDIBSection(dc, &bmi, DIB_RGB_COLORS, (**byte)(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		DeleteDC(dc)
		return nil, errors.New("win: CreateDIBSection failed")
	}
	old := SelectObject(dc, bmp)
	// GDI defaults that almost all our drawing wants.
	SetBkMode(dc, TRANSPARENT)
	SetStretchBltMode(dc, HALFTONE)

	c := &Canvas{W: w, H: h, DC: dc, Bmp: bmp, Old: old}
	c.Pix = unsafe.Slice((*byte)(bits), w*h*4)
	return c, nil
}

// WrapCanvas takes ownership of an existing DC/HBITMAP.
func WrapCanvas(w, h int, dc, bmp uintptr) *Canvas {
	return &Canvas{W: w, H: h, DC: dc, Bmp: bmp}
}

func (c *Canvas) Close() {
	if c == nil {
		return
	}
	if c.DC != 0 {
		if c.Old != 0 {
			SelectObject(c.DC, c.Old)
		}
		if c.Bmp != 0 {
			DeleteObject(c.Bmp)
		}
		DeleteDC(c.DC)
	}
	c.DC, c.Bmp, c.Old, c.Pix = 0, 0, 0, nil
}

func (c *Canvas) Rect() image.Rectangle { return image.Rect(0, 0, c.W, c.H) }

// Fill paints a solid rectangle.
func (c *Canvas) Fill(r image.Rectangle, rgb uint32) {
	br := CreateSolidBrush(rgb)
	rc := RECT{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}
	FillRect(c.DC, &rc, br)
	DeleteObject(br)
}

// Clear fills the whole canvas.
func (c *Canvas) Clear(rgb uint32) { c.Fill(c.Rect(), rgb) }

// Blit copies from src (canvas coordinates) to dst rect on this canvas.
func (c *Canvas) Blit(src *Canvas, dst, srcPt image.Rectangle) {
	BitBlt(c.DC, int32(dst.Min.X), int32(dst.Min.Y), int32(dst.Dx()), int32(dst.Dy()),
		src.DC, int32(srcPt.Min.X), int32(srcPt.Min.Y), SRCCOPY)
}

// Stretch draws src scaled into dst.
func (c *Canvas) Stretch(src *Canvas, dst, srcRect image.Rectangle) {
	StretchBlt(c.DC, int32(dst.Min.X), int32(dst.Min.Y), int32(dst.Dx()), int32(dst.Dy()),
		src.DC, int32(srcRect.Min.X), int32(srcRect.Min.Y), int32(srcRect.Dx()), int32(srcRect.Dy()), SRCCOPY)
}

// AlphaFill blends a solid colour over r using constant alpha.
func (c *Canvas) AlphaFill(r image.Rectangle, rgb uint32, alpha byte) {
	if r.Empty() || c.DC == 0 {
		return
	}
	// A 1x1 source stretched by AlphaBlend is the cheapest way to get a
	// translucent wash without touching pixels in Go. Note: the solid canvas
	// is cached and shared, so it must NOT be closed here.
	solid := colorCanvas(rgb)
	if solid == nil || solid.DC == 0 {
		return
	}
	AlphaBlend(c.DC, int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()),
		solid.DC, 0, 0, 1, 1, alpha)
}

var solidCache = map[uint32]*Canvas{}

func colorCanvas(rgb uint32) *Canvas {
	if c, ok := solidCache[rgb]; ok {
		return c
	}
	c, err := NewCanvas(1, 1)
	if err != nil {
		// Fall back to a one pixel canvas with no backing memory.
		return nil
	}
	c.Pix[0] = byte(rgb)
	c.Pix[1] = byte(rgb >> 8)
	c.Pix[2] = byte(rgb >> 16)
	c.Pix[3] = 255
	solidCache[rgb] = c
	return c
}

// Image converts the canvas to a premultiplied-free RGBA image (alpha 255).
func (c *Canvas) Image() *image.RGBA {
	GdiFlush()
	img := image.NewRGBA(image.Rect(0, 0, c.W, c.H))
	src := c.Pix
	dst := img.Pix
	n := c.W * c.H
	for i := 0; i < n; i++ {
		j := i * 4
		dst[j+0] = src[j+2]
		dst[j+1] = src[j+1]
		dst[j+2] = src[j+0]
		dst[j+3] = 255
	}
	return img
}

// ImageRegion converts a sub-rectangle of the canvas to RGBA.
func (c *Canvas) ImageRegion(r image.Rectangle) *image.RGBA {
	GdiFlush()
	r = r.Intersect(c.Rect())
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		si := ((r.Min.Y+y)*c.W + r.Min.X) * 4
		di := y * out.Stride
		for x := 0; x < r.Dx(); x++ {
			out.Pix[di+0] = c.Pix[si+2]
			out.Pix[di+1] = c.Pix[si+1]
			out.Pix[di+2] = c.Pix[si+0]
			out.Pix[di+3] = 255
			si += 4
			di += 4
		}
	}
	return out
}

// SetImage copies an RGBA image onto the canvas at pt.
func (c *Canvas) SetImage(img *image.RGBA, pt image.Point) {
	bd := img.Bounds()
	for y := 0; y < bd.Dy(); y++ {
		dy := pt.Y + y
		if dy < 0 || dy >= c.H {
			continue
		}
		for x := 0; x < bd.Dx(); x++ {
			dx := pt.X + x
			if dx < 0 || dx >= c.W {
				continue
			}
			si := img.PixOffset(bd.Min.X+x, bd.Min.Y+y)
			di := (dy*c.W + dx) * 4
			c.Pix[di+0] = img.Pix[si+2]
			c.Pix[di+1] = img.Pix[si+1]
			c.Pix[di+2] = img.Pix[si+0]
			c.Pix[di+3] = 255
		}
	}
}

// PixelAt returns the BGR colour at x,y.
func (c *Canvas) PixelAt(x, y int) uint32 {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		return 0
	}
	i := (y*c.W + x) * 4
	return uint32(c.Pix[i]) | uint32(c.Pix[i+1])<<8 | uint32(c.Pix[i+2])<<16
}

// Pixelate replaces the pixels in r with block-averaged blocks of size b.
func (c *Canvas) Pixelate(r image.Rectangle, b int) {
	r = r.Intersect(c.Rect())
	if r.Empty() || b < 2 {
		return
	}
	GdiFlush()
	for by := r.Min.Y; by < r.Max.Y; by += b {
		for bx := r.Min.X; bx < r.Max.X; bx += b {
			bw := min(b, r.Max.X-bx)
			bh := min(b, r.Max.Y-by)
			var rs, gs, bs, n int
			for y := by; y < by+bh; y++ {
				i := (y*c.W + bx) * 4
				for x := 0; x < bw; x++ {
					bs += int(c.Pix[i])
					gs += int(c.Pix[i+1])
					rs += int(c.Pix[i+2])
					n++
					i += 4
				}
			}
			if n == 0 {
				continue
			}
			br, bg, bb := byte(rs/n), byte(gs/n), byte(bs/n)
			for y := by; y < by+bh; y++ {
				i := (y*c.W + bx) * 4
				for x := 0; x < bw; x++ {
					c.Pix[i], c.Pix[i+1], c.Pix[i+2] = bb, bg, br
					i += 4
				}
			}
		}
	}
}

// ---- drawing primitives ----------------------------------------------------

// Pen returns a round-capped geometric pen.
func NewRoundPen(rgb uint32, width int) uintptr {
	if width < 1 {
		width = 1
	}
	lb := LOGBRUSH{LbStyle: BS_SOLID, LbColor: rgb}
	return ExtCreatePen(PS_GEOMETRIC|PS_SOLID|PS_ENDCAP_ROUND|PS_JOIN_ROUND, uint32(width), &lb, 0, nil)
}

// Font wraps an HFONT.
type Font struct{ H uintptr }

func NewFont(px int, weight int32) *Font {
	if px < 6 {
		px = 6
	}
	h := CreateFont(-int32(px), 0, weight, 0, 0, 0, DEFAULT_CHARSET, 0, 0, ANTIALIASED_QUALITY, 0, "Microsoft YaHei UI")
	if h == 0 {
		h = CreateFont(-int32(px), 0, weight, 0, 0, 0, DEFAULT_CHARSET, 0, 0, ANTIALIASED_QUALITY, 0, "Segoe UI")
	}
	return &Font{H: h}
}

func (f *Font) Close() {
	if f != nil && f.H != 0 {
		DeleteObject(f.H)
		f.H = 0
	}
}

// Measure returns the width and height of a single line of text.
func (f *Font) Measure(dc uintptr, s string) (w, h int) {
	old := SelectObject(dc, f.H)
	defer SelectObject(dc, old)
	cx, cy := GetTextExtentPoint32(dc, s)
	return int(cx), int(cy)
}

// DrawText draws single-line text at x,y with the given colour.
func (f *Font) DrawText(dc uintptr, x, y int32, s string, rgb uint32, bgMode int32) {
	old := SelectObject(dc, f.H)
	SetBkMode(dc, bgMode)
	SetTextColor(dc, rgb)
	TextOut(dc, x, y, s)
	SelectObject(dc, old)
}

// DrawTextBlock wraps text inside r.
func (f *Font) DrawTextBlock(dc uintptr, s string, r RECT, rgb uint32, format uint32) {
	old := SelectObject(dc, f.H)
	SetBkMode(dc, TRANSPARENT)
	SetTextColor(dc, rgb)
	rc := r
	DrawText(dc, s, &rc, format|DT_NOPREFIX)
	SelectObject(dc, old)
}

// setTextAlign is a no-op shim kept for clarity in measurement code.
func setTextAlign(dc uintptr, flags uint32) { pSetTextAlign.Call(dc, uintptr(flags)) }
func SetTextAlign(dc uintptr, flags uint32) { setTextAlign(dc, flags) }

// ---- colour helpers --------------------------------------------------------

// RGB packs 0xRRGGBB into a COLORREF (0x00BBGGRR).
func RGB(r, g, b uint32) uint32 { return r | g<<8 | b<<16 }

// RGBFromColor converts a color.Color to a COLORREF.
func RGBFromColor(c color.Color) uint32 {
	r, g, b, _ := c.RGBA()
	return uint32(r>>8) | uint32(g>>8)<<8 | uint32(b>>8)<<16
}

// HexColor converts 0xRRGGBB to a COLORREF (0x00BBGGRR).
func HexColor(v uint32) uint32 {
	return ((v >> 16) & 0xFF) | (v & 0xFF00) | ((v & 0xFF) << 16)
}
