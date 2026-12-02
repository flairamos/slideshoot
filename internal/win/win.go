// Package win contains the minimal Win32 bindings SlideShoot needs.
//
// Everything goes through syscall.NewLazyDLL so the program has zero
// third-party dependencies and compiles with the stock Go toolchain.
package win

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	msimg32  = syscall.NewLazyDLL("msimg32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
)

// ---- window messages -------------------------------------------------------

const (
	WM_NULL             = 0x0000
	WM_CREATE           = 0x0001
	WM_DESTROY          = 0x0002
	WM_MOVE             = 0x0003
	WM_SIZE             = 0x0005
	WM_ACTIVATE         = 0x0006
	WM_SETFOCUS         = 0x0007
	WM_KILLFOCUS        = 0x0008
	WM_SETREDRAW        = 0x000B
	WM_PAINT            = 0x000F
	WM_CLOSE            = 0x0010
	WM_QUIT             = 0x0012
	WM_ERASEBKGND       = 0x0014
	WM_SETCURSOR        = 0x0020
	WM_GETMINMAXINFO    = 0x0024
	WM_NCCREATE         = 0x0081
	WM_NCDESTROY        = 0x0082
	WM_NCHITTEST        = 0x0084
	WM_KEYDOWN          = 0x0100
	WM_KEYUP            = 0x0101
	WM_CHAR             = 0x0102
	WM_SYSKEYDOWN       = 0x0104
	WM_SYSKEYUP         = 0x0105
	WM_TIMER            = 0x0113
	WM_MOUSEMOVE        = 0x0200
	WM_LBUTTONDOWN      = 0x0201
	WM_LBUTTONUP        = 0x0202
	WM_LBUTTONDBLCLK    = 0x0203
	WM_RBUTTONDOWN      = 0x0204
	WM_RBUTTONUP        = 0x0205
	WM_MBUTTONDOWN      = 0x0207
	WM_MBUTTONUP        = 0x0208
	WM_MOUSEWHEEL       = 0x020A
	WM_MOUSEHWHEEL      = 0x020E
	WM_CAPTURECHANGED   = 0x0215
	WM_DPICHANGED       = 0x02E0
	WM_HOTKEY           = 0x0312
	WM_APP              = 0x8000
	WM_DWMCOMPOSITION   = 0x031E
	WM_DRAWITEM         = 0x002B
	WM_MEASUREITEM      = 0x002C
	WM_INITMENUPOPUP    = 0x0117
	WM_CONTEXTMENU      = 0x007B
	WM_SETICON          = 0x0080
	WM_GETICON          = 0x007F
	WM_MOUSEACTIVATE    = 0x0021
	WM_WINDOWPOSCHANGE  = 0x0046
	WM_WINDOWPOSCHANGED = 0x0047
	WM_COMMAND          = 0x0111
	WM_CTLCOLOREDIT     = 0x0133
	WM_IME_CHAR         = 0x0286
	WM_SETFONT          = 0x0030
)

// ---- window styles ---------------------------------------------------------

const (
	WS_OVERLAPPED   = 0x00000000
	WS_POPUP        = 0x80000000
	WS_CHILD        = 0x40000000
	WS_MINIMIZE     = 0x20000000
	WS_VISIBLE      = 0x10000000
	WS_DISABLED     = 0x08000000
	WS_CLIPSIBLINGS = 0x04000000
	WS_CLIPCHILDREN = 0x02000000
	WS_CAPTION      = 0x00C00000
	WS_BORDER       = 0x00800000
	WS_DLGFRAME     = 0x00400000
	WS_VSCROLL      = 0x00200000
	WS_HSCROLL      = 0x00100000
	WS_SYSMENU      = 0x00080000
	WS_THICKFRAME   = 0x00040000
	WS_MINIMIZEBOX  = 0x00020000
	WS_MAXIMIZEBOX  = 0x00010000

	WS_OVERLAPPEDWINDOW = WS_OVERLAPPED | WS_CAPTION | WS_SYSMENU | WS_THICKFRAME | WS_MINIMIZEBOX | WS_MAXIMIZEBOX

	WS_EX_DLGMODALFRAME       = 0x00000001
	WS_EX_TOPMOST             = 0x00000008
	WS_EX_TRANSPARENT         = 0x00000020
	WS_EX_TOOLWINDOW          = 0x00000080
	WS_EX_APPWINDOW           = 0x00040000
	WS_EX_LAYERED             = 0x00080000
	WS_EX_NOACTIVATE          = 0x08000000
	WS_EX_COMPOSITED          = 0x02000000
	WS_EX_NOREDIRECTIONBITMAP = 0x00200000

	CS_DBLCLKS    = 0x0008
	CS_HREDRAW    = 0x0002
	CS_VREDRAW    = 0x0001
	CS_DROPSHADOW = 0x00020000
)

const (
	SW_HIDE           = 0
	SW_SHOWNORMAL     = 1
	SW_SHOWNOACTIVATE = 4
	SW_SHOW           = 5
	SW_MINIMIZE       = 6
	SW_RESTORE        = 9
	SW_SHOWDEFAULT    = 10

	SWP_NOSIZE        = 0x0001
	SWP_NOMOVE        = 0x0002
	SWP_NOZORDER      = 0x0004
	SWP_NOREDRAW      = 0x0008
	SWP_NOACTIVATE    = 0x0010
	SWP_FRAMECHANGED  = 0x0020
	SWP_SHOWWINDOW    = 0x0040
	SWP_HIDEWINDOW    = 0x0080
	SWP_NOOWNERZORDER = 0x0200

	HWND_TOPMOST   = ^uintptr(0) // -1
	HWND_NOTOPMOST = ^uintptr(1) // -2
)

const (
	GWL_STYLE     = -16
	GWL_EXSTYLE   = -20
	GWL_WNDPROC   = -4
	GWLP_USERDATA = -21
	GWLP_WNDPROC  = -4
)

const (
	SM_CXSCREEN        = 0
	SM_CYSCREEN        = 1
	SM_XVIRTUALSCREEN  = 76
	SM_YVIRTUALSCREEN  = 77
	SM_CXVIRTUALSCREEN = 78
	SM_CYVIRTUALSCREEN = 79
	SM_CXSIZEFRAME     = 32
	SM_CYSIZEFRAME     = 33
	SM_CYCAPTION       = 4
	SM_SWAPBUTTON      = 23
)

const (
	IDC_ARROW    = 32512
	IDC_IBEAM    = 32513
	IDC_WAIT     = 32514
	IDC_CROSS    = 32515
	IDC_SIZEALL  = 32646
	IDC_SIZENWSE = 32642
	IDC_SIZENESW = 32643
	IDC_SIZEWE   = 32644
	IDC_SIZENS   = 32645
	IDC_HAND     = 32649
	IDC_NO       = 32648
)

// ---- GDI -------------------------------------------------------------------

