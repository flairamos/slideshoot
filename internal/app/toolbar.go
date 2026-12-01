package app

import (
	"image"

	"slideshoot/internal/win"
)

type btnKind int

const (
	btnTool btnKind = iota
	btnColor
	btnWidth
	btnAction
	btnSep
)

type button struct {
	kind   btnKind
	tool   Tool
	color  uint32
	action string
	rect   image.Rectangle
	tip    string
}

type toolState struct {
	tool  Tool
	color uint32
	width int
}

const (
	tbBtnW = 34
	tbColW = 22
	tbSepW = 9
	tbPad  = 5
	tbH    = 40
	tbGap  = 6
	tbTipH = 22
)

type toolbar struct {
	rect  image.Rectangle
	btns  []button
	hover int
	tip   string
	tipAt image.Point
	rows  int
}

func actionBtn(action, tip string) button {
	return button{kind: btnAction, action: action, tip: tip}
}

// buildToolbar lays out the annotation toolbar near the selection.
func buildToolbar(dc uintptr, virt, sel image.Rectangle, st toolState, undoEnabled bool) *toolbar {
	items := make([]button, 0, 32)
	items = append(items,
		button{kind: btnTool, tool: ToolRect, tip: "矩形  R"},
		button{kind: btnTool, tool: ToolEllipse, tip: "椭圆  E"},
		button{kind: btnTool, tool: ToolArrow, tip: "箭头  A"},
		button{kind: btnTool, tool: ToolPen, tip: "画笔  P"},
		button{kind: btnTool, tool: ToolHighlight, tip: "高亮  H"},
		button{kind: btnTool, tool: ToolText, tip: "文字  T"},
		button{kind: btnTool, tool: ToolMosaic, tip: "马赛克  M"},
		button{kind: btnTool, tool: ToolNumber, tip: "序号  N"},
		button{kind: btnSep},
	)
	for _, s := range swatches {
		items = append(items, button{kind: btnColor, color: s.Color, tip: s.Name})
	}
	items = append(items, button{kind: btnSep})
	items = append(items,
		button{kind: btnWidth, action: "thin", tip: "减小线宽  [ 或滚轮"},
		button{kind: btnWidth, action: "thick", tip: "增大线宽  ] 或滚轮"},
		button{kind: btnSep},
		button{kind: btnAction, action: "undo", tip: "撤销  Ctrl+Z"},
		button{kind: btnSep},
		actionBtn("scroll", "滚动截图"),
		actionBtn("gif", "录制 GIF"),
		button{kind: btnSep},
		actionBtn("save", "保存  Ctrl+S"),
		actionBtn("copy", "复制  Ctrl+C"),
		actionBtn("dock", "贴图"),
		actionBtn("close", "退出  Esc"),
	)

	// Flow items into rows that fit the virtual screen.
	maxW := virt.Dx() - 16
	if maxW > 900 {
		maxW = 900
	}
	var rows [][]button
	cur := []button{}
	width := 0
	for _, it := range items {
		w := tbBtnW
		switch it.kind {
		case btnSep:
			w = tbSepW
		case btnColor:
			w = tbColW
		case btnWidth:
			w = 36
		}
		if len(cur) > 0 && width+w > maxW-tbPad*2 {
			rows = append(rows, cur)
			cur = []button{}
			width = 0
		}
		it.rect.Min.X = width
		it.rect.Max.X = width + w
		it.rect.Min.Y = 0
		it.rect.Max.Y = tbBtnW
		width += w
		cur = append(cur, it)
	}
	if len(cur) > 0 {
		rows = append(rows, cur)
	}

	rowH := tbBtnW + 6
	h := tbPad*2 + len(rows)*rowH - 6
	w := 0
	for _, row := range rows {
		if len(row) > 0 {
			if e := row[len(row)-1].rect.Max.X; e > w {
				w = e
			}
		}
	}
	w += tbPad * 2

	tb := &toolbar{rows: len(rows), hover: -1}
	x := sel.Max.X - w
	if x+w > virt.Max.X-8 {
		x = virt.Max.X - 8 - w
	}
	if x < virt.Min.X+8 {
		x = virt.Min.X + 8
	}
	var y int
	below := sel.Max.Y + tbGap
	above := sel.Min.Y - tbGap - h
	switch {
	case below+h <= virt.Max.Y-4:
		y = below
	case above >= virt.Min.Y+4:
		y = above
	default:
		// Not enough room around the selection: tuck it inside.
		y = sel.Max.Y - h - tbGap
		if y < virt.Min.Y+4 {
			y = virt.Min.Y + 4
		}
	}
	tb.rect = image.Rect(x, y, x+w, y+h)

	for ri, row := range rows {
		for _, it := range row {
			top := y + tbPad + ri*rowH
			it.rect = image.Rect(x+tbPad+it.rect.Min.X, top, x+tbPad+it.rect.Max.X, top+tbBtnW)
			switch it.kind {
			case btnColor:
				cy := top + tbBtnW/2
				it.rect = image.Rect(it.rect.Min.X, cy-tbColW/2, it.rect.Max.X, cy+tbColW/2)
			case btnSep:
				it.rect = image.Rect(it.rect.Min.X+4, top+7, it.rect.Min.X+5, top+tbBtnW-7)
			}
			tb.btns = append(tb.btns, it)
		}
	}
	return tb
}

