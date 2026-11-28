package win32

import (
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	modUser32   = syscall.NewLazyDLL("user32.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")
	modGdi32    = syscall.NewLazyDLL("gdi32.dll")
	modDwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	procDwmGetWindowAttribute = modDwmapi.NewProc("DwmGetWindowAttribute")

	procSetProcessDpiAwarenessContext = modUser32.NewProc("SetProcessDpiAwarenessContext")
	procRegisterClassExW              = modUser32.NewProc("RegisterClassExW")
	procUnregisterClassW              = modUser32.NewProc("UnregisterClassW")
	procCreateWindowExW               = modUser32.NewProc("CreateWindowExW")
	procDestroyWindow                 = modUser32.NewProc("DestroyWindow")
	procShowWindow                    = modUser32.NewProc("ShowWindow")
	procSetWindowPos                  = modUser32.NewProc("SetWindowPos")
	procGetWindowRect                 = modUser32.NewProc("GetWindowRect")
	procIsWindow                      = modUser32.NewProc("IsWindow")
	procIsWindowVisible               = modUser32.NewProc("IsWindowVisible")
	procGetClassNameW                 = modUser32.NewProc("GetClassNameW")
	procGetWindowThreadProcessId      = modUser32.NewProc("GetWindowThreadProcessId")
	procEnumWindows                   = modUser32.NewProc("EnumWindows")
	procFindWindowExW                 = modUser32.NewProc("FindWindowExW")
	procGetCursorPos                  = modUser32.NewProc("GetCursorPos")
	procWindowFromPoint               = modUser32.NewProc("WindowFromPoint")
	procGetAncestor                   = modUser32.NewProc("GetAncestor")
	procMonitorFromPoint              = modUser32.NewProc("MonitorFromPoint")
	procMonitorFromWindow             = modUser32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW               = modUser32.NewProc("GetMonitorInfoW")
	procGetDpiForWindow               = modUser32.NewProc("GetDpiForWindow")
	procGetDpiForSystem               = modUser32.NewProc("GetDpiForSystem")
	procSetTimer                      = modUser32.NewProc("SetTimer")
	procKillTimer                     = modUser32.NewProc("KillTimer")
	procGetMessageW                   = modUser32.NewProc("GetMessageW")
	procTranslateMessage              = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW              = modUser32.NewProc("DispatchMessageW")
	procPostMessageW                  = modUser32.NewProc("PostMessageW")
	procPostQuitMessage               = modUser32.NewProc("PostQuitMessage")
	procDefWindowProcW                = modUser32.NewProc("DefWindowProcW")
	procGetWindowLongPtrW             = modUser32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW             = modUser32.NewProc("SetWindowLongPtrW")
	procRegisterWindowMessageW        = modUser32.NewProc("RegisterWindowMessageW")
	procLoadIconW                     = modUser32.NewProc("LoadIconW")
	procLoadCursorW                   = modUser32.NewProc("LoadCursorW")
	procSetCursor                     = modUser32.NewProc("SetCursor")
	procCreatePopupMenu               = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW                   = modUser32.NewProc("AppendMenuW")
	procTrackPopupMenu                = modUser32.NewProc("TrackPopupMenu")
	procDestroyMenu                   = modUser32.NewProc("DestroyMenu")
	procGetForegroundWindow           = modUser32.NewProc("GetForegroundWindow")
	procSetForegroundWindow           = modUser32.NewProc("SetForegroundWindow")
	procSetWindowsHookExW             = modUser32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx           = modUser32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx                = modUser32.NewProc("CallNextHookEx")
	procGetAsyncKeyState              = modUser32.NewProc("GetAsyncKeyState")
	procScreenToClient                = modUser32.NewProc("ScreenToClient")
	procTrackMouseEvent               = modUser32.NewProc("TrackMouseEvent")
	procSetCapture                    = modUser32.NewProc("SetCapture")
	procReleaseCapture                = modUser32.NewProc("ReleaseCapture")
	procRegisterHotKey                = modUser32.NewProc("RegisterHotKey")
	procUnregisterHotKey              = modUser32.NewProc("UnregisterHotKey")
	procValidateRect                  = modUser32.NewProc("ValidateRect")
	procMessageBoxW                   = modUser32.NewProc("MessageBoxW")
	procOpenClipboard                 = modUser32.NewProc("OpenClipboard")
	procEmptyClipboard                = modUser32.NewProc("EmptyClipboard")
	procSetClipboardData              = modUser32.NewProc("SetClipboardData")
	procCloseClipboard                = modUser32.NewProc("CloseClipboard")
	procUpdateLayeredWindow           = modUser32.NewProc("UpdateLayeredWindow")
	procGetDC                         = modUser32.NewProc("GetDC")
	procReleaseDC                     = modUser32.NewProc("ReleaseDC")
	procDrawTextW                     = modUser32.NewProc("DrawTextW")

	procCreateMutexW            = modKernel32.NewProc("CreateMutexW")
	procGetModuleHandleW        = modKernel32.NewProc("GetModuleHandleW")
	procGetModuleFileNameW      = modKernel32.NewProc("GetModuleFileNameW")
	procGetCurrentProcessId     = modKernel32.NewProc("GetCurrentProcessId")
	procGetTickCount64          = modKernel32.NewProc("GetTickCount64")
	procGetLocalTime            = modKernel32.NewProc("GetLocalTime")
	procGlobalAlloc             = modKernel32.NewProc("GlobalAlloc")
	procGlobalLock              = modKernel32.NewProc("GlobalLock")
	procGlobalUnlock            = modKernel32.NewProc("GlobalUnlock")
	procGlobalFree              = modKernel32.NewProc("GlobalFree")
	procMulDiv                  = modKernel32.NewProc("MulDiv")
	procFreeConsole             = modKernel32.NewProc("FreeConsole")
	procFindResourceW           = modKernel32.NewProc("FindResourceW")
	procLoadResource            = modKernel32.NewProc("LoadResource")
	procLockResource            = modKernel32.NewProc("LockResource")
	procSizeofResource          = modKernel32.NewProc("SizeofResource")
	procCreateProcessW          = modKernel32.NewProc("CreateProcessW")
	procWaitForSingleObject     = modKernel32.NewProc("WaitForSingleObject")
	procCloseHandle             = modKernel32.NewProc("CloseHandle")
	procCopyFileW               = modKernel32.NewProc("CopyFileW")

	procCreateCompatibleDC      = modGdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection        = modGdi32.NewProc("CreateDIBSection")
	procSelectObject            = modGdi32.NewProc("SelectObject")
	procDeleteObject            = modGdi32.NewProc("DeleteObject")
	procDeleteDC                = modGdi32.NewProc("DeleteDC")
	procCreateFontW             = modGdi32.NewProc("CreateFontW")
	procAddFontMemResourceEx    = modGdi32.NewProc("AddFontMemResourceEx")
	procRemoveFontMemResourceEx = modGdi32.NewProc("RemoveFontMemResourceEx")
)

