package ui

import (
	"math"
	"sync"
	"syscall"
	"unsafe"

	"sezji/internal/graphics"
	"sezji/internal/taskbar"
	"sezji/internal/win32"
)

const taskbarBadgeClassName = "SezjiTaskbarDateBadge"

var (
	badgeMu        sync.RWMutex
	badgeInstances = map[uintptr]*TaskbarDateBadge{}
	badgeNextID    uintptr
	badgeWndProcCB = syscall.NewCallback(badgeWndProc)
)

func badgeWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	id := win32.GetWindowLongPtr(hwnd, win32.GWLP_USERDATA)
	if msg == win32.WM_NCCREATE {
		cs := (*win32.CREATESTRUCTW)(unsafe.Pointer(lParam))
		if cs != nil {
			id = cs.LpCreateParams
			win32.SetWindowLongPtr(hwnd, win32.GWLP_USERDATA, id)
		}
	}
	if id != 0 {
		badgeMu.RLock()
		self := badgeInstances[id]
		badgeMu.RUnlock()
		if self != nil {
			switch msg {
			case win32.WM_NCHITTEST:
				return win32.HTTRANSPARENT
			case win32.WM_MOUSEACTIVATE:
				return win32.MA_NOACTIVATE
			case win32.WM_ERASEBKGND:
				return 1
			case win32.WM_PAINT:
				win32.ValidateRect(hwnd)
				return 0
			}
		}
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}

// TaskbarDateBadge renders a compact, click-through Jalali date (or full
// clock+date replacement) docked on or beside the Windows 11 taskbar clock.
type TaskbarDateBadge struct {
	id              uintptr
	hwnd            uintptr
	device          *graphics.Device
	instance        uintptr
	classRegistered bool
	surface         graphics.CompositionSurface
	visible         bool

	lastMode        string
	lastOwner       uintptr
	lastText        string
	lastSubText     string
	lastClock       win32.RECT
	lastClockText   win32.RECT
	lastTrayNotify  win32.RECT
	lastDPI         uint32
	lastTheme       string
	lastScale       float32
	lastPos         string
	lastStyle       string
	lastOffsetX     int
	lastOffsetY     int
	lastBadgeScale  int
	lastPadding     int
	lastTransparent bool
	lastColor       string
}

func NewTaskbarDateBadge() *TaskbarDateBadge {
	return &TaskbarDateBadge{}
}

func (b *TaskbarDateBadge) Create(device *graphics.Device, instance uintptr) bool {
	if b.hwnd != 0 {
		return true
	}
	b.device = device
	b.instance = instance

	wc := win32.WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(win32.WNDCLASSEXW{})),
		Style:         win32.CS_HREDRAW | win32.CS_VREDRAW,
		LpfnWndProc:   badgeWndProcCB,
		HInstance:     instance,
		LpszClassName: win32.UTF16Ptr(taskbarBadgeClassName),
	}
	atom, errno := win32.RegisterClassEx(&wc)
	if atom == 0 && errno != win32.ERROR_CLASS_ALREADY_EXISTS {
		b.Destroy()
		return false
	}
	b.classRegistered = true

	badgeMu.Lock()
	badgeNextID++
	b.id = badgeNextID
	badgeInstances[b.id] = b
	badgeMu.Unlock()

	b.hwnd = win32.CreateWindowEx(
		win32.WS_EX_NOREDIRECTIONBITMAP|win32.WS_EX_TOOLWINDOW|win32.WS_EX_TOPMOST|win32.WS_EX_NOACTIVATE|win32.WS_EX_LAYERED|win32.WS_EX_TRANSPARENT,
		taskbarBadgeClassName, "", win32.WS_POPUP,
		0, 0, 0, 0, 0, 0, instance, b.id,
	)
	if b.hwnd == 0 || !b.surface.Initialize(device) || !b.surface.BindWindow(b.hwnd) {
		b.Destroy()
		return false
	}
	return true
}

