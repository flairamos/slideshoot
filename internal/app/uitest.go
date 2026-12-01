package app

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"slideshoot/internal/capture"
	"slideshoot/internal/imgutil"
	"slideshoot/internal/win"
)

// UITest briefly shows the floating windows (pin, preview, control bar, toast)
// and captures the desktop so the rendering can be verified visually.
func UITest() int {
	runtime.LockOSThread()
	win.SetProcessDpiAwarenessContext(-4)
	a := &App{cfg: defaultConfig()}
	current = a
	ensureClass(appName+".Msg", win.LoadCursor(win.IDC_ARROW), 0)
	a.hwnd = makeWindow(appName+".Msg", 0, 0, 0, 0, 0, 0, a.msgProc)

	img := testImage(420, 260)
	a.AddPin(img, image.Pt(360, 320))
	if p, err := newPreview(a, imgutil.Clone(img), image.Pt(400, 300)); err == nil {
		a.previews = append(a.previews, p)
	} else {
		fmt.Println("preview:", err)
	}
	if bar, err := newControlBar(a, "滚动截图", [][2]string{{"done", "完成"}, {"cancel", "取消"}}, func(string) {}); err == nil {
		bar.placeNear(image.Rect(100, 600, 900, 1100))
		bar.setInfo("已拼接 800 × 1520 · 滚动鼠标滚轮继续")
	}
	a.Toast("已复制到剪贴板")

	var msg win.MSG
	end := time.Now().Add(1400 * time.Millisecond)
	for time.Now().Before(end) {
		for win.PeekMessage(&msg, 0, 0, 0, 1) {
			win.TranslateMessage(&msg)
			win.DispatchMessage(&msg)
		}
		win.Sleep(8)
	}

	shot, err := capture.Screen()
	if err != nil {
		fmt.Println("capture:", err)
		return 1
	}
	dir := filepath.Join(os.TempDir(), "slideshoot-selftest")
	_ = os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, "uitest.png")
	if err := imgutil.SavePNG(p, shot); err != nil {
		fmt.Println("save:", err)
		return 1
	}
	fmt.Println("saved", p)
	return 0
}

func testImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := x-w/2, y-h/2
			if dx*dx+dy*dy < 70*70 {
				img.SetRGBA(x, y, color.RGBA{0x00, 0x78, 0xD4, 255})
			} else {
				img.SetRGBA(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), 0xE0, 255})
			}
		}
	}
	return img
}
