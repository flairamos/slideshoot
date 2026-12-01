// Package app implements the SlideShoot desktop application on top of the
// Win32 bindings in internal/win.
package app

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"slideshoot/internal/capture"
	"slideshoot/internal/imgutil"
	"slideshoot/internal/win"
)

const appName = "SlideShoot"

// Message ids used by our private windows.
const (
	wmTray     = win.WM_APP + 1
	wmApp      = win.WM_APP + 2
	wmGifDone  = win.WM_APP + 3
	wmToastMsg = win.WM_APP + 4
)

// Hotkey ids.
const (
	hkCapture = 1
	hkPin     = 2
	hkScroll  = 3
	hkGif     = 4
)

// Tray menu ids.
const (
	tmCapture = 100 + iota
	tmPin
	tmScroll
	tmGif
	tmOpenDir
	tmConfig
	tmClearThru
	tmClosePins
	tmAbout
	tmExit
)

// Config is persisted to %APPDATA%\SlideShoot\config.json.
type Config struct {
	SaveDir       string `json:"saveDir"`
	GifFPS        int    `json:"gifFps"`
	GifMaxSeconds int    `json:"gifMaxSeconds"`
	GifDither     bool   `json:"gifDither"`
	CopyOnSave    bool   `json:"copyOnSave"`
	ShowMagnifier bool   `json:"showMagnifier"`

	// Hotkey strings such as "F1", "Shift+F1" or "Ctrl+Alt+A".
	HotkeyCapture string `json:"hotkeyCapture"`
	HotkeyPin     string `json:"hotkeyPin"`
	HotkeyScroll  string `json:"hotkeyScroll"`
	HotkeyGif     string `json:"hotkeyGif"`
}

func defaultConfig() Config {
	return Config{
		SaveDir:       filepath.Join(userHome(), "Pictures", "SlideShoot"),
		GifFPS:        12,
		GifMaxSeconds: 15,
		GifDither:     true,
		CopyOnSave:    true,
		ShowMagnifier: true,
		HotkeyCapture: "F1",
		HotkeyPin:     "F3",
		HotkeyScroll:  "Shift+F1",
		HotkeyGif:     "Shift+F2",
	}
}

func userHome() string {
	if h := os.Getenv("USERPROFILE"); h != "" {
		return h
	}
	return os.Getenv("HOME")
}

func configPath() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		base = userHome()
	}
	return filepath.Join(base, appName, "config.json")
}

func loadConfig() Config {
	cfg := defaultConfig()
	data, err := os.ReadFile(configPath())
	if err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	if cfg.GifFPS < 1 || cfg.GifFPS > 30 {
		cfg.GifFPS = 12
	}
	if cfg.GifMaxSeconds < 3 {
		cfg.GifMaxSeconds = 15
	}
	if cfg.SaveDir == "" {
		cfg.SaveDir = defaultConfig().SaveDir
	}
	return cfg
}

func saveConfig(cfg Config) {
	p := configPath()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(p, data, 0o644)
}

// ---- window plumbing -------------------------------------------------------

type wndFunc func(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr

var (
	wndMu       sync.Mutex
	wndHandlers = map[uintptr]wndFunc{}
	wndCallback = syscall.NewCallback(wndProc)
	classesMade = map[string]bool{}
)

func registerWnd(hwnd uintptr, fn wndFunc) {
	wndMu.Lock()
	wndHandlers[hwnd] = fn
	wndMu.Unlock()
}

func unregisterWnd(hwnd uintptr) {
	wndMu.Lock()
	delete(wndHandlers, hwnd)
	wndMu.Unlock()
}

func wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	wndMu.Lock()
	fn := wndHandlers[hwnd]
	wndMu.Unlock()
	if fn != nil {
		var res uintptr
		func() {
			defer func() {
				if r := recover(); r != nil {
					os.Stderr.WriteString(fmt.Sprintf("panic in wndproc: %v\n%s", r, debug.Stack()))
				}
			}()
			res = fn(hwnd, uint32(msg), wp, lp)
		}()
		if uint32(msg) == win.WM_NCDESTROY {
			unregisterWnd(hwnd)
		}
		return res
	}
	return win.DefWindowProc(hwnd, uint32(msg), wp, lp)
}