const (
	SRCCOPY    = 0x00CC0020
	CAPTUREBLT = 0x40000000
	NOTSRCCOPY = 0x00330008
	BLACKNESS  = 0x00000042
	WHITENESS  = 0x00FF0062
	PATCOPY    = 0x00F00021
	PATPAINT   = 0x00FB0A09

	BI_RGB         = 0
	DIB_RGB_COLORS = 0

	PS_SOLID            = 0
	PS_NULL             = 5
	PS_GEOMETRIC        = 0x00010000
	PS_ENDCAP_ROUND     = 0x00000000
	PS_ENDCAP_SQUARE    = 0x00000100
	PS_JOIN_ROUND       = 0x00000000
	BS_SOLID            = 0
	WHITE_BRUSH         = 0
	LTGRAY_BRUSH        = 1
	GRAY_BRUSH          = 2
	HOLLOW_BRUSH        = 5
	NULL_BRUSH          = HOLLOW_BRUSH
	BLACK_BRUSH         = 4
	NULL_PEN            = 8
	TRANSPARENT         = 1
	OPAQUE              = 2
	DT_LEFT             = 0x0000
	DT_CENTER           = 0x0001
	DT_RIGHT            = 0x0002
	DT_TOP              = 0x0000
	DT_VCENTER          = 0x0004
	DT_NOPREFIX         = 0x0800
	DT_WORDBREAK        = 0x0010
	DT_SINGLELINE       = 0x0020
	DT_NOCLIP           = 0x0100
	DT_CALCRECT         = 0x0400
	DT_END_ELLIPSIS     = 0x8000
	FW_NORMAL           = 400
	FW_MEDIUM           = 500
	FW_SEMIBOLD         = 600
	FW_BOLD             = 700
	ANTIALIASED_QUALITY = 4
	CLEARTYPE_QUALITY   = 5
	DEFAULT_CHARSET     = 1
	GB2312_CHARSET      = 134

	R2_COPYPEN = 13

	HALFTONE     = 4
	COLORONCOLOR = 3

	AC_SRC_OVER  = 0
	AC_SRC_ALPHA = 1

	WDA_NONE               = 0x00000000
	WDA_MONITOR            = 0x00000001
	WDA_EXCLUDEFROMCAPTURE = 0x00000011

	ULW_COLORKEY = 0x00000001
	ULW_ALPHA    = 0x00000002
	ULW_OPAQUE   = 0x00000004
)

const (
	RGN_AND  = 1
	RGN_OR   = 2
	RGN_XOR  = 3
	RGN_DIFF = 4
	RGN_COPY = 5
)

const (
	CF_TEXT        = 1
	CF_BITMAP      = 2
	CF_DIB         = 8
	CF_UNICODETEXT = 13
	CF_DIBV5       = 17
	CF_HDROP       = 15
	GMEM_MOVEABLE  = 0x0002
)

// ---- structs ---------------------------------------------------------------

type POINT struct{ X, Y int32 }

type RECT struct{ Left, Top, Right, Bottom int32 }

type SIZE struct{ Cx, Cy int32 }

type MSG struct {
	HWnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       POINT
	LPrivate uint32
}

type WNDCLASSEX struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type PAINTSTRUCT struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     RECT
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type BITMAPINFOHEADER struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type RGBQUAD struct{ Blue, Green, Red, Reserved byte }

type BITMAPINFO struct {
	BmiHeader BITMAPINFOHEADER
	BmiColors [1]RGBQUAD
}

type BLENDFUNCTION struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

type LOGBRUSH struct {
	LbStyle uint32
	LbColor uint32
	LbHatch uintptr
}

type ICONINFO struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

type GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type NOTIFYICONDATA struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         GUID
	HBalloonIcon     uintptr
}

type MENUITEMINFO struct {
	CbSize        uint32
	FMask         uint32
	FType         uint32
	FState        uint32
	WID           uint32
	HSubMenu      uintptr
	HbmpChecked   uintptr
	HbmpUnchecked uintptr
	DwItemData    uintptr
	DwTypeData    *uint16
	Cch           uint32
	HbmpItem      uintptr
}