const (
	DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4

	CS_VREDRAW = 0x0001
	CS_HREDRAW = 0x0002

	WS_POPUP = 0x80000000

	WS_EX_TOPMOST             = 0x00000008
	WS_EX_TRANSPARENT         = 0x00000020
	WS_EX_TOOLWINDOW          = 0x00000080
	WS_EX_LAYERED             = 0x00080000
	WS_EX_NOACTIVATE          = 0x08000000
	WS_EX_NOREDIRECTIONBITMAP = 0x00200000

	SW_HIDE           = 0
	SW_SHOWNORMAL     = 1
	SW_SHOWNOACTIVATE = 4
	SW_SHOW           = 5

	HWND_TOPMOST = ^uintptr(0) // (HWND)-1

	SWP_NOSIZE       = 0x0001
	SWP_NOMOVE       = 0x0002
	SWP_NOACTIVATE   = 0x0010
	SWP_NOOWNERZORDER = 0x0200

	GWL_EXSTYLE     = -20
	GWLP_HWNDPARENT = -8
	GWLP_USERDATA   = -21

	WM_NULL             = 0x0000
	WM_DESTROY          = 0x0002
	WM_ACTIVATE         = 0x0006
	WM_PAINT            = 0x000F
	WM_CLOSE                       = 0x0010
	WM_QUERYENDSESSION             = 0x0011
	WM_ERASEBKGND                  = 0x0014
	WM_DWMCOLORIZATIONCOLORCHANGED = 0x0320
	WM_ENDSESSION       = 0x0016
	WM_SETTINGCHANGE    = 0x001A
	WM_HOTKEY           = 0x0312
	WM_TIMECHANGE       = 0x001E

	MOD_ALT      = 0x0001
	MOD_CONTROL  = 0x0002
	MOD_SHIFT    = 0x0004
	MOD_WIN      = 0x0008
	MOD_NOREPEAT = 0x4000

	VK_CONTROL = 0x11
	WM_SETCURSOR        = 0x0020
	WM_MOUSEACTIVATE    = 0x0021
	WM_CONTEXTMENU      = 0x007B
	WM_DISPLAYCHANGE    = 0x007E
	WM_NCCREATE         = 0x0081
	WM_NCHITTEST        = 0x0084
	WM_KEYDOWN          = 0x0100
	WM_COMMAND          = 0x0111
	WM_TIMER            = 0x0113
	WM_MOUSEMOVE        = 0x0200
	WM_LBUTTONDOWN      = 0x0201
	WM_LBUTTONUP        = 0x0202
	WM_RBUTTONDOWN      = 0x0204
	WM_RBUTTONUP        = 0x0205
	WM_MBUTTONDOWN      = 0x0207
	WM_MBUTTONUP        = 0x0208
	WM_XBUTTONDOWN      = 0x020B
	WM_POWERBROADCAST   = 0x0218
	WM_MOUSELEAVE       = 0x02A3
	WM_MOUSEWHEEL       = 0x020A
	WM_CAPTURECHANGED   = 0x0215
	WM_DPICHANGED       = 0x02E0
	WM_APP              = 0x8000

	PBT_APMSUSPEND = 0x0004

	WA_INACTIVE = 0

	HTTRANSPARENT = ^uintptr(0) // -1
	HTCLIENT      = 1

	MA_ACTIVATE   = 1
	MA_NOACTIVATE = 3

	TME_LEAVE = 0x00000002

	VK_LBUTTON = 0x01
	VK_RBUTTON = 0x02
	VK_MBUTTON = 0x04
	VK_SHIFT   = 0x10
	VK_MENU    = 0x12
	VK_ESCAPE  = 0x1B
	VK_LWIN    = 0x5B
	VK_RWIN    = 0x5C

	WM_SYSKEYDOWN = 0x0104

	WH_KEYBOARD_LL = 13
	WH_MOUSE_LL    = 14
	HC_ACTION      = 0

	GA_ROOT = 2

	MONITOR_DEFAULTTOPRIMARY = 1
	MONITOR_DEFAULTTONEAREST = 2

	IDC_ARROW       = 32512
	IDC_HAND        = 32649
	IDI_APPLICATION = 32512

	MF_STRING    = 0x00000000
	MF_UNCHECKED = 0x00000000
	MF_CHECKED   = 0x00000008
	MF_POPUP     = 0x00000010
	MF_SEPARATOR = 0x00000800

	TPM_RIGHTBUTTON = 0x0002
	TPM_NONOTIFY    = 0x0080
	TPM_RETURNCMD   = 0x0100

	MB_OK        = 0x00000000
	MB_ICONERROR = 0x00000010

	GMEM_MOVEABLE  = 0x0002
	CF_DIB         = 8
	CF_UNICODETEXT = 13

	RT_RCDATA = 10

	ERROR_ALREADY_EXISTS       = 183
	ERROR_CLASS_ALREADY_EXISTS = 1410

	BI_RGB         = 0
	DIB_RGB_COLORS = 0
	AC_SRC_OVER    = 0x00
	AC_SRC_ALPHA   = 0x01
	ULW_ALPHA      = 0x00000002

	FW_NORMAL         = 400
	DEFAULT_CHARSET   = 1
	OUT_DEFAULT_PRECIS = 0
	CLIP_DEFAULT_PRECIS = 0
	CLEARTYPE_QUALITY = 5
	DEFAULT_PITCH     = 0
	FF_DONTCARE       = 0

	DT_LEFT      = 0x00000000
	DT_WORDBREAK = 0x00000010
	DT_CALCRECT  = 0x00000400
	DT_NOPREFIX  = 0x00000800

	STARTF_USESHOWWINDOW = 0x00000001
	CREATE_NO_WINDOW     = 0x08000000
)