func (b *TaskbarDateBadge) Destroy() {
	if b.hwnd != 0 {
		win32.SetWindowLongPtr(b.hwnd, win32.GWLP_HWNDPARENT, 0)
		win32.DestroyWindow(b.hwnd)
		b.hwnd = 0
	}
	b.lastOwner = 0
	if b.id != 0 {
		badgeMu.Lock()
		delete(badgeInstances, b.id)
		badgeMu.Unlock()
		b.id = 0
	}
	b.visible = false
	b.surface.Shutdown()
	if b.classRegistered && b.instance != 0 {
		win32.UnregisterClass(taskbarBadgeClassName, b.instance)
		b.classRegistered = false
	}
	b.device = nil
}

func (b *TaskbarDateBadge) Hide() {
	if !b.visible {
		return
	}
	b.visible = false
	if b.hwnd != 0 {
		win32.ShowWindow(b.hwnd, win32.SW_HIDE)
	}
}

func (b *TaskbarDateBadge) EnsureTopMost() {
	if b.hwnd == 0 || !b.visible || !win32.IsWindowVisible(b.hwnd) {
		return
	}
	win32.SetWindowPos(b.hwnd, win32.HWND_TOPMOST, 0, 0, 0, 0,
		win32.SWP_NOMOVE|win32.SWP_NOSIZE|win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
}

func (b *TaskbarDateBadge) ScreenRect(rect *win32.RECT) bool {
	if b.hwnd == 0 || !b.visible || !win32.IsWindowVisible(b.hwnd) {
		return false
	}
	return win32.GetWindowRect(b.hwnd, rect)
}

func (b *TaskbarDateBadge) Sync(placement taskbar.ClockPlacement, mode, text, subText, style, pos string, offsetX, offsetY, badgeFontScale, padding int, transparent bool, colorHex string, show bool) {
	if b.hwnd == 0 {
		return
	}
	if !show || !placement.Valid || !placement.TaskbarVisible || text == "" {
		b.Hide()
		return
	}
	if placement.TaskbarWindow != 0 && placement.TaskbarWindow != b.lastOwner && win32.IsWindow(placement.TaskbarWindow) {
		win32.SetWindowLongPtr(b.hwnd, win32.GWLP_HWNDPARENT, placement.TaskbarWindow)
		b.lastOwner = placement.TaskbarWindow
	}
	if badgeFontScale < 80 || badgeFontScale > 150 {
		badgeFontScale = 100
	}
	if padding < 2 || padding > 24 {
		padding = 6
	}
	if colorHex == "" {
		colorHex = "auto"
	}
	if style == "" {
		style = "inline"
	}
	thName := graphics.CurrentTheme().Name
	fs := graphics.FontScale()
	if b.visible && b.lastMode == mode && b.lastText == text && b.lastSubText == subText && b.lastClock == placement.Clock &&
		b.lastClockText == placement.ClockText &&
		b.lastTrayNotify == placement.TrayNotify &&
		b.lastDPI == placement.DPI && b.lastTheme == thName && b.lastScale == fs &&
		b.lastStyle == style && b.lastPos == pos && b.lastOffsetX == offsetX && b.lastOffsetY == offsetY &&
		b.lastBadgeScale == badgeFontScale && b.lastPadding == padding &&
		b.lastTransparent == transparent && b.lastColor == colorHex {
		return
	}
	if !b.render(placement, mode, text, subText, style, pos, offsetX, offsetY, badgeFontScale, padding, transparent, colorHex) {
		return
	}
	b.lastMode = mode
	b.lastText = text
	b.lastSubText = subText
	b.lastClock = placement.Clock
	b.lastClockText = placement.ClockText
	b.lastTrayNotify = placement.TrayNotify
	b.lastDPI = placement.DPI
	b.lastTheme = thName
	b.lastScale = fs
	b.lastStyle = style
	b.lastPos = pos
	b.lastOffsetX = offsetX
	b.lastOffsetY = offsetY
	b.lastBadgeScale = badgeFontScale
	b.lastPadding = padding
	b.lastTransparent = transparent
	b.lastColor = colorHex
	b.visible = true
	if !win32.IsWindowVisible(b.hwnd) {
		win32.ShowWindow(b.hwnd, win32.SW_SHOWNOACTIVATE)
	}
}

func (b *TaskbarDateBadge) measureText(dwrite, fmtPtr uintptr, text string, s float32) (float32, float32) {
	textW := float32(64.0) * s
	textH := float32(16.0) * s
	var layout uintptr
	if win32.SUCCEEDED(win32.IDWriteFactory5CreateTextLayout(dwrite, text, fmtPtr, 400.0, 60.0, &layout)) && layout != 0 {
		defer win32.ComRelease(&layout)
		var m win32.DWriteTextMetrics
		if win32.SUCCEEDED(win32.IDWriteTextLayoutGetMetrics(layout, &m)) {
			if m.Width > 0 {
				textW = float32(math.Ceil(float64(m.Width)))
			}
			if m.Height > 0 {
				textH = float32(math.Ceil(float64(m.Height)))
			}
		}
	}
	return textW, textH
}

func (b *TaskbarDateBadge) render(placement taskbar.ClockPlacement, mode, text, subText, style, pos string, offsetX, offsetY, badgeFontScale, padding int, transparent bool, colorHex string) bool {
	context := b.surface.Context()
	dwrite := b.device.TextFactory()
	if context == 0 || dwrite == 0 {
		return false
	}
	dpi := placement.DPI
	if dpi == 0 {
		dpi = 96
	}
	s := (float32(dpi) / 96.0) * (float32(badgeFontScale) / 100.0)

	clockW := int(placement.Clock.Right - placement.Clock.Left)
	clockH := int(placement.Clock.Bottom - placement.Clock.Top)

	var fmtPtr, subFmtPtr uintptr
	if mode == "over_clock" {
		fmtPtr = b.device.CreateTextFormat(14.5*s, win32.DWRITE_TEXT_ALIGNMENT_CENTER, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
		subFmtPtr = b.device.CreateTextFormat(13.5*s, win32.DWRITE_TEXT_ALIGNMENT_CENTER, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
		if fmtPtr == 0 || subFmtPtr == 0 {
			win32.ComRelease(&fmtPtr)
			win32.ComRelease(&subFmtPtr)
			return false
		}
		defer win32.ComRelease(&fmtPtr)
		defer win32.ComRelease(&subFmtPtr)
	} else {
		fmtPtr = b.device.CreateTextFormat(11.0*s, win32.DWRITE_TEXT_ALIGNMENT_CENTER, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
		if fmtPtr == 0 {
			return false
		}
		defer win32.ComRelease(&fmtPtr)
	}

	textW, textH := b.measureText(dwrite, fmtPtr, text, s)
	var subW float32
	if mode == "over_clock" && subText != "" {
		subW, _ = b.measureText(dwrite, subFmtPtr, subText, s)
	}

	padX := float32(padding) * s
	if style == "inline" && mode != "over_clock" {
		padX = float32(padding+6) * s
	}

	var winW, winH, winX, winY int
	bgAlpha := float32(0.92)
	if mode == "over_clock" {
		target := placement.Clock
		if placement.HasClockText && placement.ClockText.Right > placement.ClockText.Left {
			target = placement.ClockText
		}
		targetW := int(target.Right - target.Left)
		targetH := int(target.Bottom - target.Top)
		maxW := textW
		if subW > maxW {
			maxW = subW
		}
		winW = targetW
		if minNeeded := roundInt(maxW + 6.0*s); minNeeded > winW {
			winW = minNeeded
		}
		winH = targetH
		winX = int(target.Right) - winW + offsetX
		winY = int(target.Top) + offsetY
		winX = clampInt(winX, int(placement.Monitor.Left), maxInt(int(placement.Monitor.Left), int(placement.Monitor.Right)-winW))
		winY = clampInt(winY, int(placement.Monitor.Top), maxInt(int(placement.Monitor.Top), int(placement.Monitor.Bottom)-winH))
		bgAlpha = 1.0
	} else {
		winW = roundInt(textW + padX*2.0)
		winH = roundInt(textH + float32(padding)*0.75*s)
		if clockH > 12 && winH > clockH-2 {
			winH = clockH - 2
		}
		if winH < 16 {
			winH = 16
		}

		gap := roundInt(8.0 * s)
		if style == "inline" {
			gap = roundInt(12.0 * s)
		}
		switch pos {
		case "over_date":
			if winW < clockW {
				winW = clockW
			}
			winH = maxInt(16, clockH/2)
			winX = int(placement.Clock.Left) + (clockW-winW)/2 + offsetX
			winY = int(placement.Clock.Top) + clockH - winH - 1 + offsetY
			bgAlpha = 0.98
		case "right":
			winX = int(placement.Clock.Right) + gap + offsetX
			winY = int(placement.Clock.Top) + (clockH-winH)/2 + offsetY
		default: // "left"
			anchorLeft := int(placement.Clock.Left)
			if style == "inline" && placement.HasTrayNotify &&
				placement.TrayNotify.Left > placement.Monitor.Left &&
				placement.TrayNotify.Left < placement.Clock.Left {
				anchorLeft = int(placement.TrayNotify.Left)
			}
			winX = anchorLeft - gap - winW + offsetX
			winY = int(placement.Clock.Top) + (clockH-winH)/2 + offsetY
		}
		winX = clampInt(winX, int(placement.Monitor.Left)+2, maxInt(int(placement.Monitor.Left)+2, int(placement.Monitor.Right)-winW-2))
		winY = clampInt(winY, int(placement.Monitor.Top)+2, maxInt(int(placement.Monitor.Top)+2, int(placement.Monitor.Bottom)-winH-2))
	}

	win32.SetWindowPos(b.hwnd, win32.HWND_TOPMOST, int32(winX), int32(winY), int32(winW), int32(winH),
		win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
	if !b.surface.EnsureSurface(winW, winH) {
		return false
	}

	win32.ID2D1DeviceContextBeginDraw(context)
	win32.ID2D1DeviceContextSetTransform(context, win32.Matrix3x2Identity())
	win32.ID2D1DeviceContextClear(context, win32.D2D1ColorF{})

	th := graphics.CurrentTheme()
	txtColor := th.Text
	if colorHex != "" && colorHex != "auto" {
		if parsed, ok := graphics.ParseHexColor(colorHex); ok {
			txtColor = parsed
		}
	}
	var bgBrush, borderBrush, textBrush uintptr
	defer func() {
		win32.ComRelease(&bgBrush)
		win32.ComRelease(&borderBrush)
		win32.ComRelease(&textBrush)
	}()
	if win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, graphics.WithAlpha(th.CardTop, bgAlpha), &bgBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Border, &borderBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, txtColor, &textBrush)) {
		win32.ID2D1DeviceContextEndDraw(context)
		return false
	}

	rf := win32.D2D1RectF{Left: 0.5, Top: 0.5, Right: float32(winW) - 0.5, Bottom: float32(winH) - 0.5}
	if mode == "over_clock" {
		rad := float32(4.0) * s
		if style == "pill" {
			rad = 7.0 * s
		}
		rr := win32.D2D1RoundedRect{Rect: rf, RadiusX: rad, RadiusY: rad}
		win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, bgBrush)
		if style == "pill" && !transparent {
			win32.ID2D1DeviceContextDrawRoundedRectangle(context, rr, borderBrush, 1.0)
		}
		topRF := win32.D2D1RectF{Left: 0, Top: 0, Right: float32(winW), Bottom: float32(winH) * 0.52}
		botRF := win32.D2D1RectF{Left: 0, Top: float32(winH) * 0.48, Right: float32(winW), Bottom: float32(winH)}
		win32.ID2D1DeviceContextDrawText(context, text, fmtPtr, topRF, textBrush)
		if subText != "" {
			win32.ID2D1DeviceContextDrawText(context, subText, subFmtPtr, botRF, textBrush)
		}
	} else {
		if style == "pill" && !transparent {
			rr := win32.D2D1RoundedRect{Rect: rf, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, bgBrush)
			win32.ID2D1DeviceContextDrawRoundedRectangle(context, rr, borderBrush, 1.0)
		}
		win32.ID2D1DeviceContextDrawText(context, text, fmtPtr, rf, textBrush)
	}

	if win32.FAILED(win32.ID2D1DeviceContextEndDraw(context)) {
		return false
	}
	return b.surface.Present()
}