// ensureClass registers a window class exactly once.
func ensureClass(name string, cursor uintptr, style uint32) {
	if classesMade[name] {
		return
	}
	wc := win.WNDCLASSEX{
		CbSize:        uint32(unsafe.Sizeof(win.WNDCLASSEX{})),
		Style:         style,
		LpfnWndProc:   wndCallback,
		HInstance:     win.GetModuleHandle(),
		HCursor:       cursor,
		LpszClassName: win.UTF16(name),
	}
	win.RegisterClassEx(&wc)
	classesMade[name] = true
}

func makeWindow(class string, exStyle, style uint32, x, y, w, h int32, fn wndFunc) uintptr {
	hwnd := win.CreateWindowEx(exStyle, win.UTF16(class), win.UTF16(""), style, x, y, w, h, 0, 0, win.GetModuleHandle())
	if hwnd != 0 && fn != nil {
		registerWnd(hwnd, fn)
	}
	return hwnd
}

// ---- App -------------------------------------------------------------------

// App owns the message window, tray icon, global hotkeys and all sessions.
type App struct {
	inst   uintptr
	hwnd   uintptr
	cfg    Config
	icon   uintptr
	trayOK bool

	overlay  *overlay
	scroll   *scrollSession
	gif      *gifSession
	pins     []*pinWindow
	previews []*previewWindow
	toasts   []*toast

	hotkeyFail []string

	mutex uintptr
}

var current *App