func (tb *toolbar) hit(p image.Point) int {
	if !p.In(tb.rect) && !p.In(tb.rect.Inset(-6)) {
		return -1
	}
	for i, b := range tb.btns {
		if p.In(b.rect) {
			return i
		}
	}
	return -1
}

func (tb *toolbar) draw(dc uintptr, st toolState, undoEnabled bool) {
	roundPanel(dc, tb.rect, colBarBg, colBorder, 6)
	for i, b := range tb.btns {
		r := b.rect
		hovered := i == tb.hover
		switch b.kind {
		case btnSep:
			pen := win.CreatePen(win.PS_SOLID, 1, colBorder)
			old := win.SelectObject(dc, pen)
			win.MoveToEx(dc, int32(r.Min.X), int32(r.Min.Y))
			win.LineTo(dc, int32(r.Min.X), int32(r.Max.Y))
			win.SelectObject(dc, old)
			win.DeleteObject(pen)
			continue
		case btnColor:
			if hovered {
				fillRound(dc, image.Rect(r.Min.X-1, r.Min.Y-3, r.Max.X+1, r.Max.Y+3), colHover, 4)
			}
			sq := image.Rect(r.Min.X+2, r.Min.Y+2, r.Max.X-2, r.Max.Y-2)
			withSolid(dc, b.color, func() {
				win.Rectangle(dc, int32(sq.Min.X), int32(sq.Min.Y), int32(sq.Max.X), int32(sq.Max.Y))
			})
			strokeRound(dc, sq, win.RGB(0xA0, 0xA0, 0xA0), 1, 0)
			if b.color == st.color {
				strokeRound(dc, sq.Inset(-2), colAccent, 2, 2)
			}
			continue
		}

		active := false
		enabled := true
		switch b.kind {
		case btnTool:
			active = st.tool == b.tool
		case btnAction:
			if b.action == "undo" {
				enabled = undoEnabled
			}
		}
		if hovered {
			fillRound(dc, r, colHover, 4)
		}
		if active {
			fillRound(dc, r, colAccentLight, 4)
		}
		ic := colText
		if active {
			ic = colAccent
		}
		if !enabled {
			ic = win.RGB(0xB4, 0xB4, 0xB4)
		}
		drawIcon(dc, b, r, ic, st)
	}

	// tooltip
	if tb.hover >= 0 && tb.hover < len(tb.btns) && tb.btns[tb.hover].tip != "" {
		tip := tb.btns[tb.hover].tip
		tw, th := measureText(dc, tip, 12, win.FW_NORMAL)
		r := image.Rect(0, 0, tw+16, th+10)
		r = r.Add(image.Pt(tb.btns[tb.hover].rect.Min.X+tb.btns[tb.hover].rect.Dx()/2-r.Dx()/2,
			tb.rect.Max.Y+6))
		roundPanel(dc, r, win.RGB(0x3A, 0x3A, 0x3A), 0, 3)
		drawTextLabel(dc, r, tip, colWhite, 12, win.FW_NORMAL)
	}
}

// iconRect returns a centred square for icon drawing.
func iconRect(r image.Rectangle) image.Rectangle {
	s := 18
	return image.Rect(
		r.Min.X+(r.Dx()-s)/2,
		r.Min.Y+(r.Dy()-s)/2,
		r.Min.X+(r.Dx()-s)/2+s,
		r.Min.Y+(r.Dy()-s)/2+s,
	)
}