type MSLLHOOKSTRUCT struct {
	Pt          POINT
	MouseData   uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type KBDLLHOOKSTRUCT struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type CREATESTRUCT struct {
	LpCreateParams uintptr
	HInstance      uintptr
	HMenu          uintptr
	HWndParent     uintptr
	Cy             int32
	Cx             int32
	Y              int32
	X              int32
	Style          int32
	LpszName       *uint16
	LpszClass      *uint16
	DwExStyle      uint32
}

// ---- constants for shell / hotkeys ----------------------------------------

const (
	NIF_MESSAGE = 0x00000001
	NIF_ICON    = 0x00000002
	NIF_TIP     = 0x00000004
	NIF_STATE   = 0x00000008
	NIF_INFO    = 0x00000010

	NIM_ADD        = 0x00000000
	NIM_MODIFY     = 0x00000001
	NIM_DELETE     = 0x00000002
	NIM_SETVERSION = 0x00000004

	NOTIFYICON_VERSION_4 = 4

	MOD_ALT      = 0x0001
	MOD_CONTROL  = 0x0002
	MOD_SHIFT    = 0x0004
	MOD_WIN      = 0x0008
	MOD_NOREPEAT = 0x4000

	VK_BACK      = 0x08
	VK_TAB       = 0x09
	VK_RETURN    = 0x0D
	VK_SHIFT     = 0x10
	VK_CONTROL   = 0x11
	VK_MENU      = 0x12
	VK_ESCAPE    = 0x1B
	VK_SPACE     = 0x20
	VK_PRIOR     = 0x21
	VK_NEXT      = 0x22
	VK_END       = 0x23
	VK_HOME      = 0x24
	VK_LEFT      = 0x25
	VK_UP        = 0x26
	VK_RIGHT     = 0x27
	VK_DOWN      = 0x28
	VK_DELETE    = 0x2E
	VK_0         = 0x30
	VK_9         = 0x39
	VK_A         = 0x41
	VK_C         = 0x43
	VK_G         = 0x47
	VK_S         = 0x53
	VK_V         = 0x56
	VK_X         = 0x58
	VK_Z         = 0x5A
	VK_F1        = 0x70
	VK_F2        = 0x71
	VK_F3        = 0x72
	VK_F4        = 0x73
	VK_F5        = 0x74
	VK_F6        = 0x75
	VK_F7        = 0x76
	VK_F8        = 0x77
	VK_F9        = 0x78
	VK_F10       = 0x79
	VK_F11       = 0x7A
	VK_F12       = 0x7B
	VK_OEM_PLUS  = 0xBB
	VK_OEM_MINUS = 0xBD
	VK_OEM_3     = 0xC0
)

const (
	TPM_LEFTALIGN    = 0x0000
	TPM_CENTERALIGN  = 0x0004
	TPM_RIGHTALIGN   = 0x0008
	TPM_TOPALIGN     = 0x0000
	TPM_VCENTERALIGN = 0x0010
	TPM_BOTTOMALIGN  = 0x0020
	TPM_LEFTBUTTON   = 0x0000
	TPM_RIGHTBUTTON  = 0x0002
	TPM_RETURNCMD    = 0x0100
	TPM_NONOTIFY     = 0x0080
	TPM_RECURSE      = 0x0001
	MF_STRING        = 0x0000
	MF_GRAYED        = 0x0001
	MF_DISABLED      = 0x0002
	MF_CHECKED       = 0x0008
	MF_POPUP         = 0x0010
	MF_SEPARATOR     = 0x0800
	MF_DEFAULT       = 0x1000
	MF_UNCHECKED     = 0x0000
)

const (
	WH_MOUSE_LL    = 14
	WH_KEYBOARD_LL = 13
	LLKHF_UP       = 0x80
)

const (
	DIB_RGB_COLORS2 = 0
)

// ---- procs -----------------------------------------------------------------

var (
	pRegisterClassExW              = user32.NewProc("RegisterClassExW")
	pUnregisterClassW              = user32.NewProc("UnregisterClassW")
	pCreateWindowExW               = user32.NewProc("CreateWindowExW")
	pDestroyWindow                 = user32.NewProc("DestroyWindow")
	pDefWindowProcW                = user32.NewProc("DefWindowProcW")
	pShowWindow                    = user32.NewProc("ShowWindow")
	pUpdateWindow                  = user32.NewProc("UpdateWindow")
	pSetWindowPos                  = user32.NewProc("SetWindowPos")
	pMoveWindow                    = user32.NewProc("MoveWindow")
	pGetMessageW                   = user32.NewProc("GetMessageW")
	pPeekMessageW                  = user32.NewProc("PeekMessageW")
	pTranslateMessage              = user32.NewProc("TranslateMessage")
	pDispatchMessageW              = user32.NewProc("DispatchMessageW")
	pPostQuitMessage               = user32.NewProc("PostQuitMessage")
	pPostMessageW                  = user32.NewProc("PostMessageW")
	pSendMessageW                  = user32.NewProc("SendMessageW")
	pInvalidateRect                = user32.NewProc("InvalidateRect")
	pBeginPaint                    = user32.NewProc("BeginPaint")
	pEndPaint                      = user32.NewProc("EndPaint")
	pGetClientRect                 = user32.NewProc("GetClientRect")
	pGetWindowRect                 = user32.NewProc("GetWindowRect")
	pAdjustWindowRectEx            = user32.NewProc("AdjustWindowRectEx")
	pAdjustWindowRectExForDpi      = user32.NewProc("AdjustWindowRectExForDpi")
	pSetCapture                    = user32.NewProc("SetCapture")
	pReleaseCapture                = user32.NewProc("ReleaseCapture")
	pGetDC                         = user32.NewProc("GetDC")
	pReleaseDC                     = user32.NewProc("ReleaseDC")
	pGetCursorPos                  = user32.NewProc("GetCursorPos")
	pScreenToClient                = user32.NewProc("ScreenToClient")
	pClientToScreen                = user32.NewProc("ClientToScreen")
	pSetCursor                     = user32.NewProc("SetCursor")
	pLoadCursorW                   = user32.NewProc("LoadCursorW")
	pSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	pGetForegroundWindow           = user32.NewProc("GetForegroundWindow")
	pGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	pRegisterHotKey                = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey              = user32.NewProc("UnregisterHotKey")
	pGetKeyState                   = user32.NewProc("GetKeyState")
	pGetAsyncKeyState              = user32.NewProc("GetAsyncKeyState")
	pSetTimer                      = user32.NewProc("SetTimer")
	pKillTimer                     = user32.NewProc("KillTimer")
	pMessageBoxW                   = user32.NewProc("MessageBoxW")
	pSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pSetWindowsHookExW             = user32.NewProc("SetWindowsHookExW")
	pUnhookWindowsHookEx           = user32.NewProc("UnhookWindowsHookEx")
	pCallNextHookEx                = user32.NewProc("CallNextHookEx")
	pSetWindowLongPtrW             = user32.NewProc("SetWindowLongPtrW")
	pSetWindowDisplayAffinity      = user32.NewProc("SetWindowDisplayAffinity")
	pGetWindowLongPtrW             = user32.NewProc("GetWindowLongPtrW")
	pSetLayeredWindowAttributes    = user32.NewProc("SetLayeredWindowAttributes")
	pUpdateLayeredWindow           = user32.NewProc("UpdateLayeredWindow")
	pGetWindowDC                   = user32.NewProc("GetWindowDC")
	pClipCursor                    = user32.NewProc("ClipCursor")
	pOpenClipboard                 = user32.NewProc("OpenClipboard")
	pEmptyClipboard                = user32.NewProc("EmptyClipboard")
	pSetClipboardData              = user32.NewProc("SetClipboardData")
	pGetClipboardData              = user32.NewProc("GetClipboardData")
	pIsClipboardFormatAvailable    = user32.NewProc("IsClipboardFormatAvailable")
	pRegisterClipboardFormatW      = user32.NewProc("RegisterClipboardFormatW")
	pCloseClipboard                = user32.NewProc("CloseClipboard")
	pGetClipboardSequenceNumber    = user32.NewProc("GetClipboardSequenceNumber")
	pCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	pAppendMenuW                   = user32.NewProc("AppendMenuW")
	pDestroyMenu                   = user32.NewProc("DestroyMenu")
	pTrackPopupMenu                = user32.NewProc("TrackPopupMenu")
	pSetMenuDefaultItem            = user32.NewProc("SetMenuDefaultItem")
	pCreateIconIndirect            = user32.NewProc("CreateIconIndirect")
	pDestroyIcon                   = user32.NewProc("DestroyIcon")
	pSetActiveWindow               = user32.NewProc("SetActiveWindow")
	pAttachThreadInput             = user32.NewProc("AttachThreadInput")
	pGetWindowThreadProcessId      = user32.NewProc("GetWindowThreadProcessId")
	pGetCurrentThreadId            = user32.NewProc("GetCurrentThreadId")
	pEnableWindow                  = user32.NewProc("EnableWindow")
	pIsWindowVisible               = user32.NewProc("IsWindowVisible")
	pGetCursorInfo                 = user32.NewProc("GetCursorInfo")
	pDrawIconEx                    = user32.NewProc("DrawIconEx")
	pGetIconInfo                   = user32.NewProc("GetIconInfo")
	pSystemParametersInfoW         = user32.NewProc("SystemParametersInfoW")
	pSetWindowTextW                = user32.NewProc("SetWindowTextW")
	pCallWindowProcW               = user32.NewProc("CallWindowProcW")
	pGetWindowTextW                = user32.NewProc("GetWindowTextW")
	pShowCursor                    = user32.NewProc("ShowCursor")
	pWaitMessage                   = user32.NewProc("WaitMessage")
	pGetMessageTime                = user32.NewProc("GetMessageTime")
	pRegisterWindowMessageW        = user32.NewProc("RegisterWindowMessageW")
	pMonitorFromPoint              = user32.NewProc("MonitorFromPoint")
	pGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	pEnumDisplayMonitors           = user32.NewProc("EnumDisplayMonitors")
	pGetDCEx                       = user32.NewProc("GetDCEx")
	pRedrawWindow                  = user32.NewProc("RedrawWindow")
	pValidateRect                  = user32.NewProc("ValidateRect")
	pFrameRect                     = user32.NewProc("FrameRect")
	pFillRect                      = user32.NewProc("FillRect")
	pCreateCaret                   = user32.NewProc("CreateCaret")
	pShowCaret                     = user32.NewProc("ShowCaret")
	pSetCaretPos                   = user32.NewProc("SetCaretPos")
	pDestroyCaret                  = user32.NewProc("DestroyCaret")
	pGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	pGetThreadDpiAwarenessContext  = user32.NewProc("GetThreadDpiAwarenessContext")
	pAreDpiAwarenessContextsEqual  = user32.NewProc("AreDpiAwarenessContextsEqual")
	pGetDpiForMonitor              = syscall.NewLazyDLL("shcore.dll").NewProc("GetDpiForMonitor")
	pSetThreadDpiAwarenessContext  = user32.NewProc("SetThreadDpiAwarenessContext")
	pGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
	pIsZoomed                      = user32.NewProc("IsZoomed")
	pMapWindowPoints               = user32.NewProc("MapWindowPoints")
	pSetFocus                      = user32.NewProc("SetFocus")

	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pCreateDIBSection       = gdi32.NewProc("CreateDIBSection")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pStretchBlt             = gdi32.NewProc("StretchBlt")
	pSetStretchBltMode      = gdi32.NewProc("SetStretchBltMode")
	pGetDIBits              = gdi32.NewProc("GetDIBits")
	pSetDIBitsToDevice      = gdi32.NewProc("SetDIBitsToDevice")
	pStretchDIBits          = gdi32.NewProc("StretchDIBits")
	pCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	pCreatePen              = gdi32.NewProc("CreatePen")
	pExtCreatePen           = gdi32.NewProc("ExtCreatePen")
	pCreateFontW            = gdi32.NewProc("CreateFontW")
	pSetBkMode              = gdi32.NewProc("SetBkMode")
	pSetTextColor           = gdi32.NewProc("SetTextColor")
	pSetBkColor             = gdi32.NewProc("SetBkColor")
	pDrawTextW              = user32.NewProc("DrawTextW")
	pTextOutW               = gdi32.NewProc("TextOutW")
	pRectangle              = gdi32.NewProc("Rectangle")
	pRoundRect              = gdi32.NewProc("RoundRect")
	pEllipse                = gdi32.NewProc("Ellipse")
	pMoveToEx               = gdi32.NewProc("MoveToEx")
	pLineTo                 = gdi32.NewProc("LineTo")
	pPolyline               = gdi32.NewProc("Polyline")
	pPolygon                = gdi32.NewProc("Polygon")
	pCreateRectRgn          = gdi32.NewProc("CreateRectRgn")
	pCreateRoundRectRgn     = gdi32.NewProc("CreateRoundRectRgn")
	pCreateBitmap           = gdi32.NewProc("CreateBitmap")
	pWindowFromPoint        = user32.NewProc("WindowFromPoint")
	pGetAncestor            = user32.NewProc("GetAncestor")
	pIsWindow               = user32.NewProc("IsWindow")
	pSetWindowRgn           = user32.NewProc("SetWindowRgn")
	pSelectClipRgn          = gdi32.NewProc("SelectClipRgn")
	pSetViewportOrgEx       = gdi32.NewProc("SetViewportOrgEx")
	pSetWindowOrgEx         = gdi32.NewProc("SetWindowOrgEx")
	pGdiFlush               = gdi32.NewProc("GdiFlush")
	pGetPixel               = gdi32.NewProc("GetPixel")
	pSetPixelV              = gdi32.NewProc("SetPixelV")
	pGetStockObject         = gdi32.NewProc("GetStockObject")
	pSetTextAlign           = gdi32.NewProc("SetTextAlign")
	pGetTextExtentPoint32W  = gdi32.NewProc("GetTextExtentPoint32W")
	pOffsetViewportOrgEx    = gdi32.NewProc("OffsetViewportOrgEx")
	pCombineRgn             = gdi32.NewProc("CombineRgn")
	pGetObjectW             = gdi32.NewProc("GetObjectW")
	pPatBlt                 = gdi32.NewProc("PatBlt")

	pAlphaBlend = msimg32.NewProc("AlphaBlend")

	pGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	pSetConsoleOutputCP = kernel32.NewProc("SetConsoleOutputCP")
	pGetLastError       = kernel32.NewProc("GetLastError")
	pGlobalAlloc        = kernel32.NewProc("GlobalAlloc")
	pGlobalLock         = kernel32.NewProc("GlobalLock")
	pGlobalUnlock       = kernel32.NewProc("GlobalUnlock")
	pGlobalFree         = kernel32.NewProc("GlobalFree")
	pGlobalSize         = kernel32.NewProc("GlobalSize")
	pGetTickCount       = kernel32.NewProc("GetTickCount")
	pSleep              = kernel32.NewProc("Sleep")
	pGetTickCount64     = kernel32.NewProc("GetTickCount64")
	pCreateMutexW       = kernel32.NewProc("CreateMutexW")
	pCreateDirectoryW   = kernel32.NewProc("CreateDirectoryW")
	pGetModuleFileNameW = kernel32.NewProc("GetModuleFileNameW")

	pShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
	pSHGetFolderPathW = shell32.NewProc("SHGetFolderPathW")
	pShellExecuteW    = shell32.NewProc("ShellExecuteW")

	pDwmExtendFrameIntoClientArea = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
	pDwmSetWindowAttribute        = dwmapi.NewProc("DwmSetWindowAttribute")
	pDwmGetWindowAttribute        = dwmapi.NewProc("DwmGetWindowAttribute")

	pOleInitialize = syscall.NewLazyDLL("ole32.dll").NewProc("OleInitialize")
)

// ---- helpers ---------------------------------------------------------------

func UTF16(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

func UTF16Slice(s string) []uint16 {
	r := syscall.StringToUTF16(s)
	return r
}

func LoWord(v uintptr) int32  { return int32(int16(uint16(v))) }
func HiWord(v uintptr) int32  { return int32(int16(uint16(v >> 16))) }
func LParamX(v uintptr) int32 { return int32(int16(uint16(v))) }
func LParamY(v uintptr) int32 { return int32(int16(uint16(v >> 16))) }

func MakeIntAtomResource(l, h int32) uintptr {
	return uintptr(uint32(uint16(l)) | uint32(uint16(h))<<16)
}

// ---- user32 wrappers -------------------------------------------------------

func RegisterClassEx(wc *WNDCLASSEX) uint16 {
	r, _, _ := pRegisterClassExW.Call(uintptr(unsafe.Pointer(wc)))
	return uint16(r)
}

func UnregisterClass(name *uint16) { pUnregisterClassW.Call(uintptr(unsafe.Pointer(name)), 0) }

func CreateWindowEx(exStyle uint32, class, title *uint16, style uint32, x, y, w, h int32, parent, menu uintptr, inst uintptr) uintptr {
	r, _, _ := pCreateWindowExW.Call(uintptr(exStyle), uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)),
		uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h), parent, menu, inst, 0)
	return r
}