// Main is the entry point called from package main.
func Main() int {
	// Win32 windows are owned by the thread that created them, so the whole
	// UI must stay pinned to one OS thread.
	runtime.LockOSThread()

	// Per-monitor DPI awareness v2 keeps everything in physical pixels.
	if !win.SetProcessDpiAwarenessContext(-4) {
		win.SetProcessDPIAware()
	}

	a := &App{cfg: loadConfig()}
	current = a

	// Single instance.
	if h := win.CreateMutex(appName + ".SingleInstance"); h != 0 {
		if win.GetLastError() == 183 { // ERROR_ALREADY_EXISTS
			win.MessageBox(0, "SlideShoot 已经在运行，请查看任务栏通知区域。", appName, 0x40)
			return 0
		}
		a.mutex = h
	}

	a.inst = win.GetModuleHandle()
	ensureClass(appName+".Msg", win.LoadCursor(win.IDC_ARROW), 0)
	a.hwnd = makeWindow(appName+".Msg", 0, 0, 0, 0, 0, 0, a.msgProc)

	a.setupTray()
	a.registerHotkeys()
	a.startup()
	if os.Getenv("SLIDESHOT_SMOKE") != "" {
		win.SetTimer(a.hwnd, timerSmoke, 900)
	}

	var msg win.MSG
	for {
		r := win.GetMessage(&msg, 0, 0, 0)
		if r <= 0 {
			break
		}
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
	a.shutdown()
	return 0
}

func (a *App) startup() {
	_ = os.MkdirAll(a.cfg.SaveDir, 0o755)
	// Give the tray a moment to appear before the first notification.
	win.SetTimer(a.hwnd, timerStartupHint, 600)
}

const timerStartupHint = 103
const timerSmoke = 104

func (a *App) startupHint() {
	if len(a.hotkeyFail) > 0 {
		a.Toast("热键被占用: " + strings.Join(a.hotkeyFail, "、") + "，请从托盘菜单使用")
		return
	}
	a.Toast("SlideShoot 已启动 · F1 截图 · F3 贴图")
}

func (a *App) shutdown() {
	win.UnregisterHotKey(a.hwnd, hkCapture)
	win.UnregisterHotKey(a.hwnd, hkPin)
	win.UnregisterHotKey(a.hwnd, hkScroll)
	win.UnregisterHotKey(a.hwnd, hkGif)
	if a.icon != 0 {
		win.DestroyIcon(a.icon)
	}
	saveConfig(a.cfg)
}

func (a *App) registerHotkeys() {
	names := []struct {
		id       uint32
		spec     string
		fallback string
		name     string
	}{
		{hkCapture, a.cfg.HotkeyCapture, "F1", "截图"},
		{hkPin, a.cfg.HotkeyPin, "F3", "贴图"},
		{hkScroll, a.cfg.HotkeyScroll, "Shift+F1", "滚动截图"},
		{hkGif, a.cfg.HotkeyGif, "Shift+F2", "录制 GIF"},
	}
	var failed []string
	for _, n := range names {
		spec := n.spec
		if spec == "" {
			spec = n.fallback
		}
		mods, vk, ok := parseHotkey(spec)
		if !ok {
			spec = n.fallback
			mods, vk, _ = parseHotkey(spec)
		}
		if vk == 0 || !win.RegisterHotKey(a.hwnd, n.id, mods|win.MOD_NOREPEAT, vk) {
			// Retry with the default binding before giving up.
			if dmods, dvk, dok := parseHotkey(n.fallback); dok && win.RegisterHotKey(a.hwnd, n.id, dmods|win.MOD_NOREPEAT, dvk) {
				continue
			}
			failed = append(failed, spec+" "+n.name)
		}
	}
	a.hotkeyFail = failed
}

// parseHotkey converts "Ctrl+Shift+F1" into Win32 modifiers and a virtual key.
func parseHotkey(s string) (mods uint32, vk uint32, ok bool) {
	parts := strings.Split(strings.ToUpper(strings.TrimSpace(s)), "+")
	if len(parts) == 0 {
		return 0, 0, false
	}
	for _, p := range parts {
		switch strings.TrimSpace(p) {
		case "CTRL", "CONTROL":
			mods |= win.MOD_CONTROL
		case "ALT":
			mods |= win.MOD_ALT
		case "SHIFT":
			mods |= win.MOD_SHIFT
		case "WIN":
			mods |= win.MOD_WIN
		default:
			key := strings.TrimSpace(p)
			if v, found := keyCodes[key]; found {
				vk = v
				ok = true
			}
		}
	}
	return mods, vk, ok
}

var keyCodes = func() map[string]uint32 {
	m := map[string]uint32{
		"PRINTSCREEN": 0x2C,
		"INSERT":      0x2D,
		"HOME":        0x24,
		"END":         0x23,
		"PAGEUP":      0x21,
		"PAGEDOWN":    0x22,
		"SPACE":       0x20,
		"`":           0xC0,
		"-":           0xBD,
		"=":           0xBB,
	}
	for i := 0; i < 12; i++ {
		m["F"+itoa(i+1)] = win.VK_F1 + uint32(i)
	}
	for c := 'A'; c <= 'Z'; c++ {
		m[string(c)] = uint32(c)
	}
	for c := '0'; c <= '9'; c++ {
		m[string(c)] = uint32(c)
	}
	return m
}()

// ---- tray ------------------------------------------------------------------

func (a *App) setupTray() {
	a.icon = win.IconFromRGBA(trayIcon(32))
	if a.icon == 0 {
		return
	}
	var nid win.NOTIFYICONDATA
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = a.hwnd
	nid.UID = 1
	nid.UFlags = win.NIF_MESSAGE | win.NIF_ICON | win.NIF_TIP
	nid.UCallbackMessage = wmTray
	nid.HIcon = a.icon
	tip := syscall.StringToUTF16("SlideShoot 截图  F1")
	copy(nid.SzTip[:], tip)
	if win.ShellNotifyIcon(true, &nid) {
		a.trayOK = true
	}
}

func (a *App) showTrayMenu() {
	menu := win.CreatePopupMenu()
	defer win.DestroyMenu(menu)
	win.AppendMenu(menu, win.MF_STRING, tmCapture, "截图\tF1")
	win.AppendMenu(menu, win.MF_STRING, tmPin, "贴图\tF3")
	win.AppendMenu(menu, win.MF_STRING, tmScroll, "滚动截图\tShift+F1")
	win.AppendMenu(menu, win.MF_STRING, tmGif, "录制 GIF\tShift+F2")
	win.AppendMenu(menu, win.MF_SEPARATOR, 0, "")
	win.AppendMenu(menu, win.MF_STRING, tmOpenDir, "打开保存目录")
	win.AppendMenu(menu, win.MF_STRING, tmConfig, "编辑配置文件 (config.json)")
	win.AppendMenu(menu, win.MF_STRING, tmClearThru, "取消贴图鼠标穿透")
	win.AppendMenu(menu, win.MF_STRING, tmClosePins, "关闭所有贴图")
	win.AppendMenu(menu, win.MF_STRING, tmAbout, "关于 SlideShoot")
	win.AppendMenu(menu, win.MF_SEPARATOR, 0, "")
	win.AppendMenu(menu, win.MF_STRING, tmExit, "退出")

	p := win.GetCursorPos()
	win.SetForegroundWindow(a.hwnd)
	cmd := win.TrackPopupMenu(menu, win.TPM_RETURNCMD|win.TPM_RIGHTBUTTON, p.X, p.Y, a.hwnd)
	win.PostMessage(a.hwnd, win.WM_NULL, 0, 0)
	if cmd != 0 {
		a.handleMenu(int(cmd))
	}
}

func (a *App) handleMenu(id int) {
	switch id {
	case tmCapture:
		a.StartCapture()
	case tmPin:
		a.PinFromClipboard()
	case tmScroll:
		a.StartScrollCapture()
	case tmGif:
		a.StartGifRecord()
	case tmOpenDir:
		_ = os.MkdirAll(a.cfg.SaveDir, 0o755)
		win.ShellExecute(0, "open", a.cfg.SaveDir, "", "", 1)
	case tmConfig:
		saveConfig(a.cfg)
		win.ShellExecute(0, "open", configPath(), "", "", 1)
	case tmClearThru:
		n := 0
		for _, p := range a.pins {
			if p.clickThru {
				p.setClickThrough(false)
				n++
			}
		}
		if n > 0 {
			a.Toast("已恢复 " + itoa(n) + " 个贴图的鼠标交互")
		} else {
			a.Toast("当前没有鼠标穿透的贴图")
		}
	case tmClosePins:
		pins := append([]*pinWindow{}, a.pins...)
		for _, p := range pins {
			p.close()
		}
		if len(pins) > 0 {
			a.Toast("已关闭 " + itoa(len(pins)) + " 个贴图")
		}
	case tmAbout:
		win.MessageBox(a.hwnd, a.aboutText(), "关于 SlideShoot", 0x40)
	case tmExit:
		win.DestroyWindow(a.hwnd)
	}
}

func (a *App) aboutText() string {
	return "SlideShoot 1.0\n\n" +
		"F1            截图\n" +
		"F3            贴图（粘贴剪贴板图片）\n" +
		"Shift+F1      滚动截图\n" +
		"Shift+F2      录制 GIF\n\n" +
		"截图后：拖拽选择区域，回车复制，Ctrl+S 保存。\n" +
		"贴图窗口：滚轮缩放，Ctrl+滚轮透明度，右键菜单。\n\n" +
		"纯 Go + Win32 实现，保存目录：" + a.cfg.SaveDir
}

// ---- message window --------------------------------------------------------

func (a *App) msgProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case win.WM_HOTKEY:
		a.handleHotkey(uint32(wp))
		return 0
	case wmTray:
		switch uint32(lp) {
		case win.WM_LBUTTONUP, win.WM_LBUTTONDBLCLK:
			a.StartCapture()
		case win.WM_RBUTTONUP:
			a.showTrayMenu()
		}
		return 0
	case win.WM_TIMER:
		a.onTimer(uintptr(wp))
		return 0
	case wmGifDone:
		a.finishGifJob(wp)
		return 0
	case win.WM_DESTROY:
		win.KillTimer(hwnd, 1)
		var nid win.NOTIFYICONDATA
		nid.CbSize = uint32(unsafe.Sizeof(nid))
		nid.HWnd = hwnd
		nid.UID = 1
		win.ShellNotifyIconDelete(&nid)
		win.PostQuitMessage(0)
		return 0
	}
	return win.DefWindowProc(hwnd, msg, wp, lp)
}