type RECT struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type POINT struct {
	X int32
	Y int32
}

type SIZE struct {
	CX int32
	CY int32
}

type MSG struct {
	Hwnd     uintptr
	Message  uint32
	_        uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       POINT
	LPrivate uint32
}

type WNDCLASSEXW struct {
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

type CREATESTRUCTW struct {
	LpCreateParams uintptr
	HInstance      uintptr
	HMenu          uintptr
	HwndParent     uintptr
	Cy             int32
	Cx             int32
	Y              int32
	X              int32
	Style          int32
	_              int32
	LpszName       *uint16
	LpszClass      *uint16
	DwExStyle      uint32
}

type MONITORINFO struct {
	CbSize    uint32
	RcMonitor RECT
	RcWork    RECT
	DwFlags   uint32
}

type TRACKMOUSEEVENT struct {
	CbSize      uint32
	DwFlags     uint32
	HwndTrack   uintptr
	DwHoverTime uint32
	_           uint32
}

type KBDLLHOOKSTRUCT struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type MSLLHOOKSTRUCT struct {
	Pt          POINT
	MouseData   uint32
	Flags       uint32
	Time        uint32
	_           uint32
	DwExtraInfo uintptr
}

type SYSTEMTIME struct {
	Year         uint16
	Month        uint16
	DayOfWeek    uint16
	Day          uint16
	Hour         uint16
	Minute       uint16
	Second       uint16
	Milliseconds uint16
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

type BITMAPINFO struct {
	BmiHeader BITMAPINFOHEADER
	BmiColors [1]uint32
}

type BLENDFUNCTION struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

func UTF16Ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func UTF16Slice(s string) []uint16 {
	return utf16.Encode([]rune(s))
}

func LOWORD(v uintptr) uint16 {
	return uint16(v & 0xFFFF)
}

func GET_X_LPARAM(lParam uintptr) int32 {
	return int32(int16(lParam & 0xFFFF))
}

func GET_Y_LPARAM(lParam uintptr) int32 {
	return int32(int16((lParam >> 16) & 0xFFFF))
}

func GET_WHEEL_DELTA_WPARAM(wParam uintptr) int16 {
	return int16((wParam >> 16) & 0xFFFF)
}

func PackPoint(pt POINT) uintptr {
	return uintptr(uint32(pt.X)) | (uintptr(uint32(pt.Y)) << 32)
}

func PtInRect(r RECT, pt POINT) bool {
	return pt.X >= r.Left && pt.X < r.Right && pt.Y >= r.Top && pt.Y < r.Bottom
}

func InflateRect(r *RECT, dx, dy int32) {
	r.Left -= dx
	r.Top -= dy
	r.Right += dx
	r.Bottom += dy
}

func IntersectRect(dst *RECT, a, b RECT) bool {
	left := a.Left
	if b.Left > left {
		left = b.Left
	}
	top := a.Top
	if b.Top > top {
		top = b.Top
	}
	right := a.Right
	if b.Right < right {
		right = b.Right
	}
	bottom := a.Bottom
	if b.Bottom < bottom {
		bottom = b.Bottom
	}
	if left < right && top < bottom {
		if dst != nil {
			*dst = RECT{Left: left, Top: top, Right: right, Bottom: bottom}
		}
		return true
	}
	if dst != nil {
		*dst = RECT{}
	}
	return false
}

func SetProcessDpiAwarenessContext(ctx uintptr) bool {
	if procSetProcessDpiAwarenessContext.Find() != nil {
		return false
	}
	r, _, _ := procSetProcessDpiAwarenessContext.Call(ctx)
	return r != 0
}

func GetModuleHandle() uintptr {
	r, _, _ := procGetModuleHandleW.Call(0)
	return r
}

func GetModuleFileName() string {
	buf := make([]uint16, 1024)
	r, _, _ := procGetModuleFileNameW.Call(0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 || int(r) >= len(buf) {
		return ""
	}
	return syscall.UTF16ToString(buf[:r])
}

func GetCurrentProcessId() uint32 {
	r, _, _ := procGetCurrentProcessId.Call()
	return uint32(r)
}

func GetTickCount64() uint64 {
	r, _, _ := procGetTickCount64.Call()
	return uint64(r)
}

func GetLocalTime() SYSTEMTIME {
	var st SYSTEMTIME
	procGetLocalTime.Call(uintptr(unsafe.Pointer(&st)))
	return st
}

func CreateMutex(name string, initialOwner bool) (uintptr, syscall.Errno) {
	owner := uintptr(0)
	if initialOwner {
		owner = 1
	}
	r, _, err := procCreateMutexW.Call(0, owner, uintptr(unsafe.Pointer(UTF16Ptr(name))))
	var errno syscall.Errno
	if e, ok := err.(syscall.Errno); ok {
		errno = e
	}
	return r, errno
}

func CloseHandle(h uintptr) {
	if h != 0 {
		procCloseHandle.Call(h)
	}
}

func RegisterClassEx(wc *WNDCLASSEXW) (uint16, syscall.Errno) {
	r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(wc)))
	var errno syscall.Errno
	if e, ok := err.(syscall.Errno); ok {
		errno = e
	}
	return uint16(r), errno
}

func UnregisterClass(className string, instance uintptr) bool {
	r, _, _ := procUnregisterClassW.Call(uintptr(unsafe.Pointer(UTF16Ptr(className))), instance)
	return r != 0
}

func CreateWindowEx(exStyle uint32, className, title string, style uint32, x, y, w, h int32, parent, menu, instance, param uintptr) uintptr {
	r, _, _ := procCreateWindowExW.Call(
		uintptr(exStyle),
		uintptr(unsafe.Pointer(UTF16Ptr(className))),
		uintptr(unsafe.Pointer(UTF16Ptr(title))),
		uintptr(style),
		uintptr(int64(x)),
		uintptr(int64(y)),
		uintptr(int64(w)),
		uintptr(int64(h)),
		parent,
		menu,
		instance,
		param,
	)
	return r
}

func DestroyWindow(hwnd uintptr) bool {
	r, _, _ := procDestroyWindow.Call(hwnd)
	return r != 0
}

func ShowWindow(hwnd uintptr, cmdShow int32) bool {
	r, _, _ := procShowWindow.Call(hwnd, uintptr(cmdShow))
	return r != 0
}

func SetWindowPos(hwnd, insertAfter uintptr, x, y, cx, cy int32, flags uint32) bool {
	r, _, _ := procSetWindowPos.Call(hwnd, insertAfter, uintptr(int64(x)), uintptr(int64(y)), uintptr(int64(cx)), uintptr(int64(cy)), uintptr(flags))
	return r != 0
}

func GetWindowRect(hwnd uintptr, rect *RECT) bool {
	r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(rect)))
	return r != 0
}