func DestroyWindow(hwnd uintptr) { pDestroyWindow.Call(hwnd) }

func DefWindowProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

func ShowWindow(hwnd uintptr, cmd int32) { pShowWindow.Call(hwnd, uintptr(cmd)) }
func UpdateWindow(hwnd uintptr)          { pUpdateWindow.Call(hwnd) }

func SetWindowPos(hwnd, after uintptr, x, y, cx, cy int32, flags uint32) {
	pSetWindowPos.Call(hwnd, after, uintptr(x), uintptr(y), uintptr(cx), uintptr(cy), uintptr(flags))
}

func MoveWindow(hwnd uintptr, x, y, w, h int32, repaint bool) {
	pMoveWindow.Call(hwnd, uintptr(x), uintptr(y), uintptr(w), uintptr(h), boolArg(repaint))
}

func GetMessage(msg *MSG, hwnd uintptr, min, max uint32) int32 {
	r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(msg)), hwnd, uintptr(min), uintptr(max))
	return int32(r)
}

func PeekMessage(msg *MSG, hwnd uintptr, min, max uint32, remove uint32) bool {
	r, _, _ := pPeekMessageW.Call(uintptr(unsafe.Pointer(msg)), hwnd, uintptr(min), uintptr(max), uintptr(remove))
	return r != 0
}

