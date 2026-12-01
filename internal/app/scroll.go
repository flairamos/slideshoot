package app

import (
	"image"
	"syscall"
	"time"
	"unsafe"

	"slideshoot/internal/capture"
	"slideshoot/internal/imgutil"
	"slideshoot/internal/win"
)

const (
	timerScroll = 101
	timerGif    = 102
)

var mouseHookCB = syscall.NewCallback(func(nCode, wp, lp uintptr) uintptr {
	if int32(nCode) >= 0 && wp == win.WM_MOUSEWHEEL {
		if current != nil && current.scroll != nil {
			current.scroll.schedule()
		}
	}
	return win.CallNextHookEx(0, int32(nCode), wp, lp)
})

// keyboardHookCB lets Enter / Esc finish a scroll capture even though the
// control bar deliberately does not take focus (so the wheel keeps reaching
// the app being scrolled).
var keyboardHookCB = syscall.NewCallback(func(nCode, wp, lp uintptr) uintptr {
	if int32(nCode) >= 0 && (wp == win.WM_KEYDOWN || wp == win.WM_SYSKEYDOWN) {
		if current != nil && current.scroll != nil {
			ms := (*win.KBDLLHOOKSTRUCT)(unsafe.Pointer(lp))
			switch ms.VkCode {
			case win.VK_ESCAPE:
				current.scroll.cancel()
				return 1
			case win.VK_RETURN:
				current.scroll.finish(false)
				return 1
			}
		}
	}
	return win.CallNextHookEx(0, int32(nCode), wp, lp)
})

// scrollSession implements the scrolling (long) screenshot feature: the user
// scrolls the page with the wheel while we repeatedly capture the region and
// stitch the new rows onto the bottom of a growing image.
type scrollSession struct {
	app     *App
	region  image.Rectangle // screen coordinates
	long    *imgutil.LongImage
	bar     *controlBar
	frame   *regionFrame
	hook    uintptr
	keyHook uintptr

	// grabFn grabs the region; overridable for tests.
	grabFn func(image.Rectangle) (*image.RGBA, error)

	busy         bool
	wheelPending bool
	timerOn      bool
	fails        int
	added        int
	maxHeight    int

	startedAt time.Time
}

func (s *scrollSession) grabImage() (*image.RGBA, error) {
	if s.grabFn != nil {
		return s.grabFn(s.region)
	}
	return capture.Region(s.region)
}

func (a *App) startScrollSession(region image.Rectangle) {
	if a.scroll != nil {
		return
	}
	s := &scrollSession{app: a, region: region, maxHeight: 20000}
	if err := s.begin(); err != nil {
		a.Toast("滚动截图失败: " + err.Error())
		return
	}
	a.scroll = s
}
func (s *scrollSession) begin() error {
	win.Sleep(40) // let the desktop repaint after the overlay closes
	first, err := s.grabImage()
	if err != nil {
		return err
	}
	s.long = imgutil.NewLongImage(first)
	s.startedAt = time.Now()
	s.frame = newRegionFrame(s.region, colAccent)

	bar, err := newControlBar(s.app, "滚动截图", [][2]string{{"done", "完成"}, {"cancel", "取消"}}, s.onAction)
	if err != nil {
		s.frame.close()
		return err
	}
	s.bar = bar
	bar.placeNear(s.region)
	s.updateInfo()

	s.hook = win.SetWindowsHookEx(win.WH_MOUSE_LL, mouseHookCB, win.GetModuleHandle(), 0)
	s.keyHook = win.SetWindowsHookEx(win.WH_KEYBOARD_LL, keyboardHookCB, win.GetModuleHandle(), 0)
	// Deliberately do NOT activate the control bar: the mouse wheel must keep
	// reaching the app under the cursor while the user scrolls. Enter / Esc are
	// handled by the low level keyboard hook instead.
	return nil
}

func (s *scrollSession) schedule() {
	if s.busy {
		return
	}
	s.wheelPending = true
	if s.timerOn {
		return
	}
	s.timerOn = true
	// Poll every 170ms while the user keeps scrolling: this keeps each
	// stitched step small even when the wheel spins fast, so the overlap
	// search always succeeds.
	win.SetTimer(s.app.hwnd, timerScroll, 170)
}

func (s *scrollSession) onTimer() {
	win.KillTimer(s.app.hwnd, timerScroll)
	s.timerOn = false
	if !s.wheelPending {
		return
	}
	s.wheelPending = false
	s.grab()
	if s.wheelPending {
		s.schedule()
	}
}

func (s *scrollSession) grab() {
	if s.busy || s.long == nil {
		return
	}
	s.busy = true
	defer func() { s.busy = false }()

	needHide := s.bar != nil && !s.bar.excluded && s.bar.rect.Overlaps(s.region)
	if needHide {
		s.bar.hide()
		win.Sleep(40)
	}
	img, err := s.grabImage()
	if needHide {
		s.bar.show()
	}
	if err != nil {
		return
	}
	n, res := s.long.Add(img)
	if n > 0 {
		s.added++
		s.fails = 0
	} else if !res.OK {
		s.fails++
	}
	s.updateInfo()
	if s.long.Image().Bounds().Dy() >= s.maxHeight {
		s.finish(true)
	}
}

func (s *scrollSession) updateInfo() {
	if s.bar == nil || s.long == nil {
		return
	}
	b := s.long.Image().Bounds()
	info := "已拼接 " + itoa(b.Dx()) + " × " + itoa(b.Dy()) + " · 滚轮继续 / 回车完成 / Esc 取消"
	if s.fails > 0 {
		info = "未识别到重叠，请放慢滚动 · 已拼接 " + itoa(b.Dx()) + " × " + itoa(b.Dy())
	}
	if s.fails > 4 {
		info = "连续未识别到重叠区域（滚动过快或页面无变化），已结束"
		s.bar.setInfo(info)
		s.finish(false)
		return
	}
	s.bar.setInfo(info)
}

func (s *scrollSession) onAction(action string) {
	switch action {
	case "done":
		s.finish(false)
	case "cancel":
		s.cancel()
	}
}

func (s *scrollSession) teardown() {
	win.KillTimer(s.app.hwnd, timerScroll)
	if s.hook != 0 {
		win.UnhookWindowsHookEx(s.hook)
		s.hook = 0
	}
	if s.keyHook != 0 {
		win.UnhookWindowsHookEx(s.keyHook)
		s.keyHook = 0
	}
	if s.bar != nil {
		s.bar.close()
		s.bar = nil
	}
	if s.frame != nil {
		s.frame.close()
		s.frame = nil
	}
	if s.app.scroll == s {
		s.app.scroll = nil
	}
}

func (s *scrollSession) cancel() {
	s.teardown()
}

func (s *scrollSession) finish(auto bool) {
	if s.long == nil {
		s.teardown()
		return
	}
	s.long.Finish()
	img := s.long.Image()
	height := img.Bounds().Dy()
	s.teardown()
	if height < s.region.Dy()+8 {
		s.app.Toast("没有捕获到更多内容")
		return
	}
	copied := imgutil.Clone(img)
	hint := s.region.Min.Add(image.Pt(s.region.Dx()/2, s.region.Dy()/2))
	p, err := newPreview(s.app, copied, hint)
	if err != nil {
		s.app.Toast("预览失败: " + err.Error())
		return
	}
	s.app.previews = append(s.app.previews, p)
	if auto {
		s.app.Toast("已达到最大高度，自动完成")
	}
}