func (a *App) handleHotkey(id uint32) {
	switch id {
	case hkCapture:
		a.StartCapture()
	case hkPin:
		a.PinFromClipboard()
	case hkScroll:
		a.StartScrollCapture()
	case hkGif:
		a.StartGifRecord()
	}
}

func (a *App) onTimer(id uintptr) {
	switch id {
	case timerScroll:
		if a.scroll != nil {
			a.scroll.onTimer()
		}
	case timerGif:
		if a.gif != nil {
			a.gif.onTimer(id)
		}
	case timerStartupHint:
		win.KillTimer(a.hwnd, timerStartupHint)
		a.startupHint()
	case timerSmoke:
		win.KillTimer(a.hwnd, timerSmoke)
		win.DestroyWindow(a.hwnd)
	}
}

// ---- public actions --------------------------------------------------------

// StartCapture opens the screenshot overlay.
func (a *App) StartCapture() {
	if a.overlay != nil {
		return
	}
	if a.scroll != nil {
		a.scroll.cancel()
	}
	if a.gif != nil {
		a.gif.cancel()
	}
	ov, err := newOverlay(a)
	if err != nil {
		a.Toast("截图失败: " + err.Error())
		return
	}
	a.overlay = ov
}

// StartScrollCapture lets the user pick a region, then scrolls manually.
func (a *App) StartScrollCapture() {
	if a.overlay != nil || a.scroll != nil {
		return
	}
	a.StartCapture()
	if a.overlay != nil {
		a.overlay.startMode = modeScroll
	}
}