func TranslateMessage(msg *MSG)  { pTranslateMessage.Call(uintptr(unsafe.Pointer(msg))) }
func DispatchMessage(msg *MSG)   { pDispatchMessageW.Call(uintptr(unsafe.Pointer(msg))) }
func PostQuitMessage(code int32) { pPostQuitMessage.Call(uintptr(code)) }

func PostMessage(hwnd uintptr, msg uint32, wp, lp uintptr) bool {
	r, _, _ := pPostMessageW.Call(hwnd, uintptr(msg), wp, lp)
	return r != 0
}

func SendMessage(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	r, _, _ := pSendMessageW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

func InvalidateRect(hwnd uintptr, r *RECT, erase bool) {
	pInvalidateRect.Call(hwnd, uintptr(unsafe.Pointer(r)), boolArg(erase))
}

func BeginPaint(hwnd uintptr, ps *PAINTSTRUCT) uintptr {
	r, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(ps)))
	return r
}

func EndPaint(hwnd uintptr, ps *PAINTSTRUCT) { pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(ps))) }

func GetClientRect(hwnd uintptr) (RECT, bool) {
	var r RECT
	ok, _, _ := pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r, ok != 0
}

func GetWindowRect(hwnd uintptr) (RECT, bool) {
	var r RECT
	ok, _, _ := pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r, ok != 0
}

func AdjustWindowRectEx(r *RECT, style uint32, menu bool, exStyle uint32) {
	pAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(r)), uintptr(style), boolArg(menu), uintptr(exStyle))
}

// AdjustWindowRectExForDpi is the DPI-correct variant; the plain version uses
// the calling thread's DPI and produces wrong client sizes on mixed-DPI setups.
func AdjustWindowRectExForDpi(r *RECT, style uint32, menu bool, exStyle uint32, dpi uint32) {
	if err := pAdjustWindowRectExForDpi.Find(); err != nil {
		AdjustWindowRectEx(r, style, menu, exStyle)
		return
	}
	pAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(r)), uintptr(style), boolArg(menu), uintptr(exStyle), uintptr(dpi))
}

func SetCapture(hwnd uintptr) { pSetCapture.Call(hwnd) }
func ReleaseCapture()         { pReleaseCapture.Call() }
func GetDC(hwnd uintptr) uintptr {
	r, _, _ := pGetDC.Call(hwnd)
	return r
}
func ReleaseDC(hwnd, dc uintptr) { pReleaseDC.Call(hwnd, dc) }
func GetWindowDC(hwnd uintptr) uintptr {
	r, _, _ := pGetWindowDC.Call(hwnd)
	return r
}

func GetCursorPos() POINT {
	var p POINT
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p
}

func ScreenToClient(hwnd uintptr, pt *POINT) { pScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(pt))) }
func ClientToScreen(hwnd uintptr, pt *POINT) { pClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(pt))) }

func SetCursor(h uintptr) { pSetCursor.Call(h) }
func LoadCursor(id uintptr) uintptr {
	r, _, _ := pLoadCursorW.Call(0, id)
	return r
}
func SetForegroundWindow(hwnd uintptr) { pSetForegroundWindow.Call(hwnd) }
func SetFocus(hwnd uintptr)            { pSetFocus.Call(hwnd) }
func GetForegroundWindow() uintptr {
	r, _, _ := pGetForegroundWindow.Call()
	return r
}
func GetSystemMetrics(i int32) int32 {
	r, _, _ := pGetSystemMetrics.Call(uintptr(i))
	return int32(r)
}

func RegisterHotKey(hwnd uintptr, id uint32, mods, vk uint32) bool {
	r, _, _ := pRegisterHotKey.Call(hwnd, uintptr(id), uintptr(mods), uintptr(vk))
	return r != 0
}
func UnregisterHotKey(hwnd uintptr, id uint32) { pUnregisterHotKey.Call(hwnd, uintptr(id)) }

func GetKeyState(vk int32) int16 {
	r, _, _ := pGetKeyState.Call(uintptr(vk))
	return int16(r)
}
func GetAsyncKeyState(vk int32) int16 {
	r, _, _ := pGetAsyncKeyState.Call(uintptr(vk))
	return int16(r)
}
func KeyDown(vk int32) bool { return uint16(GetKeyState(vk))&0x8000 != 0 }

func SetTimer(hwnd uintptr, id uintptr, ms uint32) uintptr {
	r, _, _ := pSetTimer.Call(hwnd, id, uintptr(ms), 0)
	return r
}
func KillTimer(hwnd uintptr, id uintptr) { pKillTimer.Call(hwnd, id) }

func MessageBox(hwnd uintptr, text, caption string, flags uint32) int32 {
	r, _, _ := pMessageBoxW.Call(hwnd, uintptr(unsafe.Pointer(UTF16(text))), uintptr(unsafe.Pointer(UTF16(caption))), uintptr(flags))
	return int32(r)
}

func SetProcessDPIAware() { pSetProcessDPIAware.Call() }

func SetProcessDpiAwarenessContext(ctx int32) bool {
	if err := pSetProcessDpiAwarenessContext.Find(); err != nil {
		return false
	}
	r, _, _ := pSetProcessDpiAwarenessContext.Call(uintptr(ctx))
	return r != 0
}

func SetWindowsHookEx(idHook int32, fn uintptr, hmod uintptr, threadID uint32) uintptr {
	r, _, _ := pSetWindowsHookExW.Call(uintptr(idHook), fn, hmod, uintptr(threadID))
	return r
}
func UnhookWindowsHookEx(h uintptr) { pUnhookWindowsHookEx.Call(h) }
func CallNextHookEx(h uintptr, code int32, wp, lp uintptr) uintptr {
	r, _, _ := pCallNextHookEx.Call(h, uintptr(code), wp, lp)
	return r
}

