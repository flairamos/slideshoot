package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"math/rand"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"slideshoot/internal/capture"
	"slideshoot/internal/imgutil"
	"slideshoot/internal/win"
)

// SelfTest exercises capture and the pure-Go image pipelines without opening
// any windows. It is meant for CI / smoke checks.
func SelfTest() int {
	ok := true
	fmt.Println("SlideShoot 自检")
	fmt.Println("----------------")

	win.SetProcessDpiAwarenessContext(-4)
	vs := capture.VirtualScreen()
	fmt.Printf("虚拟桌面: %v (%dx%d)\n", vs, vs.Dx(), vs.Dy())

	ctx := win.GetThreadDpiAwarenessContext()
	for _, n := range []struct {
		name string
		v    int32
	}{{"unaware", -1}, {"system", -2}, {"per-monitor", -3}, {"per-monitor-v2", -4}} {
		if win.AreDpiAwarenessContextsEqual(ctx, uintptr(int(n.v))) {
			fmt.Printf("DPI 感知: %s\n", n.name)
		}
	}
	monCB := syscall.NewCallback(func(hMon, hdc, lprc, data uintptr) uintptr {
		var mi win.MONITORINFO
		if win.GetMonitorInfo(hMon, &mi) {
			dpiX, _, ok := win.GetDpiForMonitor(hMon)
			fmt.Printf("显示器: (%d,%d)-(%d,%d) %dx%d dpi=%d(%d%%) ok=%v\n",
				mi.RcMonitor.Left, mi.RcMonitor.Top, mi.RcMonitor.Right, mi.RcMonitor.Bottom,
				mi.RcMonitor.Right-mi.RcMonitor.Left, mi.RcMonitor.Bottom-mi.RcMonitor.Top,
				dpiX, dpiX*100/96, ok)
		}
		return 1
	})
	win.EnumDisplayMonitors(0, nil, monCB, 0)

	shot, err := capture.Screen()
	if err != nil {
		fmt.Printf("[FAIL] 屏幕捕获: %v\n", err)
		ok = false
	} else {
		fmt.Printf("[ OK ] 屏幕捕获: %dx%d\n", shot.Bounds().Dx(), shot.Bounds().Dy())
		dir := filepath.Join(os.TempDir(), "slideshoot-selftest")
		_ = os.MkdirAll(dir, 0o755)
		p := filepath.Join(dir, "screen.png")
		if err := imgutil.SavePNG(p, shot); err != nil {
			fmt.Printf("[FAIL] 保存 PNG: %v\n", err)
			ok = false
		} else {
			fmt.Printf("[ OK ] 保存 PNG: %s\n", p)
			if err := renderDemo(filepath.Dir(p)); err != nil {
				fmt.Printf("[FAIL] UI 渲染: %v\n", err)
				ok = false
			} else {
				fmt.Printf("[ OK ] UI 渲染: overlay_select.png / overlay_edit.png\n")
			}
		}
	}

	// stitch: build a fake page scrolled by 40px
	const w, h, off = 240, 900, 40
	page := image.NewRGBA(image.Rect(0, 0, w, h))
	rnd := rand.New(rand.NewSource(7))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8(0)
			if x%37 == 0 || y%53 == 0 {
				v = 40
			}
			v += uint8(rnd.Intn(40))
			page.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	cur := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h-off; y++ {
		copy(cur.Pix[y*cur.Stride:(y+1)*cur.Stride], page.Pix[(y+off)*page.Stride:(y+off+1)*page.Stride])
	}
	for y := h - off; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8(rnd.Intn(200))
			cur.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	res := imgutil.Stitch(page, cur)
	if !res.OK || res.NewRows != off {
		fmt.Printf("[FAIL] 滚动拼接: newRows=%d offset=%d score=%.2f ok=%v (期望 newRows=%d)\n",
			res.NewRows, res.Offset, res.Score, res.OK, off)
		ok = false
	} else {
		fmt.Printf("[ OK ] 滚动拼接: newRows=%d offset=%d score=%.2f\n", res.NewRows, res.Offset, res.Score)
	}

	// gif encode
	rec := imgutil.NewGifRecorder(true)
	for i := 0; i < 5; i++ {
		f := image.NewRGBA(image.Rect(0, 0, 120, 90))
		for y := 0; y < 90; y++ {
			for x := 0; x < 120; x++ {
				f.SetRGBA(x, y, color.RGBA{uint8(x + i*30), uint8(y), uint8(200 - i*20), 255})
			}
		}
		rec.Add(f, 8)
	}
	data, err := rec.Encode()
	if err != nil {
		fmt.Printf("[FAIL] GIF 编码: %v\n", err)
		ok = false
	} else {
		g, derr := gif.DecodeAll(bytes.NewReader(data))
		if derr != nil || len(g.Image) != 5 {
			fmt.Printf("[FAIL] GIF 解码: %v frames=%d\n", derr, len(g.Image))
			ok = false
		} else {
			fmt.Printf("[ OK ] GIF 编码: %d 帧, %d 字节\n", len(g.Image), len(data))
		}
	}

	// annotation renderer smoke test (no window handles needed beyond GDI)
	if c, err := win.NewCanvas(160, 120); err == nil {
		bg := c // same canvas is fine for a smoke test
		shapes := []*Shape{
			{Tool: ToolRect, Color: win.RGB(255, 0, 0), Width: 3, A: image.Pt(10, 10), B: image.Pt(100, 70)},
			{Tool: ToolArrow, Color: win.RGB(0, 128, 255), Width: 3, A: image.Pt(20, 100), B: image.Pt(140, 30)},
			{Tool: ToolText, Color: win.RGB(255, 255, 255), FontSize: 18, A: image.Pt(20, 40), Text: "测试"},
			{Tool: ToolMosaic, Color: win.RGB(255, 255, 255), Width: 3, A: image.Pt(60, 60), B: image.Pt(140, 100)},
		}
		drawShapes(c, bg, shapes, image.Point{})
		c.Close()
		fmt.Println("[ OK ] 标注渲染")
	} else {
		fmt.Printf("[FAIL] 标注渲染: %v\n", err)
		ok = false
	}

	fmt.Println("----------------")
	if ok {
		fmt.Println("全部通过")
		return 0
	}
	fmt.Println("存在失败项")
	return 1
}