func IsWindow(hwnd uintptr) bool {
	r, _, _ := procIsWindow.Call(hwnd)
	return r != 0
}

func IsWindowVisible(hwnd uintptr) bool {
	r, _, _ := procIsWindowVisible.Call(hwnd)
	return r != 0
}

func DwmIsWindowCloaked(hwnd uintptr) bool {
	if procDwmGetWindowAttribute.Find() != nil {
		return false
	}
	var cloaked uint32
	const dwmwaCloaked = 14
	r, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaCloaked, uintptr(unsafe.Pointer(&cloaked)), 4)
	return int32(r) >= 0 && cloaked != 0
}

func GetClassName(hwnd uintptr) string {
	var buf [64]uint16
	r, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:r])
}

func GetWindowThreadProcessId(hwnd uintptr) uint32 {
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func EnumWindows(cb, lParam uintptr) bool {
	r, _, _ := procEnumWindows.Call(cb, lParam)
	return r != 0
}

func FindWindowEx(parent, childAfter uintptr, className string) uintptr {
	var clsPtr uintptr
	if className != "" {
		clsPtr = uintptr(unsafe.Pointer(UTF16Ptr(className)))
	}
	r, _, _ := procFindWindowExW.Call(parent, childAfter, clsPtr, 0)
	return r
}

func GetCursorPos(pt *POINT) bool {
	r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(pt)))
	return r != 0
}