// StartGifRecord records the chosen region to an animated GIF.
func (a *App) StartGifRecord() {
	if a.overlay != nil || a.gif != nil {
		return
	}
	a.StartCapture()
	if a.overlay != nil {
		a.overlay.startMode = modeGif
	}
}

// PinFromClipboard pastes the clipboard image as a floating window.
func (a *App) PinFromClipboard() {
	img, err := win.ClipboardImage()
	if err != nil {
		a.Toast("贴图失败: " + err.Error())
		return
	}
	p := win.GetCursorPos()
	at := image.Pt(int(p.X), int(p.Y))
	if p.X == 0 && p.Y == 0 {
		vs := capture.VirtualScreen()
		at = vs.Min.Add(image.Pt(vs.Dx()/4, vs.Dy()/4))
	}
	a.AddPin(imgutil.Clone(img), at)
}

// AddPin creates a pinned floating image at screen position at.
func (a *App) AddPin(img *image.RGBA, at image.Point) {
	p, err := newPin(a, img, at)
	if err != nil {
		a.Toast("贴图失败: " + err.Error())
		return
	}
	a.pins = append(a.pins, p)
}

func (a *App) removePin(p *pinWindow) {
	for i, v := range a.pins {
		if v == p {
			a.pins = append(a.pins[:i], a.pins[i+1:]...)
			return
		}
	}
}