func drawIcon(dc uintptr, b button, r image.Rectangle, color uint32, st toolState) {
	ir := iconRect(r)
	switch b.kind {
	case btnTool:
		drawToolIcon(dc, b.tool, ir, color, st)
	case btnWidth:
		if b.action == "thin" {
			withPen(dc, color, 1, func() {
				win.MoveToEx(dc, int32(ir.Min.X+3), int32(ir.Min.Y+6))
				win.LineTo(dc, int32(ir.Max.X-3), int32(ir.Min.Y+6))
				win.MoveToEx(dc, int32(ir.Min.X+3), int32(ir.Min.Y+11))
				win.LineTo(dc, int32(ir.Max.X-3), int32(ir.Min.Y+11))
			})
		} else {
			withPen(dc, color, 3, func() {
				win.MoveToEx(dc, int32(ir.Min.X+3), int32(ir.Min.Y+6))
				win.LineTo(dc, int32(ir.Max.X-3), int32(ir.Min.Y+6))
				win.MoveToEx(dc, int32(ir.Min.X+3), int32(ir.Min.Y+12))
				win.LineTo(dc, int32(ir.Max.X-3), int32(ir.Min.Y+12))
			})
		}
	case btnAction:
		drawActionIcon(dc, b.action, ir, color)
	}
}

func drawToolIcon(dc uintptr, t Tool, r image.Rectangle, color uint32, st toolState) {
	switch t {
	case ToolRect:
		strokeRound(dc, r.Inset(1), color, 2, 0)
	case ToolEllipse:
		pen := win.CreatePen(win.PS_SOLID, 2, color)
		old := win.SelectObject(dc, pen)
		oldB := win.SelectObject(dc, win.GetStockObject(win.NULL_BRUSH))
		win.Ellipse(dc, int32(r.Min.X+1), int32(r.Min.Y+1), int32(r.Max.X-1), int32(r.Max.Y-1))
		win.SelectObject(dc, oldB)
		win.SelectObject(dc, old)
		win.DeleteObject(pen)
	case ToolArrow:
		drawArrow(dc, image.Pt(r.Min.X+2, r.Max.Y-2), image.Pt(r.Max.X-1, r.Min.Y+1), color, 2)
	case ToolPen:
		// pencil: shaft, tip and eraser end
		withPen(dc, color, 3, func() {
			win.MoveToEx(dc, int32(r.Min.X+6), int32(r.Max.Y-6))
			win.LineTo(dc, int32(r.Max.X-6), int32(r.Min.Y+6))
		})
		withSolid(dc, color, func() {
			win.Polygon(dc, []win.POINT{
				{X: int32(r.Max.X - 1), Y: int32(r.Min.Y + 1)},
				{X: int32(r.Max.X - 8), Y: int32(r.Min.Y + 2)},
				{X: int32(r.Max.X - 2), Y: int32(r.Min.Y + 8)},
			})
			win.Rectangle(dc, int32(r.Min.X+1), int32(r.Max.Y-6), int32(r.Min.X+6), int32(r.Max.Y-1))
		})
	case ToolHighlight:
		fillRound(dc, image.Rect(r.Min.X, r.Min.Y+6, r.Max.X, r.Max.Y-5), win.RGB(0xFF, 0xD6, 0x00), 2)
		withPen(dc, color, 1, func() {
			win.MoveToEx(dc, int32(r.Min.X), int32(r.Max.Y-1))
			win.LineTo(dc, int32(r.Max.X), int32(r.Max.Y-1))
		})
	case ToolText:
		drawTextLabel(dc, r, "A", color, 16, win.FW_BOLD)
	case ToolMosaic:
		cell := r.Dx() / 3
		for gy := 0; gy < 3; gy++ {
			for gx := 0; gx < 3; gx++ {
				if (gx+gy)%2 == 0 {
					sq := image.Rect(r.Min.X+gx*cell, r.Min.Y+gy*cell, r.Min.X+gx*cell+cell-1, r.Min.Y+gy*cell+cell-1)
					withSolid(dc, color, func() {
						win.Rectangle(dc, int32(sq.Min.X), int32(sq.Min.Y), int32(sq.Max.X), int32(sq.Max.Y))
					})
				}
			}
		}
	case ToolNumber:
		withPen(dc, color, 2, func() {
			win.Ellipse(dc, int32(r.Min.X+1), int32(r.Min.Y+1), int32(r.Max.X-1), int32(r.Max.Y-1))
		})
		drawTextLabel(dc, r, "1", color, 12, win.FW_BOLD)
	}
}