func WindowFromPoint(pt POINT) uintptr {
	r, _, _ := procWindowFromPoint.Call(PackPoint(pt))
	return r
}

func GetAncestor(hwnd uintptr, flags uint32) uintptr {
	r, _, _ := procGetAncestor.Call(hwnd, uintptr(flags))
	return r
}

func MonitorFromPoint(pt POINT, flags uint32) uintptr {
	r, _, _ := procMonitorFromPoint.Call(PackPoint(pt), uintptr(flags))
	return r
}

func MonitorFromWindow(hwnd uintptr, flags uint32) uintptr {
	r, _, _ := procMonitorFromWindow.Call(hwnd, uintptr(flags))
	return r
}

func GetMonitorInfo(hMonitor uintptr, info *MONITORINFO) bool {
	info.CbSize = uint32(unsafe.Sizeof(*info))
	r, _, _ := procGetMonitorInfoW.Call(hMonitor, uintptr(unsafe.Pointer(info)))
	return r != 0
}

func GetDpiForWindow(hwnd uintptr) uint32 {
	if procGetDpiForWindow.Find() != nil {
		return 96
	}
	r, _, _ := procGetDpiForWindow.Call(hwnd)
	return uint32(r)
}

func GetDpiForSystem() uint32 {
	if procGetDpiForSystem.Find() != nil {
		return 96
	}
	r, _, _ := procGetDpiForSystem.Call()
	if r == 0 {
		return 96
	}
	return uint32(r)
}