func SetWindowLongPtr(hwnd uintptr, idx int32, val uintptr) uintptr {
	r, _, _ := pSetWindowLongPtrW.Call(hwnd, uintptr(idx), val)
	return r
}

// SetWindowDisplayAffinity excludes a window from screen capture when the OS
// supports WDA_EXCLUDEFROMCAPTURE (Windows 10 2004+).
func SetWindowDisplayAffinity(hwnd uintptr, affinity uint32) bool {
	if err := pSetWindowDisplayAffinity.Find(); err != nil {
		return false
	}
	r, _, _ := pSetWindowDisplayAffinity.Call(hwnd, uintptr(affinity))
	return r != 0
}
func GetWindowLongPtr(hwnd uintptr, idx int32) uintptr {
	r, _, _ := pGetWindowLongPtrW.Call(hwnd, uintptr(idx))
	return r
}

func SetLayeredWindowAttributes(hwnd uintptr, crKey uint32, alpha byte, flags uint32) bool {
	r, _, _ := pSetLayeredWindowAttributes.Call(hwnd, uintptr(crKey), uintptr(alpha), uintptr(flags))
	return r != 0
}

func UpdateLayeredWindow(hwnd, dstDC uintptr, pt *POINT, size *SIZE, srcDC uintptr, srcPt *POINT, crKey uint32, blend *BLENDFUNCTION, flags uint32) bool {
	r, _, _ := pUpdateLayeredWindow.Call(hwnd, dstDC, uintptr(unsafe.Pointer(pt)), uintptr(unsafe.Pointer(size)),
		srcDC, uintptr(unsafe.Pointer(srcPt)), uintptr(crKey), uintptr(unsafe.Pointer(blend)), uintptr(flags))
	return r != 0
}

func ClipCursor(r *RECT) { pClipCursor.Call(uintptr(unsafe.Pointer(r))) }

func OpenClipboard(hwnd uintptr) bool {
	r, _, _ := pOpenClipboard.Call(hwnd)
	return r != 0
}
func EmptyClipboard() bool {
	r, _, _ := pEmptyClipboard.Call()
	return r != 0
}
func SetClipboardData(format uint32, h uintptr) uintptr {
	r, _, _ := pSetClipboardData.Call(uintptr(format), h)
	return r
}
func GetClipboardData(format uint32) uintptr {
	r, _, _ := pGetClipboardData.Call(uintptr(format))
	return r
}
func CloseClipboard() { pCloseClipboard.Call() }
func IsClipboardFormatAvailable(format uint32) bool {
	r, _, _ := pIsClipboardFormatAvailable.Call(uintptr(format))
	return r != 0
}
func RegisterClipboardFormat(name string) uint32 {
	r, _, _ := pRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(UTF16(name))))
	return uint32(r)
}
func ClipboardSequence() uint32 {
	r, _, _ := pGetClipboardSequenceNumber.Call()
	return uint32(r)
}

func CreatePopupMenu() uintptr {
	r, _, _ := pCreatePopupMenu.Call()
	return r
}
func AppendMenu(menu uintptr, flags uint32, id uintptr, text string) {
	pAppendMenuW.Call(menu, uintptr(flags), id, uintptr(unsafe.Pointer(UTF16(text))))
}
func DestroyMenu(menu uintptr) { pDestroyMenu.Call(menu) }
func TrackPopupMenu(menu uintptr, flags uint32, x, y int32, hwnd uintptr) int32 {
	r, _, _ := pTrackPopupMenu.Call(menu, uintptr(flags), uintptr(x), uintptr(y), 0, hwnd, 0)
	return int32(r)
}

func CreateIconIndirect(ii *ICONINFO) uintptr {
	r, _, _ := pCreateIconIndirect.Call(uintptr(unsafe.Pointer(ii)))
	return r
}
func DestroyIcon(h uintptr) { pDestroyIcon.Call(h) }

func GetWindowThreadProcessId(hwnd uintptr) uint32 {
	var pid uint32
	r, _, _ := pGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return uint32(r)
}
func GetCurrentThreadId() uint32 {
	r, _, _ := pGetCurrentThreadId.Call()
	return uint32(r)
}

func GetIconInfo(h uintptr, ii *ICONINFO) bool {
	r, _, _ := pGetIconInfo.Call(h, uintptr(unsafe.Pointer(ii)))
	return r != 0
}

func DrawIconEx(dc uintptr, x, y int32, icon uintptr, w, h int32, frame uint32, flicker uintptr) bool {
	r, _, _ := pDrawIconEx.Call(dc, uintptr(x), uintptr(y), icon, uintptr(w), uintptr(h), uintptr(frame), flicker, uintptr(3))
	return r != 0
}

func SetWindowText(hwnd uintptr, s string) {
	pSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(UTF16(s))))
}

// SetWindowIcon assigns the small (0) and big (1) icons shown in the title bar
// and Alt+Tab / task switcher.
func SetWindowIcon(hwnd, big, small uintptr) {
	if small != 0 {
		SendMessage(hwnd, WM_SETICON, 0, small)
	}
	if big != 0 {
		SendMessage(hwnd, WM_SETICON, 1, big)
	}
}

func ShowCursor(b bool) int32 {
	r, _, _ := pShowCursor.Call(boolArg(b))
	return int32(r)
}

func GetTickCount64() uint64 {
	r, _, _ := pGetTickCount64.Call()
	return uint64(r)
}

func CallWindowProc(oldProc, hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	r, _, _ := pCallWindowProcW.Call(oldProc, hwnd, uintptr(msg), wp, lp)
	return r
}

func SetWindowFont(hwnd, font uintptr) {
	SendMessage(hwnd, WM_SETFONT, font, 1)
}

func GetWindowText(hwnd uintptr) string {
	buf := make([]uint16, 4096)
	n, _, _ := pGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func WindowFromPoint(x, y int32) uintptr {
	r, _, _ := pWindowFromPoint.Call(uintptr(x), uintptr(y))
	return r
}

func GetAncestor(hwnd uintptr, flags uint32) uintptr {
	r, _, _ := pGetAncestor.Call(hwnd, uintptr(flags))
	return r
}

func DwmGetWindowAttribute(hwnd uintptr, attr uint32, data unsafe.Pointer, size uint32) int32 {
	r, _, _ := pDwmGetWindowAttribute.Call(hwnd, uintptr(attr), uintptr(data), uintptr(size))
	return int32(r)
}

func IsWindow(hwnd uintptr) bool {
	r, _, _ := pIsWindow.Call(hwnd)
	return r != 0
}

func IsWindowVisible(hwnd uintptr) bool {
	r, _, _ := pIsWindowVisible.Call(hwnd)
	return r != 0
}

// GetDpiForWindow returns the DPI of the monitor that hosts hwnd.
func GetDpiForWindow(hwnd uintptr) uint32 {
	r, _, _ := pGetDpiForWindow.Call(hwnd)
	if r == 0 {
		return 96
	}
	return uint32(r)
}

type MONITORINFO struct {
	CbSize    uint32
	RcMonitor RECT
	RcWork    RECT
	DwFlags   uint32
}

// EnumDisplayMonitors walks the monitors. fn must come from syscall.NewCallback.
func EnumDisplayMonitors(hdc uintptr, clip *RECT, fn, data uintptr) bool {
	r, _, _ := pEnumDisplayMonitors.Call(hdc, uintptr(unsafe.Pointer(clip)), fn, data)
	return r != 0
}

func GetMonitorInfo(hMon uintptr, mi *MONITORINFO) bool {
	mi.CbSize = uint32(unsafe.Sizeof(*mi))
	r, _, _ := pGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(mi)))
	return r != 0
}