// SaveImage writes a PNG into the configured save directory.
func (a *App) SaveImage(img *image.RGBA, prefix string) (string, error) {
	if err := os.MkdirAll(a.cfg.SaveDir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s_%s.png", prefix, time.Now().Format("20060102_150405"))
	path := filepath.Join(a.cfg.SaveDir, name)
	if err := imgutil.SavePNG(path, img); err != nil {
		return "", err
	}
	return path, nil
}

// CopyImage puts an image on the clipboard.
func (a *App) CopyImage(img *image.RGBA) error {
	return win.SetClipboardImage(img)
}

// Toast shows a transient notification near the tray.
func (a *App) Toast(text string) {
	t, err := newToast(a, text)
	if err != nil {
		return
	}
	a.toasts = append(a.toasts, t)
	t.layout()
}

func (a *App) removeToast(t *toast) {
	for i, v := range a.toasts {
		if v == t {
			a.toasts = append(a.toasts[:i], a.toasts[i+1:]...)
			return
		}
	}
}

func (a *App) removePreview(p *previewWindow) {
	for i, v := range a.previews {
		if v == p {
			a.previews = append(a.previews[:i], a.previews[i+1:]...)
			return
		}
	}
}

// ---- helpers ---------------------------------------------------------------

func virtScreen() image.Rectangle { return capture.VirtualScreen() }

// ---- tray icon artwork -----------------------------------------------------

func trayIcon(size int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	s := float64(size) / 32.0
	set := func(x, y int, r, g, b, a uint8) {
		if x < 0 || y < 0 || x >= size || y >= size {
			return
		}
		i := img.PixOffset(x, y)
		img.Pix[i] = r
		img.Pix[i+1] = g
		img.Pix[i+2] = b
		img.Pix[i+3] = a
	}
	// rounded square background
	rad := 7.0 * s
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			in := true
			if fx < rad && fy < rad {
				in = (fx-rad)*(fx-rad)+(fy-rad)*(fy-rad) <= rad*rad
			} else if fx > float64(size)-rad && fy < rad {
				dx := fx - (float64(size) - rad)
				in = dx*dx+(fy-rad)*(fy-rad) <= rad*rad
			} else if fx < rad && fy > float64(size)-rad {
				dy := fy - (float64(size) - rad)
				in = (fx-rad)*(fx-rad)+dy*dy <= rad*rad
			} else if fx > float64(size)-rad && fy > float64(size)-rad {
				dx := fx - (float64(size) - rad)
				dy := fy - (float64(size) - rad)
				in = dx*dx+dy*dy <= rad*rad
			}
			if in {
				set(x, y, 0x00, 0x78, 0xD4, 255)
			}
		}
	}
	// white crop corners
	drawLine := func(x0, y0, x1, y1 int, w int) {
		steps := max(abs(x1-x0), abs(y1-y0))
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(max(steps, 1))
			x := int(float64(x0) + (float64(x1)-float64(x0))*t)
			y := int(float64(y0) + (float64(y1)-float64(y0))*t)
			for dy := 0; dy < w; dy++ {
				for dx := 0; dx < w; dx++ {
					set(x+dx, y+dy, 255, 255, 255, 255)
				}
			}
		}
	}
	inset := int(7 * s)
	w := max(1, int(2*s))
	end := size - inset - w
	arm := int(5 * s)
	drawLine(inset, inset, inset+arm, inset, w)
	drawLine(inset, inset, inset, inset+arm, w)
	drawLine(end, inset, end-arm, inset, w)
	drawLine(end, inset, end, inset+arm, w)
	drawLine(inset, end, inset+arm, end, w)
	drawLine(inset, end, inset, end-arm, w)
	drawLine(end, end, end-arm, end, w)
	drawLine(end, end, end, end-arm, w)
	// inner dot
	if size >= 24 {
		cx, cy := size/2, size/2
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				set(cx+dx, cy+dy, 255, 255, 255, 255)
			}
		}
	}
	return img
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