// renderDemo paints the overlay offscreen so the UI can be checked visually.
func renderDemo(dir string) error {
	virt := image.Rect(0, 0, 1280, 800)
	bg, err := win.NewCanvas(virt.Dx(), virt.Dy())
	if err != nil {
		return err
	}
	defer bg.Close()
	// fake desktop
	bg.Clear(win.RGB(0x1B, 0x2A, 0x3A))
	win.SetViewportOrgEx(bg.DC, 0, 0)
	bg.Fill(image.Rect(0, 0, 1280, 34), win.RGB(0x20, 0x24, 0x2C))
	bg.Fill(image.Rect(40, 80, 620, 520), win.RGB(0xF6, 0xF6, 0xF6))
	bg.Fill(image.Rect(40, 80, 620, 116), win.RGB(0x2E, 0x7D, 0xD2))
	drawTextAt(bg.DC, image.Pt(56, 90), "SlideShoot 示例窗口", win.RGB(0xFF, 0xFF, 0xFF), 15, win.FW_SEMIBOLD)
	for i := 0; i < 7; i++ {
		bg.Fill(image.Rect(60, 140+i*44, 600, 172+i*44), win.RGB(0xE4, 0xE8, 0xEE))
	}
	bg.Fill(image.Rect(680, 120, 1200, 680), win.RGB(0xFA, 0xFA, 0xFA))
	drawTextAt(bg.DC, image.Pt(700, 140), "内容区域", win.RGB(0x33, 0x33, 0x33), 14, win.FW_NORMAL)

	work, err := win.NewCanvas(virt.Dx(), virt.Dy())
	if err != nil {
		return err
	}
	defer work.Close()

	app := &App{cfg: defaultConfig()}
	o := &overlay{
		app: app, virt: virt, bg: bg, work: work,
		st:      toolState{color: swatches[0].Color, width: 3},
		textIdx: -1,
	}

	// 1) selecting state with magnifier
	o.state = stSelecting
	o.mouse = image.Pt(700, 380)
	o.sel = image.Rect(220, 160, 900, 560)
	o.drag = dragCreate
	o.paint(work.DC)
	if err := imgutil.SavePNG(filepath.Join(dir, "overlay_select.png"), work.Image()); err != nil {
		return err
	}

	// 2) editing state with annotations + toolbar
	o.state = stEditing
	o.drag = dragNone
	o.sel = image.Rect(220, 160, 900, 560)
	o.shapes = []*Shape{
		{Tool: ToolRect, Color: swatches[0].Color, Width: 3, A: image.Pt(250, 200), B: image.Pt(560, 320)},
		{Tool: ToolEllipse, Color: swatches[3].Color, Width: 3, A: image.Pt(600, 200), B: image.Pt(860, 330)},
		{Tool: ToolArrow, Color: swatches[1].Color, Width: 4, A: image.Pt(300, 470), B: image.Pt(620, 380)},
		{Tool: ToolPen, Color: swatches[5].Color, Width: 4, Points: []image.Point{{280, 520}, {320, 500}, {360, 530}, {410, 490}, {470, 525}}},
		{Tool: ToolHighlight, Color: swatches[2].Color, Width: 4, Points: []image.Point{{640, 420}, {780, 420}}},
		{Tool: ToolText, Color: swatches[7].Color, FontSize: 22, A: image.Pt(620, 460), Text: "标注文字 测试"},
		{Tool: ToolNumber, Color: swatches[5].Color, Width: 3, A: image.Pt(300, 250), Num: 1},
		{Tool: ToolNumber, Color: swatches[5].Color, Width: 3, A: image.Pt(340, 290), Num: 2},
		{Tool: ToolMosaic, Color: win.RGB(0, 0, 0), Width: 3, A: image.Pt(696, 128), B: image.Pt(900, 180)},
	}
	o.paint(work.DC)
	if err := imgutil.SavePNG(filepath.Join(dir, "overlay_edit.png"), work.Image()); err != nil {
		return err
	}
	return nil
}

var _ = time.Now