// GetDpiForMonitor returns the effective DPI of a monitor (shcore.dll).
func GetDpiForMonitor(hMon uintptr) (uint32, uint32, bool) {
	if err := pGetDpiForMonitor.Find(); err != nil {
		return 96, 96, false
	}
	var x, y uint32
	hr, _, _ := pGetDpiForMonitor.Call(hMon, 0 /*MDT_EFFECTIVE_DPI*/, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)))
	return x, y, hr == 0
}

// GetThreadDpiAwarenessContext exposes the current awareness for diagnostics.
func GetThreadDpiAwarenessContext() uintptr {
	r, _, _ := pGetThreadDpiAwarenessContext.Call()
	return r
}

func AreDpiAwarenessContextsEqual(a, b uintptr) bool {
	r, _, _ := pAreDpiAwarenessContextsEqual.Call(a, b)
	return r != 0
}

func MonitorFromPoint(x, y int32) uintptr {
	r, _, _ := pMonitorFromPoint.Call(uintptr(uint32(x))|uintptr(uint32(y))<<32, 2 /*MONITOR_DEFAULTTONEAREST*/)
	return r
}

// WorkArea returns the primary monitor's working area (taskbar excluded).
func WorkArea() RECT {
	var r RECT
	pSystemParametersInfoW.Call(uintptr(0x0030), 0, uintptr(unsafe.Pointer(&r)), 0)
	if r.Right <= r.Left || r.Bottom <= r.Top {
		return RECT{0, 0, GetSystemMetrics(SM_CXSCREEN), GetSystemMetrics(SM_CYSCREEN)}
	}
	return r
}

func Sleep(ms uint32) { pSleep.Call(uintptr(ms)) }

func GetModuleHandle() uintptr {
	r, _, _ := pGetModuleHandleW.Call(0)
	return r
}

// SetConsoleOutputCP switches console output to UTF-8 so Chinese text from
// --help / --selftest renders correctly.
func SetConsoleOutputCP(cp uint32) {
	if err := pSetConsoleOutputCP.Find(); err == nil {
		pSetConsoleOutputCP.Call(uintptr(cp))
	}
}

func ShellExecute(hwnd uintptr, op, file, params, dir string, show int32) bool {
	r, _, _ := pShellExecuteW.Call(hwnd, uintptr(unsafe.Pointer(UTF16(op))), uintptr(unsafe.Pointer(UTF16(file))),
		uintptr(unsafe.Pointer(UTF16(params))), uintptr(unsafe.Pointer(UTF16(dir))), uintptr(show))
	return r > 32
}

// ---- gdi32 wrappers --------------------------------------------------------

func CreateCompatibleDC(dc uintptr) uintptr {
	r, _, _ := pCreateCompatibleDC.Call(dc)
	return r
}
func CreateCompatibleBitmap(dc uintptr, w, h int32) uintptr {
	r, _, _ := pCreateCompatibleBitmap.Call(dc, uintptr(w), uintptr(h))
	return r
}
func CreateDIBSection(dc uintptr, bmi *BITMAPINFO, usage uint32, bits **byte, section uintptr, offset uint32) uintptr {
	r, _, _ := pCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(bmi)), uintptr(usage), uintptr(unsafe.Pointer(bits)), section, uintptr(offset))
	return r
}
func SelectObject(dc, obj uintptr) uintptr {
	r, _, _ := pSelectObject.Call(dc, obj)
	return r
}
func DeleteObject(obj uintptr) bool {
	r, _, _ := pDeleteObject.Call(obj)
	return r != 0
}
func DeleteDC(dc uintptr) bool {
	r, _, _ := pDeleteDC.Call(dc)
	return r != 0
}
func BitBlt(dst uintptr, x, y, w, h int32, src uintptr, sx, sy int32, rop uint32) bool {
	r, _, _ := pBitBlt.Call(dst, uintptr(x), uintptr(y), uintptr(w), uintptr(h), src, uintptr(sx), uintptr(sy), uintptr(rop))
	return r != 0
}
func StretchBlt(dst uintptr, x, y, w, h int32, src uintptr, sx, sy, sw, sh int32, rop uint32) bool {
	r, _, _ := pStretchBlt.Call(dst, uintptr(x), uintptr(y), uintptr(w), uintptr(h), src,
		uintptr(sx), uintptr(sy), uintptr(sw), uintptr(sh), uintptr(rop))
	return r != 0
}
func SetStretchBltMode(dc uintptr, mode int32) { pSetStretchBltMode.Call(dc, uintptr(mode)) }
func PatBlt(dc uintptr, x, y, w, h int32, rop uint32) bool {
	r, _, _ := pPatBlt.Call(dc, uintptr(x), uintptr(y), uintptr(w), uintptr(h), uintptr(rop))
	return r != 0
}

