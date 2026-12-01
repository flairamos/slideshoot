package app

import (
	"image"

	"slideshoot/internal/win"
)

// Palette (COLORREF, i.e. 0x00BBGGRR).
var (
	colAccent      = win.RGB(0x00, 0x78, 0xD4)
	colAccentLight = win.RGB(0xCC, 0xE4, 0xFF)
	colAccentDark  = win.RGB(0x00, 0x5A, 0xA0)
	colWhite       = win.RGB(0xFF, 0xFF, 0xFF)
	colBlack       = win.RGB(0x00, 0x00, 0x00)
	colText        = win.RGB(0x1F, 0x1F, 0x1F)
	colTextDim     = win.RGB(0x66, 0x66, 0x66)
	colBorder      = win.RGB(0xD0, 0xD0, 0xD0)
	colBarBg       = win.RGB(0xFC, 0xFC, 0xFC)
	colHover       = win.RGB(0xE8, 0xE8, 0xE8)
	colSelBorder   = win.RGB(0x00, 0x78, 0xD4)
	colHandle      = win.RGB(0xFF, 0xFF, 0xFF)
)

// Annotation colours offered in the toolbar (COLORREF + label).
type swatch struct {
	Color uint32
	Name  string
}

var swatches = []swatch{
	{win.RGB(0xF5, 0x3F, 0x3F), "红色"},
	{win.RGB(0xFF, 0x8A, 0x00), "橙色"},
	{win.RGB(0xFF, 0xD6, 0x00), "黄色"},
	{win.RGB(0x1D, 0xB9, 0x54), "绿色"},
	{win.RGB(0x00, 0xB7, 0xC3), "青色"},
	{win.RGB(0x00, 0x78, 0xD4), "蓝色"},
	{win.RGB(0x8B, 0x5C, 0xF6), "紫色"},
	{win.RGB(0x20, 0x20, 0x20), "黑色"},
	{win.RGB(0xFF, 0xFF, 0xFF), "白色"},
}

var widths = []int{1, 2, 3, 5, 8, 12}

// ---- font cache ------------------------------------------------------------

var fontCache = map[int]*win.Font{}

func getFont(px int, weight int32) *win.Font {
	key := px*10 + int(weight/100)
	if f, ok := fontCache[key]; ok {
		return f
	}
	f := win.NewFont(px, weight)
	fontCache[key] = f
	return f
}

// ---- drawing helpers -------------------------------------------------------

// roundPanel draws a rounded panel with a soft drop shadow.
func roundPanel(dc uintptr, r image.Rectangle, bg, border uint32, radius int32) {
	// Soft shadow: render a black rounded rect into a scratch canvas, then
	// alpha-blend it underneath the panel.
	if shadow, err := win.NewCanvas(r.Dx()+10, r.Dy()+10); err == nil {
		fillRound(shadow.DC, image.Rect(4, 4, 4+r.Dx(), 4+r.Dy()), win.RGB(0, 0, 0), radius)
		win.AlphaBlend(dc, int32(r.Min.X-2), int32(r.Min.Y-2), int32(shadow.W), int32(shadow.H),
			shadow.DC, 0, 0, int32(shadow.W), int32(shadow.H), 55)
		shadow.Close()
	}
	br := win.CreateSolidBrush(bg)
	oldB := win.SelectObject(dc, br)
	if border != 0 {
		pen := win.CreatePen(win.PS_SOLID, 1, border)
		win.SelectObject(dc, pen)
		win.RoundRect(dc, int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y), radius*2, radius*2)
		win.DeleteObject(pen)
	} else {
		oldP := win.SelectObject(dc, win.GetStockObject(win.NULL_PEN))
		win.RoundRect(dc, int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y), radius*2, radius*2)
		win.SelectObject(dc, oldP)
	}
	win.SelectObject(dc, oldB)
	win.DeleteObject(br)
}

// fillRound fills a rounded rectangle.
func fillRound(dc uintptr, r image.Rectangle, color uint32, radius int32) {
	br := win.CreateSolidBrush(color)
	old := win.SelectObject(dc, br)
	oldP := win.SelectObject(dc, win.GetStockObject(win.NULL_PEN))
	win.RoundRect(dc, int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y), radius*2, radius*2)
	win.SelectObject(dc, oldP)
	win.SelectObject(dc, old)
	win.DeleteObject(br)
}

// strokeRound draws a rounded rectangle outline.
func strokeRound(dc uintptr, r image.Rectangle, color uint32, width int32, radius int32) {
	pen := win.CreatePen(win.PS_SOLID, width, color)
	old := win.SelectObject(dc, pen)
	oldB := win.SelectObject(dc, win.GetStockObject(win.NULL_BRUSH))
	win.RoundRect(dc, int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y), radius*2, radius*2)
	win.SelectObject(dc, oldB)
	win.SelectObject(dc, old)
	win.DeleteObject(pen)
}

// drawTextLabel draws text centred inside r.
func drawTextLabel(dc uintptr, r image.Rectangle, text string, color uint32, px int, weight int32) {
	f := getFont(px, weight)
	f.DrawTextBlock(dc, text, win.RECT{
		Left: int32(r.Min.X), Top: int32(r.Min.Y), Right: int32(r.Max.X), Bottom: int32(r.Max.Y),
	}, color, win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)
}

// drawTextAt draws text with its top-left corner at p.
func drawTextAt(dc uintptr, p image.Point, text string, color uint32, px int, weight int32) {
	f := getFont(px, weight)
	f.DrawTextBlock(dc, text, win.RECT{
		Left: int32(p.X), Top: int32(p.Y), Right: int32(p.X + 4000), Bottom: int32(p.Y + 200),
	}, color, win.DT_LEFT|win.DT_TOP|win.DT_SINGLELINE)
}

func measureText(dc uintptr, text string, px int, weight int32) (int, int) {
	f := getFont(px, weight)
	return f.Measure(dc, text)
}

// measureTextNC measures text without needing a caller-supplied DC.
func measureTextNC(text string, px int, weight int32) (int, int) {
	c, err := win.NewCanvas(1, 1)
	if err != nil {
		return len([]rune(text)) * px, px + 4
	}
	defer c.Close()
	return measureText(c.DC, text, px, weight)
}

// withPen runs fn with a GDI pen selected and a hollow brush.
func withPen(dc uintptr, color uint32, width int, fn func()) {
	pen := win.NewRoundPen(color, width)
	oldP := win.SelectObject(dc, pen)
	oldB := win.SelectObject(dc, win.GetStockObject(win.NULL_BRUSH))
	fn()
	win.SelectObject(dc, oldB)
	win.SelectObject(dc, oldP)
	win.DeleteObject(pen)
}

// withSolid runs fn with a filled brush and no pen.
func withSolid(dc uintptr, color uint32, fn func()) {
	br := win.CreateSolidBrush(color)
	oldB := win.SelectObject(dc, br)
	oldP := win.SelectObject(dc, win.GetStockObject(win.NULL_PEN))
	fn()
	win.SelectObject(dc, oldP)
	win.SelectObject(dc, oldB)
	win.DeleteObject(br)
}