func SetTimer(hwnd, id uintptr, elapseMs uint32) uintptr {
	r, _, _ := procSetTimer.Call(hwnd, id, uintptr(elapseMs), 0)
	return r
}

func KillTimer(hwnd, id uintptr) bool {
	r, _, _ := procKillTimer.Call(hwnd, id)
	return r != 0
}

func GetMessage(msg *MSG) int32 {
	r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(msg)), 0, 0, 0)
	return int32(r)
}

func TranslateMessage(msg *MSG) {
	procTranslateMessage.Call(uintptr(unsafe.Pointer(msg)))
}

func DispatchMessage(msg *MSG) {
	procDispatchMessageW.Call(uintptr(unsafe.Pointer(msg)))
}

func PostMessage(hwnd uintptr, msg uint32, wParam, lParam uintptr) bool {
	r, _, _ := procPostMessageW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r != 0
}

func PostQuitMessage(exitCode int32) {
	procPostQuitMessage.Call(uintptr(exitCode))
}

func DefWindowProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func GetWindowLongPtr(hwnd uintptr, index int32) uintptr {
	r, _, _ := procGetWindowLongPtrW.Call(hwnd, uintptr(int64(index)))
	return r
}

func SetWindowLongPtr(hwnd uintptr, index int32, value uintptr) uintptr {
	r, _, _ := procSetWindowLongPtrW.Call(hwnd, uintptr(int64(index)), value)
	return r
}

func RegisterWindowMessage(name string) uint32 {
	r, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(UTF16Ptr(name))))
	return uint32(r)
}

func LoadIcon(instance, iconID uintptr) uintptr {
	r, _, _ := procLoadIconW.Call(instance, iconID)
	return r
}

func LoadCursor(instance, cursorID uintptr) uintptr {
	r, _, _ := procLoadCursorW.Call(instance, cursorID)
	return r
}

func SetCursor(cursor uintptr) uintptr {
	r, _, _ := procSetCursor.Call(cursor)
	return r
}

func CreatePopupMenu() uintptr {
	r, _, _ := procCreatePopupMenu.Call()
	return r
}

func AppendMenu(menu uintptr, flags uint32, id uintptr, text string) bool {
	var ptr uintptr
	if flags&MF_SEPARATOR == 0 {
		ptr = uintptr(unsafe.Pointer(UTF16Ptr(text)))
	}
	r, _, _ := procAppendMenuW.Call(menu, uintptr(flags), id, ptr)
	return r != 0
}

func TrackPopupMenu(menu uintptr, flags uint32, x, y int32, hwnd uintptr) uint32 {
	r, _, _ := procTrackPopupMenu.Call(menu, uintptr(flags), uintptr(int64(x)), uintptr(int64(y)), 0, hwnd, 0)
	return uint32(r)
}

func DestroyMenu(menu uintptr) bool {
	r, _, _ := procDestroyMenu.Call(menu)
	return r != 0
}

func RegisterHotKey(hwnd uintptr, id int32, modifiers, vk uint32) bool {
	r, _, _ := procRegisterHotKey.Call(hwnd, uintptr(id), uintptr(modifiers), uintptr(vk))
	return r != 0
}

func UnregisterHotKey(hwnd uintptr, id int32) bool {
	r, _, _ := procUnregisterHotKey.Call(hwnd, uintptr(id))
	return r != 0
}

func GetForegroundWindow() uintptr {
	r, _, _ := procGetForegroundWindow.Call()
	return r
}

func SetForegroundWindow(hwnd uintptr) bool {
	r, _, _ := procSetForegroundWindow.Call(hwnd)
	return r != 0
}

