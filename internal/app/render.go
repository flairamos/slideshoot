package app

import (
	"image"
	"math"
	"strings"

	"slideshoot/internal/win"
)

// Tool identifies an annotation tool.
type Tool int

const (
	ToolNone Tool = iota
	ToolRect
	ToolEllipse
	ToolArrow
	ToolPen
	ToolHighlight
	ToolText
	ToolMosaic
	ToolNumber
)

// Shape is one annotation. Coordinates are in virtual-screen canvas space.
type Shape struct {
	Tool     Tool
	Color    uint32
	Width    int
	A, B     image.Point
	Points   []image.Point
	Text     string
	FontSize int
	Num      int
}

func (s *Shape) bounds() image.Rectangle {
	switch s.Tool {
	case ToolPen, ToolHighlight:
		if len(s.Points) == 0 {
			return image.Rectangle{}
		}
		r := image.Rect(s.Points[0].X, s.Points[0].Y, s.Points[0].X, s.Points[0].Y)
		for _, p := range s.Points[1:] {
			if p.X < r.Min.X {
				r.Min.X = p.X
			}
			if p.Y < r.Min.Y {
				r.Min.Y = p.Y
			}
			if p.X > r.Max.X {
				r.Max.X = p.X
			}
			if p.Y > r.Max.Y {
				r.Max.Y = p.Y
			}
		}
		pad := s.Width*4 + 4
		return r.Inset(-pad)
	case ToolText:
		w, h := 400, s.FontSize*2
		lines := strings.Count(s.Text, "\n") + 1
		return image.Rect(s.A.X, s.A.Y, s.A.X+w, s.A.Y+h*lines)
	}
	return rectFrom(s.A, s.B).Canon()
}

// drawShape renders s onto dst. src is the untouched background used by the
// mosaic tool. origin is the coordinate in shape space that maps to dst(0,0).
func drawShape(dst, src *win.Canvas, s *Shape, origin image.Point) {
	dc := dst.DC
	switch s.Tool {
	case ToolRect:
		r := rectFrom(s.A, s.B).Canon()
		in := r.Inset(s.Width / 2)
		if in.Empty() {
			return
		}
		withPen(dc, s.Color, s.Width, func() {
			win.Rectangle(dc, int32(in.Min.X), int32(in.Min.Y), int32(in.Max.X), int32(in.Max.Y))
		})
	case ToolEllipse:
		r := rectFrom(s.A, s.B).Canon()
		in := r.Inset(s.Width / 2)
		if in.Empty() {
			return
		}
		withPen(dc, s.Color, s.Width, func() {
			win.Ellipse(dc, int32(in.Min.X), int32(in.Min.Y), int32(in.Max.X), int32(in.Max.Y))
		})
	case ToolArrow:
		drawArrow(dc, s.A, s.B, s.Color, s.Width)
	case ToolPen:
		drawPolyline(dc, s.Points, s.Color, s.Width, 255)
	case ToolHighlight:
		drawPolyline(dc, s.Points, s.Color, s.Width*4+4, 90)
	case ToolMosaic:
		r := rectFrom(s.A, s.B).Canon()
		blitPixelated(dst, src, r, 6+s.Width*3, origin)
	case ToolText:
		drawTextShape(dc, s)
	case ToolNumber:
		drawNumber(dc, s.A, s.Num, s.Color, s.Width)
	}
}

func drawShapes(dst, src *win.Canvas, shapes []*Shape, origin image.Point) {
	if len(shapes) == 0 {
		return
	}
	// Mosaics first so they sample the clean background underneath.
	for _, s := range shapes {
		if s.Tool == ToolMosaic {
			drawShape(dst, src, s, origin)
		}
	}
	for _, s := range shapes {
		if s.Tool != ToolMosaic {
			drawShape(dst, src, s, origin)
		}
	}
}

func drawArrow(dc uintptr, a, b image.Point, color uint32, width int) {
	dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
	l := math.Hypot(dx, dy)
	if l < 1 {
		return
	}
	ux, uy := dx/l, dy/l
	head := math.Max(12, float64(width)*3.5)
	if head > l {
		head = l
	}
	// Stop the shaft a little before the tip so the round cap doesn't poke out.
	sx := float64(b.X) - ux*head*0.55
	sy := float64(b.Y) - uy*head*0.55
	withPen(dc, color, width, func() {
		win.MoveToEx(dc, int32(a.X), int32(a.Y))
		win.LineTo(dc, int32(sx), int32(sy))
	})
	px, py := -uy, ux
	hx := float64(b.X) - ux*head
	hy := float64(b.Y) - uy*head
	w := head * 0.42
	withSolid(dc, color, func() {
		win.Polygon(dc, []win.POINT{
			{X: int32(b.X), Y: int32(b.Y)},
			{X: int32(hx + px*w), Y: int32(hy + py*w)},
			{X: int32(hx - px*w), Y: int32(hy - py*w)},
		})
	})
}