func drawActionIcon(dc uintptr, action string, r image.Rectangle, color uint32) {
	switch action {
	case "undo":
		// circular arrow
		withPen(dc, color, 2, func() {
			win.MoveToEx(dc, int32(r.Min.X+3), int32(r.Min.Y+11))
			win.LineTo(dc, int32(r.Min.X+3), int32(r.Min.Y+6))
			win.LineTo(dc, int32(r.Min.X+8), int32(r.Min.Y+6))
			win.LineTo(dc, int32(r.Max.X-3), int32(r.Min.Y+6))
			win.LineTo(dc, int32(r.Max.X-3), int32(r.Max.Y-4))
			win.LineTo(dc, int32(r.Min.X+6), int32(r.Max.Y-4))
			win.LineTo(dc, int32(r.Min.X+6), int32(r.Min.Y+11))
		})
		withSolid(dc, color, func() {
			win.Polygon(dc, []win.POINT{
				{X: int32(r.Min.X + 1), Y: int32(r.Min.Y + 8)},
				{X: int32(r.Min.X + 8), Y: int32(r.Min.Y + 8)},
				{X: int32(r.Min.X + 4), Y: int32(r.Min.Y + 3)},
			})
		})
	case "scroll":
		withPen(dc, color, 2, func() {
			win.Rectangle(dc, int32(r.Min.X+3), int32(r.Min.Y+1), int32(r.Max.X-3), int32(r.Max.Y-1))
		})
		drawArrow(dc, image.Pt((r.Min.X+r.Max.X)/2, r.Min.Y+4), image.Pt((r.Min.X+r.Max.X)/2, r.Max.Y-4), color, 2)
	case "gif":
		strokeRound(dc, r.Inset(0), color, 2, 2)
		drawTextLabel(dc, r, "GIF", color, 10, win.FW_BOLD)
	case "save":
		withPen(dc, color, 2, func() {
			win.Rectangle(dc, int32(r.Min.X+2), int32(r.Min.Y+1), int32(r.Max.X-2), int32(r.Max.Y-1))
		})
		withSolid(dc, color, func() {
			win.Rectangle(dc, int32(r.Min.X+6), int32(r.Min.Y+2), int32(r.Max.X-6), int32(r.Min.Y+6))
		})
		withPen(dc, color, 1, func() {
			win.Rectangle(dc, int32(r.Min.X+6), int32(r.Max.Y-7), int32(r.Max.X-6), int32(r.Max.Y-2))
		})
	case "copy":
		withPen(dc, color, 2, func() {
			win.Rectangle(dc, int32(r.Min.X+1), int32(r.Min.Y+1), int32(r.Max.X-6), int32(r.Max.Y-6))
			win.Rectangle(dc, int32(r.Min.X+6), int32(r.Min.Y+6), int32(r.Max.X-1), int32(r.Max.Y-1))
		})
	case "dock":
		// push pin
		withPen(dc, color, 2, func() {
			win.MoveToEx(dc, int32(r.Min.X+5), int32(r.Min.Y+12))
			win.LineTo(dc, int32(r.Min.X+13), int32(r.Min.Y+4))
			win.MoveToEx(dc, int32(r.Min.X+2), int32(r.Min.Y+8))
			win.LineTo(dc, int32(r.Min.X+10), int32(r.Min.Y+16))
		})
		withSolid(dc, color, func() {
			win.Ellipse(dc, int32(r.Min.X+7), int32(r.Min.Y+1), int32(r.Min.X+17), int32(r.Min.Y+11))
		})
	case "close":
		withPen(dc, color, 2, func() {
			win.MoveToEx(dc, int32(r.Min.X+3), int32(r.Min.Y+3))
			win.LineTo(dc, int32(r.Max.X-3), int32(r.Max.Y-3))
			win.MoveToEx(dc, int32(r.Max.X-3), int32(r.Min.Y+3))
			win.LineTo(dc, int32(r.Min.X+3), int32(r.Max.Y-3))
		})
	}
}