func SetWindowsHookEx(hookID int32, proc, instance uintptr, threadID uint32) uintptr {
	r, _, _ := procSetWindowsHookExW.Call(uintptr(hookID), proc, instance, uintptr(threadID))
	return r
}

func UnhookWindowsHookEx(hook uintptr) bool {
	r, _, _ := procUnhookWindowsHookEx.Call(hook)
	return r != 0
}

func CallNextHookEx(hook uintptr, code int32, wParam, lParam uintptr) uintptr {
	r, _, _ := procCallNextHookEx.Call(hook, uintptr(int64(code)), wParam, lParam)
	return r
}

func GetAsyncKeyState(vKey int32) int16 {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vKey))
	return int16(r)
}

func ScreenToClient(hwnd uintptr, pt *POINT) bool {
	r, _, _ := procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(pt)))
	return r != 0
}

func TrackMouseEvent(tme *TRACKMOUSEEVENT) bool {
	tme.CbSize = uint32(unsafe.Sizeof(*tme))
	r, _, _ := procTrackMouseEvent.Call(uintptr(unsafe.Pointer(tme)))
	return r != 0
}

func SetCapture(hwnd uintptr) uintptr {
	r, _, _ := procSetCapture.Call(hwnd)
	return r
}

func ReleaseCapture() bool {
	r, _, _ := procReleaseCapture.Call()
	return r != 0
}

func ValidateRect(hwnd uintptr) bool {
	r, _, _ := procValidateRect.Call(hwnd, 0)
	return r != 0
}

func MessageBox(hwnd uintptr, text, caption string, flags uint32) int32 {
	r, _, _ := procMessageBoxW.Call(hwnd, uintptr(unsafe.Pointer(UTF16Ptr(text))), uintptr(unsafe.Pointer(UTF16Ptr(caption))), uintptr(flags))
	return int32(r)
}

func CopyUnicodeToClipboard(hwnd uintptr, text string) bool {
	u16, err := syscall.UTF16FromString(text)
	if err != nil {
		return false
	}
	bytes := uintptr(len(u16) * 2)
	mem, _, _ := procGlobalAlloc.Call(GMEM_MOVEABLE, bytes)
	if mem == 0 {
		return false
	}
	dst, _, _ := procGlobalLock.Call(mem)
	if dst == 0 {
		procGlobalFree.Call(mem)
		return false
	}
	copy(unsafe.Slice((*uint16)(unsafe.Pointer(dst)), len(u16)), u16)
	procGlobalUnlock.Call(mem)

	opened, _, _ := procOpenClipboard.Call(hwnd)
	if opened == 0 {
		procGlobalFree.Call(mem)
		return false
	}
	procEmptyClipboard.Call()
	set, _, _ := procSetClipboardData.Call(CF_UNICODETEXT, mem)
	if set == 0 {
		procGlobalFree.Call(mem)
	}
	procCloseClipboard.Call()
	return set != 0
}

func MulDiv(nNumber, nNumerator, nDenominator int32) int32 {
	r, _, _ := procMulDiv.Call(uintptr(int64(nNumber)), uintptr(int64(nNumerator)), uintptr(int64(nDenominator)))
	return int32(r)
}

func FreeConsole() {
	procFreeConsole.Call()
}

func LoadRCDATA(instance uintptr, resourceID uint16) []byte {
	res, _, _ := procFindResourceW.Call(instance, uintptr(resourceID), RT_RCDATA)
	if res == 0 {
		return nil
	}
	loaded, _, _ := procLoadResource.Call(instance, res)
	if loaded == 0 {
		return nil
	}
	size, _, _ := procSizeofResource.Call(instance, res)
	if size == 0 {
		return nil
	}
	ptr, _, _ := procLockResource.Call(loaded)
	if ptr == 0 {
		return nil
	}
	src := unsafe.Slice((*byte)(unsafe.Pointer(ptr)), size)
	out := make([]byte, size)
	copy(out, src)
	return out
}

func GlobalAlloc(flags uint32, size uintptr) uintptr {
	r, _, _ := procGlobalAlloc.Call(uintptr(flags), size)
	return r
}

func GlobalLock(mem uintptr) uintptr {
	r, _, _ := procGlobalLock.Call(mem)
	return r
}

func GlobalUnlock(mem uintptr) {
	procGlobalUnlock.Call(mem)
}

func GlobalFree(mem uintptr) {
	procGlobalFree.Call(mem)
}