func CreateSolidBrush(color uint32) uintptr {
	r, _, _ := pCreateSolidBrush.Call(uintptr(color))
	return r
}
func CreatePen(style, width int32, color uint32) uintptr {
	r, _, _ := pCreatePen.Call(uintptr(style), uintptr(width), uintptr(color))
	return r
}
func ExtCreatePen(style uint32, width uint32, brush *LOGBRUSH, count uint32, styles *uint32) uintptr {
	r, _, _ := pExtCreatePen.Call(uintptr(style), uintptr(width), uintptr(unsafe.Pointer(brush)), uintptr(count), uintptr(unsafe.Pointer(styles)))
	return r
}
func CreateFont(height, width, weight int32, italic, underline, strike uint32, charset, outPrecision, clipPrecision, quality, pitch uint32, face string) uintptr {
	r, _, _ := pCreateFontW.Call(uintptr(height), uintptr(width), 0, 0, uintptr(weight), uintptr(italic), uintptr(underline), uintptr(strike),
		uintptr(charset), uintptr(outPrecision), uintptr(clipPrecision), uintptr(quality), uintptr(pitch), uintptr(unsafe.Pointer(UTF16(face))))
	return r
}
func SetBkMode(dc uintptr, mode int32) { pSetBkMode.Call(dc, uintptr(mode)) }
func SetTextColor(dc uintptr, color uint32) uint32 {
	r, _, _ := pSetTextColor.Call(dc, uintptr(color))
	return uint32(r)
}
func SetBkColor(dc uintptr, color uint32) uint32 {
	r, _, _ := pSetBkColor.Call(dc, uintptr(color))
	return uint32(r)
}
func DrawText(dc uintptr, text string, r *RECT, format uint32) int32 {
	u := UTF16Slice(text)
	if len(u) == 0 {
		return 0
	}
	res, _, _ := pDrawTextW.Call(dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(r)), uintptr(format))
	return int32(res)
}
func TextOut(dc uintptr, x, y int32, text string) bool {
	u := UTF16Slice(text)
	if len(u) == 0 {
		return false
	}
	r, _, _ := pTextOutW.Call(dc, uintptr(x), uintptr(y), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1))
	return r != 0
}
func Rectangle(dc uintptr, l, t, r, b int32) bool {
	res, _, _ := pRectangle.Call(dc, uintptr(l), uintptr(t), uintptr(r), uintptr(b))
	return res != 0
}
func RoundRect(dc uintptr, l, t, r, b, ew, eh int32) bool {
	res, _, _ := pRoundRect.Call(dc, uintptr(l), uintptr(t), uintptr(r), uintptr(b), uintptr(ew), uintptr(eh))
	return res != 0
}
func Ellipse(dc uintptr, l, t, r, b int32) bool {
	res, _, _ := pEllipse.Call(dc, uintptr(l), uintptr(t), uintptr(r), uintptr(b))
	return res != 0
}
func MoveToEx(dc uintptr, x, y int32) { pMoveToEx.Call(dc, uintptr(x), uintptr(y), 0) }
func LineTo(dc uintptr, x, y int32) bool {
	res, _, _ := pLineTo.Call(dc, uintptr(x), uintptr(y))
	return res != 0
}
func Polyline(dc uintptr, pts []POINT) bool {
	if len(pts) < 2 {
		return false
	}
	res, _, _ := pPolyline.Call(dc, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	return res != 0
}
func Polygon(dc uintptr, pts []POINT) bool {
	if len(pts) < 2 {
		return false
	}
	res, _, _ := pPolygon.Call(dc, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	return res != 0
}
func CreateRectRgn(l, t, r, b int32) uintptr {
	res, _, _ := pCreateRectRgn.Call(uintptr(l), uintptr(t), uintptr(r), uintptr(b))
	return res
}
func CreateRoundRectRgn(l, t, r, b, ew, eh int32) uintptr {
	res, _, _ := pCreateRoundRectRgn.Call(uintptr(l), uintptr(t), uintptr(r), uintptr(b), uintptr(ew), uintptr(eh))
	return res
}
func CreateBitmap(w, h int32, planes, bits uint32, data uintptr) uintptr {
	res, _, _ := pCreateBitmap.Call(uintptr(w), uintptr(h), uintptr(planes), uintptr(bits), data)
	return res
}
func SetWindowRgn(hwnd, rgn uintptr, redraw bool) int32 {
	res, _, _ := pSetWindowRgn.Call(hwnd, rgn, boolArg(redraw))
	return int32(res)
}
func CombineRgn(dst, src1, src2 uintptr, mode int32) int32 {
	res, _, _ := pCombineRgn.Call(dst, src1, src2, uintptr(mode))
	return int32(res)
}
func SelectClipRgn(dc, rgn uintptr) int32 {
	res, _, _ := pSelectClipRgn.Call(dc, rgn)
	return int32(res)
}
func SetViewportOrgEx(dc uintptr, x, y int32) {
	pSetViewportOrgEx.Call(dc, uintptr(x), uintptr(y), 0)
}
func OffsetViewportOrgEx(dc uintptr, x, y int32, old *POINT) {
	pOffsetViewportOrgEx.Call(dc, uintptr(x), uintptr(y), uintptr(unsafe.Pointer(old)))
}
func GetStockObject(i int32) uintptr {
	r, _, _ := pGetStockObject.Call(uintptr(i))
	return r
}
func GetTextExtentPoint32(dc uintptr, s string) (int32, int32) {
	u := UTF16Slice(s)
	if len(u) == 0 {
		return 0, 0
	}
	var sz SIZE
	pGetTextExtentPoint32W.Call(dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&sz)))
	return sz.Cx, sz.Cy
}
func FillRect(dc uintptr, r *RECT, brush uintptr) {
	pFillRect.Call(dc, uintptr(unsafe.Pointer(r)), brush)
}
func FrameRect(dc uintptr, r *RECT, brush uintptr) {
	pFrameRect.Call(dc, uintptr(unsafe.Pointer(r)), brush)
}

func AlphaBlend(dst uintptr, x, y, w, h int32, src uintptr, sx, sy, sw, sh int32, alpha byte) bool {
	// BLENDFUNCTION is passed by value, packed into a single DWORD:
	// BlendOp | BlendFlags<<8 | SourceConstantAlpha<<16 | AlphaFormat<<24
	bf := uintptr(uint32(AC_SRC_OVER) | uint32(alpha)<<16)
	r, _, _ := pAlphaBlend.Call(dst, uintptr(x), uintptr(y), uintptr(w), uintptr(h), src,
		uintptr(sx), uintptr(sy), uintptr(sw), uintptr(sh), bf)
	return r != 0
}

func GdiFlush() { pGdiFlush.Call() }

// ---- kernel32 wrappers -----------------------------------------------------

func GlobalAlloc(flags uint32, size int) uintptr {
	r, _, _ := pGlobalAlloc.Call(uintptr(flags), uintptr(size))
	return r
}
func GlobalLock(h uintptr) uintptr {
	r, _, _ := pGlobalLock.Call(h)
	return r
}
func GlobalUnlock(h uintptr) { pGlobalUnlock.Call(h) }
func GlobalFree(h uintptr)   { pGlobalFree.Call(h) }

func GlobalSize(h uintptr) int {
	r, _, _ := pGlobalSize.Call(h)
	return int(r)
}

func CreateMutex(name string) uintptr {
	r, _, _ := pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(UTF16(name))))
	return r
}

func CreateDirectory(path string) bool {
	r, _, _ := pCreateDirectoryW.Call(uintptr(unsafe.Pointer(UTF16(path))), 0)
	return r != 0
}

func GetModuleFileName() string {
	buf := make([]uint16, 512)
	pGetModuleFileNameW.Call(0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf)
}

// ---- shell wrappers --------------------------------------------------------

func ShellNotifyIcon(add bool, data *NOTIFYICONDATA) bool {
	msg := uintptr(NIM_MODIFY)
	if add {
		msg = NIM_ADD
	}
	r, _, _ := pShellNotifyIconW.Call(msg, uintptr(unsafe.Pointer(data)))
	return r != 0
}
func ShellNotifyIconDelete(data *NOTIFYICONDATA) bool {
	r, _, _ := pShellNotifyIconW.Call(NIM_DELETE, uintptr(unsafe.Pointer(data)))
	return r != 0
}
func ShellNotifyIconModify(data *NOTIFYICONDATA) bool {
	r, _, _ := pShellNotifyIconW.Call(uintptr(NIM_MODIFY), uintptr(unsafe.Pointer(data)))
	return r != 0
}

// ---- misc ------------------------------------------------------------------

func boolArg(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

// GetLastError returns the calling thread's last error code.
func GetLastError() uint32 {
	r, _, _ := pGetLastError.Call()
	return uint32(r)
}

// CString converts a NUL-terminated UTF-16 buffer to a Go string.
func CString(p []uint16) string { return syscall.UTF16ToString(p) }