// drawPolyline draws a stroke; when alpha < 255 the stroke is rendered into a
// scratch canvas and alpha-blended (GDI has no translucent pens).
func drawPolyline(dc uintptr, pts []image.Point, color uint32, width int, alpha byte) {
	if len(pts) < 2 {
		if len(pts) == 1 {
			withSolid(dc, color, func() {
				win.Ellipse(dc, int32(pts[0].X-width/2), int32(pts[0].Y-width/2),
					int32(pts[0].X+width/2+1), int32(pts[0].Y+width/2+1))
			})
		}
		return
	}
	po := make([]win.POINT, len(pts))
	for i, p := range pts {
		po[i] = win.POINT{X: int32(p.X), Y: int32(p.Y)}
	}
	if alpha >= 250 {
		withPen(dc, color, width, func() {
			win.Polyline(dc, po)
		})
		return
	}
	// Scratch canvas covering the stroke.
	r := image.Rect(pts[0].X, pts[0].Y, pts[0].X, pts[0].Y)
	for _, p := range pts[1:] {
		if p.X < r.Min.X {
			r.Min.X = p.X
		}
		if p.Y < r.Min.Y {
			r.Min.Y = p.Y
		}
		if p.X > r.Max.X {
			r.Max.X = p.X
		}
		if p.Y > r.Max.Y {
			r.Max.Y = p.Y
		}
	}
	pad := width + 2
	r = r.Inset(-pad)
	tmp, err := win.NewCanvas(r.Dx(), r.Dy())
	if err != nil {
		return
	}
	defer tmp.Close()
	win.SetViewportOrgEx(tmp.DC, int32(-r.Min.X), int32(-r.Min.Y))
	withPen(tmp.DC, color, width, func() {
		win.Polyline(tmp.DC, po)
	})
	win.SetViewportOrgEx(tmp.DC, 0, 0)
	win.AlphaBlend(dc, int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()),
		tmp.DC, 0, 0, int32(r.Dx()), int32(r.Dy()), alpha)
}

func drawTextShape(dc uintptr, s *Shape) {
	font := getFont(s.FontSize, win.FW_NORMAL)
	lines := strings.Split(s.Text, "\n")
	y := s.A.Y
	lineH := int(float64(s.FontSize) * 1.28)
	for _, ln := range lines {
		// subtle shadow for legibility over busy backgrounds
		font.DrawText(dc, int32(s.A.X+1), int32(y+1), ln, win.RGB(0, 0, 0), win.TRANSPARENT)
		font.DrawText(dc, int32(s.A.X), int32(y), ln, s.Color, win.TRANSPARENT)
		y += lineH
	}
}

func drawNumber(dc uintptr, p image.Point, num int, color uint32, width int) {
	r := 11 + width
	withSolid(dc, color, func() {
		win.Ellipse(dc, int32(p.X-r), int32(p.Y-r), int32(p.X+r), int32(p.Y+r))
	})
	txt := itoa(num)
	f := getFont(r*2-4, win.FW_BOLD)
	w, h := f.Measure(dc, txt)
	// pick black text on light colours
	tc := colWhite
	if isLight(color) {
		tc = win.RGB(0x10, 0x10, 0x10)
	}
	f.DrawText(dc, int32(p.X-w/2), int32(p.Y-h/2), txt, tc, win.TRANSPARENT)
}

func isLight(c uint32) bool {
	r := int(c & 0xFF)
	g := int((c >> 8) & 0xFF)
	b := int((c >> 16) & 0xFF)
	return (r*299+g*587+b*114)/1000 > 150
}

// blitPixelated copies a block-averaged version of src[r] into dst at
// r shifted by -origin.
func blitPixelated(dst, src *win.Canvas, r image.Rectangle, block int, origin image.Point) {
	if block < 2 {
		block = 2
	}
	sr := r.Intersect(src.Rect())
	if sr.Empty() {
		return
	}
	for by := sr.Min.Y; by < sr.Max.Y; by += block {
		for bx := sr.Min.X; bx < sr.Max.X; bx += block {
			bw := min(block, sr.Max.X-bx)
			bh := min(block, sr.Max.Y-by)
			var rs, gs, bs, n int
			for y := by; y < by+bh; y++ {
				i := (y*src.W + bx) * 4
				for x := 0; x < bw; x++ {
					bs += int(src.Pix[i])
					gs += int(src.Pix[i+1])
					rs += int(src.Pix[i+2])
					n++
					i += 4
				}
			}
			if n == 0 {
				continue
			}
			ar, ag, ab := byte(rs/n), byte(gs/n), byte(bs/n)
			dx, dy := bx-origin.X, by-origin.Y
			for y := 0; y < bh; y++ {
				yy := dy + y
				if yy < 0 || yy >= dst.H {
					continue
				}
				for x := 0; x < bw; x++ {
					xx := dx + x
					if xx < 0 || xx >= dst.W {
						continue
					}
					i := (yy*dst.W + xx) * 4
					dst.Pix[i] = ab
					dst.Pix[i+1] = ag
					dst.Pix[i+2] = ar
					dst.Pix[i+3] = 255
				}
			}
		}
	}
}

// rectFrom returns the rectangle spanned by two points, normalised.
func rectFrom(a, b image.Point) image.Rectangle {
	return image.Rect(min(a.X, b.X), min(a.Y, b.Y), max(a.X, b.X), max(a.Y, b.Y))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