func GetDC(hwnd uintptr) uintptr {
	r, _, _ := procGetDC.Call(hwnd)
	return r
}

func ReleaseDC(hwnd, hdc uintptr) {
	procReleaseDC.Call(hwnd, hdc)
}

func UpdateLayeredWindow(hwnd, hdcDst uintptr, size *SIZE, hdcSrc uintptr, ptSrc *POINT, blend *BLENDFUNCTION, flags uint32) bool {
	r, _, _ := procUpdateLayeredWindow.Call(
		hwnd,
		hdcDst,
		0,
		uintptr(unsafe.Pointer(size)),
		hdcSrc,
		uintptr(unsafe.Pointer(ptSrc)),
		0,
		uintptr(unsafe.Pointer(blend)),
		uintptr(flags),
	)
	return r != 0
}

func CreateCompatibleDC(hdc uintptr) uintptr {
	r, _, _ := procCreateCompatibleDC.Call(hdc)
	return r
}

func CreateDIBSection(hdc uintptr, bmi *BITMAPINFO, bits *unsafe.Pointer) uintptr {
	r, _, _ := procCreateDIBSection.Call(hdc, uintptr(unsafe.Pointer(bmi)), DIB_RGB_COLORS, uintptr(unsafe.Pointer(bits)), 0, 0)
	return r
}

func SelectObject(hdc, obj uintptr) uintptr {
	r, _, _ := procSelectObject.Call(hdc, obj)
	return r
}

func DeleteObject(obj uintptr) {
	if obj != 0 {
		procDeleteObject.Call(obj)
	}
}

func DeleteDC(hdc uintptr) {
	if hdc != 0 {
		procDeleteDC.Call(hdc)
	}
}

func CreateFont(height int32, faceName string) uintptr {
	r, _, _ := procCreateFontW.Call(
		uintptr(int64(height)),
		0, 0, 0,
		FW_NORMAL,
		0, 0, 0,
		DEFAULT_CHARSET,
		OUT_DEFAULT_PRECIS,
		CLIP_DEFAULT_PRECIS,
		CLEARTYPE_QUALITY,
		DEFAULT_PITCH|FF_DONTCARE,
		uintptr(unsafe.Pointer(UTF16Ptr(faceName))),
	)
	return r
}

func AddFontMemResourceEx(data []byte) uintptr {
	if len(data) == 0 {
		return 0
	}
	var count uint32
	r, _, _ := procAddFontMemResourceEx.Call(
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(len(data)),
		0,
		uintptr(unsafe.Pointer(&count)),
	)
	return r
}

func RemoveFontMemResourceEx(handle uintptr) {
	if handle != 0 {
		procRemoveFontMemResourceEx.Call(handle)
	}
}

func DrawTextCalcRect(hdc uintptr, text string, rect *RECT, flags uint32) int32 {
	u16, _ := syscall.UTF16FromString(text)
	if len(u16) == 0 {
		return 0
	}
	r, _, _ := procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&u16[0])), ^uintptr(0), uintptr(unsafe.Pointer(rect)), uintptr(flags))
	return int32(r)
}

func CopyFile(src, dst string, failIfExists bool) bool {
	f := uintptr(0)
	if failIfExists {
		f = 1
	}
	r, _, _ := procCopyFileW.Call(uintptr(unsafe.Pointer(UTF16Ptr(src))), uintptr(unsafe.Pointer(UTF16Ptr(dst))), f)
	return r != 0
}

func RunHiddenProcess(cmdLine string, waitMs uint32) bool {
	u16, err := syscall.UTF16FromString(cmdLine)
	if err != nil {
		return false
	}
	var si syscall.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = STARTF_USESHOWWINDOW
	si.ShowWindow = SW_HIDE
	var pi syscall.ProcessInformation
	r, _, _ := procCreateProcessW.Call(
		0,
		uintptr(unsafe.Pointer(&u16[0])),
		0, 0, 0,
		CREATE_NO_WINDOW,
		0, 0,
		uintptr(unsafe.Pointer(&si)),
		uintptr(unsafe.Pointer(&pi)),
	)
	if r == 0 {
		return false
	}
	if waitMs > 0 {
		procWaitForSingleObject.Call(uintptr(pi.Process), uintptr(waitMs))
	}
	CloseHandle(uintptr(pi.Thread))
	CloseHandle(uintptr(pi.Process))
	return true
}
