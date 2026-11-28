package ui

import (
	"sync"
	"syscall"
	"unsafe"

	"sezji/internal/calendar"
	"sezji/internal/graphics"
	"sezji/internal/win32"
)

const (
	settingsClassName       = "SezjiSettingsWindow"
	settingsAnimTimerID     = 1
	settingsFeedbackTimerID = 2
	settingsAnimInterval    = 15
)

type settingsTarget int

const (
	settingsTargetNone settingsTarget = iota
	settingsTargetClose
	settingsTargetThemeAuto
	settingsTargetThemeCream
	settingsTargetThemeDark
	settingsTargetThemeOcean
	settingsTargetThemeEmerald
	settingsTargetThemeCustom
	settingsTargetEditThemeFile
	settingsTargetToggleHover
	settingsTargetDelay0
	settingsTargetDelay120
	settingsTargetDelay250
	settingsTargetDelay450
	settingsTargetFont90
	settingsTargetFont100
	settingsTargetFont115
	settingsTargetFont130
	settingsTargetOccAlways
	settingsTargetOccOnClick
	settingsTargetOrderEventsTop
	settingsTargetOrderDatesTop
	settingsTargetModeHover
	settingsTargetModeCtrlHover
	settingsTargetModeMiddleClick
	settingsTargetModeShortcutOnly
	settingsTargetCycleHotkey
	settingsTargetTaskbarOverClock
	settingsTargetTaskbarWindows
	settingsTargetTaskbarJalali
	settingsTargetOpenBadgeSettings
	settingsTargetRefreshCache
	settingsTargetResetSettings
)

type settingsHitRect struct {
	target settingsTarget
	rect   win32.RECT
}

var (
	settingsMu        sync.RWMutex
	settingsInstances = map[uintptr]*SettingsWindow{}
	settingsNextID    uintptr
	settingsWndProcCB = syscall.NewCallback(settingsWndProc)
)

func settingsWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	id := win32.GetWindowLongPtr(hwnd, win32.GWLP_USERDATA)
	if msg == win32.WM_NCCREATE {
		cs := (*win32.CREATESTRUCTW)(unsafe.Pointer(lParam))
		if cs != nil {
			id = cs.LpCreateParams
			win32.SetWindowLongPtr(hwnd, win32.GWLP_USERDATA, id)
		}
	}
	if id != 0 {
		settingsMu.RLock()
		self := settingsInstances[id]
		settingsMu.RUnlock()
		if self != nil {
			return self.handleMessage(hwnd, msg, wParam, lParam)
		}
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}

type SettingsWindow struct {
	id              uintptr
	hwnd            uintptr
	owner           uintptr
	device          *graphics.Device
	instance        uintptr
	classRegistered bool
	surface         graphics.CompositionSurface
	motion          graphics.CardMotion

	anchor       win32.RECT
	monitor      win32.RECT
	avoidRect    win32.RECT
	hasAvoidRect bool
	dpi          uint32

	bodyLeft   int
	bodyTop    int
	bodyWidth  int
	bodyHeight int
	radius     float32
	scale      float32

	hits                 []settingsHitRect
	hovered              settingsTarget
	refreshFeedbackUntil uint64

	onThemeChange       func(string)
	onConfigChange      func(calendar.Config)
	onRefreshAll        func()
	onOpenBadgeSettings func()
	onClose             func()

	slideDistance int
}

func NewSettingsWindow() *SettingsWindow {
	return &SettingsWindow{
		motion:        graphics.NewCardMotion(),
		dpi:           96,
		radius:        16.0,
		scale:         1.0,
		slideDistance: 8,
	}
}

func (w *SettingsWindow) SetCallbacks(onThemeChange func(string), onConfigChange func(calendar.Config), onRefreshAll func(), onOpenBadgeSettings func()) {
	w.onThemeChange = onThemeChange
	w.onConfigChange = onConfigChange
	w.onRefreshAll = onRefreshAll
	w.onOpenBadgeSettings = onOpenBadgeSettings
}

func (w *SettingsWindow) SetCloseHandler(cb func()) {
	w.onClose = cb
}

func (w *SettingsWindow) closeWithCallback() {
	cb := w.onClose
	w.onClose = nil
	w.Hide()
	if cb != nil {
		cb()
	}
}

func (w *SettingsWindow) SetAvoidRect(rect win32.RECT, active bool) {
	w.avoidRect = rect
	w.hasAvoidRect = active
}

func (w *SettingsWindow) IsVisible() bool {
	return w.hwnd != 0 && w.motion.IsVisible()
}

func (w *SettingsWindow) ScreenRect(rect *win32.RECT) bool {
	if w.hwnd == 0 || !win32.IsWindow(w.hwnd) || !win32.IsWindowVisible(w.hwnd) {
		return false
	}
	return win32.GetWindowRect(w.hwnd, rect)
}

func (w *SettingsWindow) Create(device *graphics.Device, instance uintptr) bool {
	if w.hwnd != 0 {
		return true
	}
	w.device = device
	w.instance = instance

	wc := win32.WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(win32.WNDCLASSEXW{})),
		Style:         win32.CS_HREDRAW | win32.CS_VREDRAW,
		LpfnWndProc:   settingsWndProcCB,
		HInstance:     instance,
		HCursor:       win32.LoadCursor(0, win32.IDC_ARROW),
		LpszClassName: win32.UTF16Ptr(settingsClassName),
	}
	atom, errno := win32.RegisterClassEx(&wc)
	if atom == 0 && errno != win32.ERROR_CLASS_ALREADY_EXISTS {
		w.Destroy()
		return false
	}
	w.classRegistered = true

	settingsMu.Lock()
	settingsNextID++
	w.id = settingsNextID
	settingsInstances[w.id] = w
	settingsMu.Unlock()

	w.hwnd = win32.CreateWindowEx(
		win32.WS_EX_NOREDIRECTIONBITMAP|win32.WS_EX_TOOLWINDOW|win32.WS_EX_TOPMOST,
		settingsClassName, "", win32.WS_POPUP,
		0, 0, 0, 0, 0, 0, instance, w.id,
	)
	if w.hwnd == 0 || !w.surface.Initialize(device) || !w.surface.BindWindow(w.hwnd) {
		w.Destroy()
		return false
	}
	w.motion.Attach(device.CompositionDevice(), w.surface.Visual(), w.surface.Effects())
	return true
}

func (w *SettingsWindow) Destroy() {
	w.stopAnimationTimer()
	w.motion.HideNow()
	if w.hwnd != 0 {
		win32.DestroyWindow(w.hwnd)
		w.hwnd = 0
	}
	if w.id != 0 {
		settingsMu.Lock()
		delete(settingsInstances, w.id)
		settingsMu.Unlock()
		w.id = 0
	}
	w.surface.Shutdown()
	if w.classRegistered && w.instance != 0 {
		win32.UnregisterClass(settingsClassName, w.instance)
		w.classRegistered = false
	}
	w.device = nil
}

func (w *SettingsWindow) Show(owner uintptr, anchor, monitor win32.RECT, dpi uint32) bool {
	if w.hwnd == 0 {
		return false
	}
	w.owner = owner
	w.anchor = anchor
	w.monitor = monitor
	w.dpi = dpi
	w.hovered = settingsTargetNone

	exStyle := win32.GetWindowLongPtr(w.hwnd, win32.GWL_EXSTYLE)
	if w.hasAvoidRect {
		win32.SetWindowLongPtr(w.hwnd, win32.GWLP_HWNDPARENT, 0)
		win32.SetWindowLongPtr(w.hwnd, win32.GWL_EXSTYLE, exStyle|win32.WS_EX_NOACTIVATE)
	} else {
		win32.SetWindowLongPtr(w.hwnd, win32.GWLP_HWNDPARENT, owner)
		win32.SetWindowLongPtr(w.hwnd, win32.GWL_EXSTYLE, exStyle&^uintptr(win32.WS_EX_NOACTIVATE))
	}

	if !w.render() {
		return false
	}

	w.motion.BeginShow(w.slideDistance, 1, 150.0)
	win32.SetWindowPos(w.hwnd, win32.HWND_TOPMOST, 0, 0, 0, 0,
		win32.SWP_NOMOVE|win32.SWP_NOSIZE|win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
	if w.hasAvoidRect {
		win32.ShowWindow(w.hwnd, win32.SW_SHOWNOACTIVATE)
	} else {
		win32.ShowWindow(w.hwnd, win32.SW_SHOW)
		win32.SetForegroundWindow(w.hwnd)
	}
	w.startAnimationTimer()
	return true
}

func (w *SettingsWindow) Hide() {
	if !w.motion.IsVisible() {
		return
	}
	w.stopAnimationTimer()
	w.motion.HideNow()
	if w.hwnd != 0 {
		win32.ShowWindow(w.hwnd, win32.SW_HIDE)
	}
	w.hovered = settingsTargetNone
}

func (w *SettingsWindow) EnsureTopMost() {
	if w.hwnd == 0 || !w.motion.IsVisible() || !win32.IsWindowVisible(w.hwnd) {
		return
	}
	win32.SetWindowPos(w.hwnd, win32.HWND_TOPMOST, 0, 0, 0, 0,
		win32.SWP_NOMOVE|win32.SWP_NOSIZE|win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
}

func rectFToWin32(r win32.D2D1RectF) win32.RECT {
	return win32.RECT{
		Left:   int32(roundInt(r.Left)),
		Top:    int32(roundInt(r.Top)),
		Right:  int32(roundInt(r.Right)),
		Bottom: int32(roundInt(r.Bottom)),
	}
}

func (w *SettingsWindow) render() bool {
	context := w.surface.Context()
	dwriteFactory := w.device.TextFactory()
	if context == 0 || dwriteFactory == 0 {
		return false
	}

	dpi := w.dpi
	if dpi == 0 {
		dpi = 96
	}
	s := (float32(dpi) / 96.0) * graphics.FontScale()
	const baseBodyH = float32(642.0)
	if monH := int(w.monitor.Bottom - w.monitor.Top); monH > 200 {
		maxWinH := float32(monH - 16)
		if (baseBodyH+16.0)*s > maxWinH {
			s = maxWinH / (baseBodyH + 16.0)
		}
	}
	w.scale = s
	w.slideDistance = roundInt(8.0 * s)

	margin := roundInt(8.0 * s)
	pad := roundInt(12.0 * s)
	bodyW := roundInt(362.0 * s)
	bodyH := roundInt(baseBodyH * s)
	radius := 16.0 * s

	var titleFmt, sectionFmt, itemFmt, btnFmt uintptr
	defer func() {
		win32.ComRelease(&titleFmt)
		win32.ComRelease(&sectionFmt)
		win32.ComRelease(&itemFmt)
		win32.ComRelease(&btnFmt)
	}()
	titleFmt = w.device.CreateTextFormat(15.0*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	sectionFmt = w.device.CreateTextFormat(11.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	itemFmt = w.device.CreateTextFormat(12.0*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	btnFmt = w.device.CreateTextFormat(11.5*s, win32.DWRITE_TEXT_ALIGNMENT_CENTER, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	if titleFmt == 0 || sectionFmt == 0 || itemFmt == 0 || btnFmt == 0 {
		return false
	}

	w.bodyLeft = margin
	w.bodyTop = margin
	w.bodyWidth = bodyW
	w.bodyHeight = bodyH
	w.radius = radius

	winW := bodyW + margin*2
	winH := bodyH + margin*2
	minX := int(w.monitor.Left) + 4
	maxX := maxInt(minX, int(w.monitor.Right)-winW-4)
	var winX, winY int
	if w.hasAvoidRect {
		gap := roundInt(8.0 * s)
		leftX := int(w.avoidRect.Left) - gap - winW + margin
		rightX := int(w.avoidRect.Right) + gap - margin
		if leftX >= minX {
			winX = leftX
		} else if rightX <= maxX {
			winX = rightX
		} else {
			winX = clampInt(leftX, minX, maxX)
		}
		winY = maxInt(int(w.monitor.Top)+4, int(w.avoidRect.Bottom)-bodyH-margin)
	} else {
		anchorCenter := int(w.anchor.Left+w.anchor.Right) / 2
		winX = clampInt(anchorCenter-(winW/2), minX, maxX)
		winY = maxInt(int(w.monitor.Top)+4, int(w.anchor.Top)-roundInt(10.0*s)-bodyH-margin)
	}
	if winY+winH > int(w.monitor.Bottom)-4 {
		winY = maxInt(int(w.monitor.Top)+4, int(w.monitor.Bottom)-4-winH)
	}

	win32.SetWindowPos(w.hwnd, win32.HWND_TOPMOST, int32(winX), int32(winY), int32(winW), int32(winH),
		win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
	if !w.surface.EnsureSurface(winW, winH) {
		return false
	}

	win32.ID2D1DeviceContextBeginDraw(context)
	win32.ID2D1DeviceContextSetTransform(context, win32.Matrix3x2Identity())
	win32.ID2D1DeviceContextClear(context, win32.D2D1ColorF{})

	bodyRect := win32.D2D1RectF{
		Left:   float32(w.bodyLeft),
		Top:    float32(w.bodyTop),
		Right:  float32(w.bodyLeft + w.bodyWidth),
		Bottom: float32(w.bodyTop + w.bodyHeight),
	}
	bodyShape := win32.D2D1RoundedRect{Rect: bodyRect, RadiusX: w.radius, RadiusY: w.radius}
	bodyBrush := graphics.CreateCardBrush(context, bodyRect)
	if bodyBrush == 0 {
		win32.ID2D1DeviceContextEndDraw(context)
		return false
	}
	defer win32.ComRelease(&bodyBrush)

	th := graphics.CurrentTheme()
	var borderBrush, textBrush, mutedBrush, accentBrush, accentTextBrush, hoverBrush, sepBrush, pillBrush, okBrush uintptr
	defer func() {
		win32.ComRelease(&borderBrush)
		win32.ComRelease(&textBrush)
		win32.ComRelease(&mutedBrush)
		win32.ComRelease(&accentBrush)
		win32.ComRelease(&accentTextBrush)
		win32.ComRelease(&hoverBrush)
		win32.ComRelease(&sepBrush)
		win32.ComRelease(&pillBrush)
		win32.ComRelease(&okBrush)
	}()
	if win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Border, &borderBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Text, &textBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Muted, &mutedBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Accent, &accentBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.AccentText, &accentTextBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Holiday, &hoverBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Separator, &sepBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.PillBg, &pillBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Success, &okBrush)) {
		win32.ID2D1DeviceContextEndDraw(context)
		return false
	}

	win32.ID2D1DeviceContextFillRoundedRectangle(context, bodyShape, bodyBrush)
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, bodyShape, borderBrush, 1.0)

	w.hits = w.hits[:0]
	left := bodyRect.Left + float32(pad)
	right := bodyRect.Right - float32(pad)
	y := bodyRect.Top + float32(pad)

	// Header
	closeW := float32(roundInt(54.0 * s))
	closeH := float32(roundInt(26.0 * s))
	closeRectF := win32.D2D1RectF{Left: left, Top: y, Right: left + closeW, Bottom: y + closeH}
	closeRR := win32.D2D1RoundedRect{Rect: closeRectF, RadiusX: 8.0 * s, RadiusY: 8.0 * s}
	win32.ID2D1DeviceContextFillRoundedRectangle(context, closeRR, pillBrush)
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, closeRR, borderBrush, 1.0)
	cb := mutedBrush
	if w.hovered == settingsTargetClose {
		cb = hoverBrush
	}
	win32.ID2D1DeviceContextDrawText(context, "بستن", btnFmt, closeRectF, cb)
	w.hits = append(w.hits, settingsHitRect{
		target: settingsTargetClose,
		rect:   rectFToWin32(closeRectF),
	})

	win32.ID2D1DeviceContextDrawText(context, "تنظیمات سه‌زیج", titleFmt,
		win32.D2D1RectF{Left: left + closeW + 8.0*s, Top: y, Right: right, Bottom: y + closeH}, textBrush)
	y += closeH + 7.0*s
	win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: left, Y: y}, win32.D2D1Point2F{X: right, Y: y}, sepBrush, 1.0)
	y += 8.0 * s

	// Theme section
	win32.ID2D1DeviceContextDrawText(context, "تم و رنگ‌بندی", sectionFmt,
		win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 18.0*s}, accentBrush)
	y += 20.0 * s

	cfg := calendar.LoadConfig()
	activeName := cfg.Theme
	if activeName == "" {
		activeName = "auto"
	}

	autoRF := win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 26.0*s}
	autoRR := win32.D2D1RoundedRect{Rect: autoRF, RadiusX: 8.0 * s, RadiusY: 8.0 * s}
	if activeName == "auto" {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, autoRR, accentBrush)
		win32.ID2D1DeviceContextDrawText(context, "هماهنگ با تم فعلی ویندوز (پیش‌فرض)", btnFmt, autoRF, accentTextBrush)
	} else {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, autoRR, pillBrush)
		ab := borderBrush
		if w.hovered == settingsTargetThemeAuto {
			ab = accentBrush
		}
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, autoRR, ab, 1.0)
		win32.ID2D1DeviceContextDrawText(context, "هماهنگ با تم فعلی ویندوز (پیش‌فرض)", btnFmt, autoRF, textBrush)
	}
	w.hits = append(w.hits, settingsHitRect{
		target: settingsTargetThemeAuto,
		rect:   rectFToWin32(autoRF),
	})
	y += 31.0 * s

	type themeChoice struct {
		id     string
		label  string
		target settingsTarget
		swatch win32.D2D1ColorF
	}
	choices := []themeChoice{
		{"cream", "کرمی", settingsTargetThemeCream, graphics.BuiltinThemes[0].Theme.CardBottom},
		{"dark", "تیره", settingsTargetThemeDark, graphics.BuiltinThemes[1].Theme.CardTop},
		{"ocean", "اقیانوسی", settingsTargetThemeOcean, graphics.BuiltinThemes[2].Theme.Accent},
		{"emerald", "زمردی", settingsTargetThemeEmerald, graphics.BuiltinThemes[3].Theme.Accent},
	}

	gap := 6.0 * s
	chipW := (right - left - gap*3.0) / 4.0
	chipH := 27.0 * s
	for i, ch := range choices {
		cx1 := right - float32(i+1)*chipW - float32(i)*gap
		cx2 := cx1 + chipW
		rf := win32.D2D1RectF{Left: cx1, Top: y, Right: cx2, Bottom: y + chipH}
		rr := win32.D2D1RoundedRect{Rect: rf, RadiusX: 8.0 * s, RadiusY: 8.0 * s}
		isAct := activeName == ch.id
		if isAct {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, accentBrush)
			win32.ID2D1DeviceContextDrawText(context, ch.label, btnFmt, rf, accentTextBrush)
		} else {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, pillBrush)
			b := borderBrush
			if w.hovered == ch.target {
				b = accentBrush
			}
			win32.ID2D1DeviceContextDrawRoundedRectangle(context, rr, b, 1.0)
			win32.ID2D1DeviceContextDrawText(context, ch.label, btnFmt, rf, textBrush)
		}
		var swBrush uintptr
		if win32.SUCCEEDED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, ch.swatch, &swBrush)) && swBrush != 0 {
			win32.ID2D1DeviceContextFillEllipse(context, win32.D2D1Ellipse{
				Point:   win32.D2D1Point2F{X: cx2 - 9.0*s, Y: y + chipH*0.5},
				RadiusX: 4.0 * s,
				RadiusY: 4.0 * s,
			}, swBrush)
			win32.ComRelease(&swBrush)
		}
		w.hits = append(w.hits, settingsHitRect{
			target: ch.target,
			rect:   rectFToWin32(rf),
		})
	}
	y += chipH + 5.0*s

	// Custom theme + edit theme.json row
	halfW := (right - left - gap) * 0.5
	customRF := win32.D2D1RectF{Left: right - halfW, Top: y, Right: right, Bottom: y + 26.0*s}
	customRR := win32.D2D1RoundedRect{Rect: customRF, RadiusX: 8.0 * s, RadiusY: 8.0 * s}
	if activeName == "custom" {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, customRR, accentBrush)
		win32.ID2D1DeviceContextDrawText(context, "تم سفارشی (theme.json)", btnFmt, customRF, accentTextBrush)
	} else {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, customRR, pillBrush)
		b := borderBrush
		if w.hovered == settingsTargetThemeCustom {
			b = accentBrush
		}
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, customRR, b, 1.0)
		win32.ID2D1DeviceContextDrawText(context, "تم سفارشی (theme.json)", btnFmt, customRF, textBrush)
	}
	w.hits = append(w.hits, settingsHitRect{
		target: settingsTargetThemeCustom,
		rect:   rectFToWin32(customRF),
	})

	editRF := win32.D2D1RectF{Left: left, Top: y, Right: left + halfW, Bottom: y + 26.0*s}
	editRR := win32.D2D1RoundedRect{Rect: editRF, RadiusX: 8.0 * s, RadiusY: 8.0 * s}
	win32.ID2D1DeviceContextFillRoundedRectangle(context, editRR, pillBrush)
	eb := borderBrush
	if w.hovered == settingsTargetEditThemeFile {
		eb = accentBrush
	}
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, editRR, eb, 1.0)
	win32.ID2D1DeviceContextDrawText(context, "ویرایش فایل رنگ‌ها", btnFmt, editRF, accentBrush)
	w.hits = append(w.hits, settingsHitRect{
		target: settingsTargetEditThemeFile,
		rect:   rectFToWin32(editRF),
	})
	y += 32.0 * s

	win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: left, Y: y}, win32.D2D1Point2F{X: right, Y: y}, sepBrush, 1.0)
	y += 8.0 * s

	// General toggles
	win32.ID2D1DeviceContextDrawText(context, "تنظیمات عمومی", sectionFmt,
		win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 18.0*s}, accentBrush)
	y += 20.0 * s

	drawToggleRow := func(label string, enabled bool, target settingsTarget) {
		rowH := 26.0 * s
		pillW := 68.0 * s
		pRF := win32.D2D1RectF{Left: left, Top: y, Right: left + pillW, Bottom: y + rowH}
		pRR := win32.D2D1RoundedRect{Rect: pRF, RadiusX: 8.0 * s, RadiusY: 8.0 * s}
		if enabled {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, pRR, okBrush)
			win32.ID2D1DeviceContextDrawText(context, "فعال", btnFmt, pRF, accentTextBrush)
		} else {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, pRR, pillBrush)
			tb := borderBrush
			if w.hovered == target {
				tb = accentBrush
			}
			win32.ID2D1DeviceContextDrawRoundedRectangle(context, pRR, tb, 1.0)
			win32.ID2D1DeviceContextDrawText(context, "غیرفعال", btnFmt, pRF, mutedBrush)
		}
		win32.ID2D1DeviceContextDrawText(context, label, itemFmt,
			win32.D2D1RectF{Left: left + pillW + 10.0*s, Top: y, Right: right, Bottom: y + rowH}, textBrush)
		w.hits = append(w.hits, settingsHitRect{
			target: target,
			rect:   rectFToWin32(pRF),
		})
		y += rowH + 6.0*s
	}

	drawToggleRow("نمایش تاریخ روی ساعت", cfg.HoverPopoverEnabled, settingsTargetToggleHover)

	// Trigger modes
	win32.ID2D1DeviceContextDrawText(context, "نحوه باز شدن تاریخ روز", sectionFmt,
		win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 17.0*s}, mutedBrush)
	y += 19.0 * s

	type modeChip struct {
		id     string
		label  string
		target settingsTarget
	}
	modes := []modeChip{
		{"hover", "هاور", settingsTargetModeHover},
		{"ctrl_hover", "Ctrl+هاور", settingsTargetModeCtrlHover},
		{"middle_click", "کلیک وسط", settingsTargetModeMiddleClick},
		{"shortcut_only", "فقط میانبر", settingsTargetModeShortcutOnly},
	}
	modeW := (right - left - gap*3.0) / 4.0
	modeH := 24.0 * s
	activeMode := calendar.NormalizeTriggerMode(cfg.TriggerMode)
	for i, m := range modes {
		mx1 := right - float32(i+1)*modeW - float32(i)*gap
		rf := win32.D2D1RectF{Left: mx1, Top: y, Right: mx1 + modeW, Bottom: y + modeH}
		rr := win32.D2D1RoundedRect{Rect: rf, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
		if activeMode == m.id {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, accentBrush)
			win32.ID2D1DeviceContextDrawText(context, m.label, btnFmt, rf, accentTextBrush)
		} else {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, pillBrush)
			b := borderBrush
			if w.hovered == m.target {
				b = accentBrush
			}
			win32.ID2D1DeviceContextDrawRoundedRectangle(context, rr, b, 1.0)
			win32.ID2D1DeviceContextDrawText(context, m.label, btnFmt, rf, textBrush)
		}
		w.hits = append(w.hits, settingsHitRect{target: m.target, rect: rectFToWin32(rf)})
	}
	y += modeH + 6.0*s

	// Hover delay presets
	win32.ID2D1DeviceContextDrawText(context, "تأخیر باز شدن با هاور", sectionFmt,
		win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 17.0*s}, mutedBrush)
	y += 19.0 * s

	type delayChip struct {
		ms     int
		label  string
		target settingsTarget
	}
	delays := []delayChip{
		{0, "فوری", settingsTargetDelay0},
		{120, "۱۲۰ms", settingsTargetDelay120},
		{250, "۲۵۰ms", settingsTargetDelay250},
		{450, "۴۵۰ms", settingsTargetDelay450},
	}
	for i, d := range delays {
		dx1 := right - float32(i+1)*modeW - float32(i)*gap
		rf := win32.D2D1RectF{Left: dx1, Top: y, Right: dx1 + modeW, Bottom: y + modeH}
		rr := win32.D2D1RoundedRect{Rect: rf, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
		if cfg.HoverDelayMs == d.ms {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, accentBrush)
			win32.ID2D1DeviceContextDrawText(context, d.label, btnFmt, rf, accentTextBrush)
		} else {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, pillBrush)
			b := borderBrush
			if w.hovered == d.target {
				b = accentBrush
			}
			win32.ID2D1DeviceContextDrawRoundedRectangle(context, rr, b, 1.0)
			win32.ID2D1DeviceContextDrawText(context, d.label, btnFmt, rf, textBrush)
		}
		w.hits = append(w.hits, settingsHitRect{target: d.target, rect: rectFToWin32(rf)})
	}
	y += modeH + 6.0*s

	// Font scale presets
	win32.ID2D1DeviceContextDrawText(context, "اندازه فونت", sectionFmt,
		win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 17.0*s}, mutedBrush)
	y += 19.0 * s

	type fontChip struct {
		scale  int
		label  string
		target settingsTarget
	}
	fonts := []fontChip{
		{90, "کوچک", settingsTargetFont90},
		{100, "عادی", settingsTargetFont100},
		{115, "بزرگ", settingsTargetFont115},
		{130, "خیلی بزرگ", settingsTargetFont130},
	}
	curFont := cfg.FontScale
	if curFont < 85 || curFont > 135 {
		curFont = 100
	}
	for i, f := range fonts {
		fx1 := right - float32(i+1)*modeW - float32(i)*gap
		rf := win32.D2D1RectF{Left: fx1, Top: y, Right: fx1 + modeW, Bottom: y + modeH}
		rr := win32.D2D1RoundedRect{Rect: rf, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
		if curFont == f.scale {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, accentBrush)
			win32.ID2D1DeviceContextDrawText(context, f.label, btnFmt, rf, accentTextBrush)
		} else {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, pillBrush)
			b := borderBrush
			if w.hovered == f.target {
				b = accentBrush
			}
			win32.ID2D1DeviceContextDrawRoundedRectangle(context, rr, b, 1.0)
			win32.ID2D1DeviceContextDrawText(context, f.label, btnFmt, rf, textBrush)
		}
		w.hits = append(w.hits, settingsHitRect{target: f.target, rect: rectFToWin32(rf)})
	}
	y += modeH + 6.0*s

	// Occasions display mode in Today popover
	win32.ID2D1DeviceContextDrawText(context, "نمایش مناسبت‌ها در تاریخ امروز", sectionFmt,
		win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 17.0*s}, mutedBrush)
	y += 19.0 * s

	occMode := calendar.NormalizePopoverOccasionsMode(cfg.PopoverOccasionsMode)
	occAlwRF := win32.D2D1RectF{Left: right - halfW, Top: y, Right: right, Bottom: y + modeH}
	occAlwRR := win32.D2D1RoundedRect{Rect: occAlwRF, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
	if occMode == "always" {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, occAlwRR, accentBrush)
		win32.ID2D1DeviceContextDrawText(context, "نمایش خودکار", btnFmt, occAlwRF, accentTextBrush)
	} else {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, occAlwRR, pillBrush)
		b := borderBrush
		if w.hovered == settingsTargetOccAlways {
			b = accentBrush
		}
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, occAlwRR, b, 1.0)
		win32.ID2D1DeviceContextDrawText(context, "نمایش خودکار", btnFmt, occAlwRF, textBrush)
	}
	w.hits = append(w.hits, settingsHitRect{target: settingsTargetOccAlways, rect: rectFToWin32(occAlwRF)})

	occClkRF := win32.D2D1RectF{Left: left, Top: y, Right: left + halfW, Bottom: y + modeH}
	occClkRR := win32.D2D1RoundedRect{Rect: occClkRF, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
	if occMode == "on_click" {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, occClkRR, accentBrush)
		win32.ID2D1DeviceContextDrawText(context, "نمایش با کلیک", btnFmt, occClkRF, accentTextBrush)
	} else {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, occClkRR, pillBrush)
		b := borderBrush
		if w.hovered == settingsTargetOccOnClick {
			b = accentBrush
		}
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, occClkRR, b, 1.0)
		win32.ID2D1DeviceContextDrawText(context, "نمایش با کلیک", btnFmt, occClkRF, textBrush)
	}
	w.hits = append(w.hits, settingsHitRect{target: settingsTargetOccOnClick, rect: rectFToWin32(occClkRF)})
	y += modeH + 6.0*s

	// Layout order in Today popover
	win32.ID2D1DeviceContextDrawText(context, "ترتیب نمایش در تاریخ امروز", sectionFmt,
		win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 17.0*s}, mutedBrush)
	y += 19.0 * s

	layoutOrder := calendar.NormalizePopoverLayoutOrder(cfg.PopoverLayoutOrder)
	ordEvRF := win32.D2D1RectF{Left: right - halfW, Top: y, Right: right, Bottom: y + modeH}
	ordEvRR := win32.D2D1RoundedRect{Rect: ordEvRF, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
	if layoutOrder == "events_top" {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, ordEvRR, accentBrush)
		win32.ID2D1DeviceContextDrawText(context, "رویدادها بالا", btnFmt, ordEvRF, accentTextBrush)
	} else {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, ordEvRR, pillBrush)
		b := borderBrush
		if w.hovered == settingsTargetOrderEventsTop {
			b = accentBrush
		}
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, ordEvRR, b, 1.0)
		win32.ID2D1DeviceContextDrawText(context, "رویدادها بالا", btnFmt, ordEvRF, textBrush)
	}
	w.hits = append(w.hits, settingsHitRect{target: settingsTargetOrderEventsTop, rect: rectFToWin32(ordEvRF)})

	ordDtRF := win32.D2D1RectF{Left: left, Top: y, Right: left + halfW, Bottom: y + modeH}
	ordDtRR := win32.D2D1RoundedRect{Rect: ordDtRF, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
	if layoutOrder == "dates_top" {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, ordDtRR, accentBrush)
		win32.ID2D1DeviceContextDrawText(context, "تاریخ‌ها بالا", btnFmt, ordDtRF, accentTextBrush)
	} else {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, ordDtRR, pillBrush)
		b := borderBrush
		if w.hovered == settingsTargetOrderDatesTop {
			b = accentBrush
		}
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, ordDtRR, b, 1.0)
		win32.ID2D1DeviceContextDrawText(context, "تاریخ‌ها بالا", btnFmt, ordDtRF, textBrush)
	}
	w.hits = append(w.hits, settingsHitRect{target: settingsTargetOrderDatesTop, rect: rectFToWin32(ordDtRF)})
	y += modeH + 6.0*s

	// Global hotkey cycle pill
	hkLabel := cfg.Hotkey
	if hkLabel == "" {
		hkLabel = calendar.DefaultHotkey
	}
	hkBtnW := 150.0 * s
	hkRF := win32.D2D1RectF{Left: left, Top: y, Right: left + hkBtnW, Bottom: y + 26.0*s}
	hkRR := win32.D2D1RoundedRect{Rect: hkRF, RadiusX: 8.0 * s, RadiusY: 8.0 * s}
	win32.ID2D1DeviceContextFillRoundedRectangle(context, hkRR, pillBrush)
	hkb := borderBrush
	if w.hovered == settingsTargetCycleHotkey {
		hkb = accentBrush
	}
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, hkRR, hkb, 1.0)
	win32.ID2D1DeviceContextDrawText(context, hkLabel, btnFmt, hkRF, accentBrush)
	win32.ID2D1DeviceContextDrawText(context, "کلید میانبر سراسری (تغییر با کلیک)", itemFmt,
		win32.D2D1RectF{Left: left + hkBtnW + 8.0*s, Top: y, Right: right, Bottom: y + 26.0*s}, textBrush)
	w.hits = append(w.hits, settingsHitRect{target: settingsTargetCycleHotkey, rect: rectFToWin32(hkRF)})
	y += 30.0 * s

	// Taskbar date mode
	win32.ID2D1DeviceContextDrawText(context, "نمایش تاریخ در تسکبار", sectionFmt,
		win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 17.0*s}, mutedBrush)
	y += 19.0 * s

	tbMode := calendar.NormalizeTaskbarDateMode(cfg.TaskbarDateMode)
	thirdW := (right - left - gap*2.0) / 3.0
	type tbChip struct {
		id     string
		label  string
		target settingsTarget
	}
	for i, tc := range []tbChip{
		{"jalali", "تسکبار", settingsTargetTaskbarJalali},
		{"over_clock", "ساعت و تاریخ شمسی", settingsTargetTaskbarOverClock},
		{"windows", "پیش‌فرض ویندوز", settingsTargetTaskbarWindows},
	} {
		tx1 := right - float32(i+1)*thirdW - float32(i)*gap
		rf := win32.D2D1RectF{Left: tx1, Top: y, Right: tx1 + thirdW, Bottom: y + modeH}
		rr := win32.D2D1RoundedRect{Rect: rf, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
		if tbMode == tc.id {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, accentBrush)
			win32.ID2D1DeviceContextDrawText(context, tc.label, btnFmt, rf, accentTextBrush)
		} else {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, pillBrush)
			b := borderBrush
			if w.hovered == tc.target {
				b = accentBrush
			}
			win32.ID2D1DeviceContextDrawRoundedRectangle(context, rr, b, 1.0)
			win32.ID2D1DeviceContextDrawText(context, tc.label, btnFmt, rf, textBrush)
		}
		w.hits = append(w.hits, settingsHitRect{target: tc.target, rect: rectFToWin32(rf)})
	}
	y += modeH + 5.0*s

	badgeBtnRF := win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 25.0*s}
	badgeBtnRR := win32.D2D1RoundedRect{Rect: badgeBtnRF, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
	win32.ID2D1DeviceContextFillRoundedRectangle(context, badgeBtnRR, pillBrush)
	bb := borderBrush
	if w.hovered == settingsTargetOpenBadgeSettings {
		bb = accentBrush
	}
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, badgeBtnRR, bb, 1.0)
	win32.ID2D1DeviceContextDrawText(context, "تنظیم جایگاه، اندازه و ظاهر تاریخ تسکبار ◀", btnFmt, badgeBtnRF, accentBrush)
	w.hits = append(w.hits, settingsHitRect{target: settingsTargetOpenBadgeSettings, rect: rectFToWin32(badgeBtnRF)})
	y += 29.0 * s

	// Refresh cache + Reset settings row
	y += 3.0 * s
	refRF := win32.D2D1RectF{Left: right - halfW, Top: y, Right: right, Bottom: y + 28.0*s}
	refRR := win32.D2D1RoundedRect{Rect: refRF, RadiusX: 8.0 * s, RadiusY: 8.0 * s}
	win32.ID2D1DeviceContextFillRoundedRectangle(context, refRR, pillBrush)
	rb := borderBrush
	refTextBrush := accentBrush
	refLabel := "بروزرسانی مناسبت‌ها"
	if win32.GetTickCount64() < w.refreshFeedbackUntil {
		rb = okBrush
		refTextBrush = okBrush
		refLabel = "✓ در حال بروزرسانی..."
	} else if w.hovered == settingsTargetRefreshCache {
		rb = accentBrush
	}
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, refRR, rb, 1.0)
	win32.ID2D1DeviceContextDrawText(context, refLabel, btnFmt, refRF, refTextBrush)
	w.hits = append(w.hits, settingsHitRect{
		target: settingsTargetRefreshCache,
		rect:   rectFToWin32(refRF),
	})

	rstRF := win32.D2D1RectF{Left: left, Top: y, Right: left + halfW, Bottom: y + 28.0*s}
	rstRR := win32.D2D1RoundedRect{Rect: rstRF, RadiusX: 8.0 * s, RadiusY: 8.0 * s}
	win32.ID2D1DeviceContextFillRoundedRectangle(context, rstRR, pillBrush)
	rstB := borderBrush
	rstText := mutedBrush
	if w.hovered == settingsTargetResetSettings {
		rstB = hoverBrush
		rstText = hoverBrush
	}
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, rstRR, rstB, 1.0)
	win32.ID2D1DeviceContextDrawText(context, "بازگردانی پیش‌فرض", btnFmt, rstRF, rstText)
	w.hits = append(w.hits, settingsHitRect{
		target: settingsTargetResetSettings,
		rect:   rectFToWin32(rstRF),
	})

	if win32.FAILED(win32.ID2D1DeviceContextEndDraw(context)) {
		return false
	}
	return w.surface.Present()
}

func (w *SettingsWindow) hitTest(screenPt win32.POINT) settingsTarget {
	if w.hwnd == 0 {
		return settingsTargetNone
	}
	pt := screenPt
	if !win32.ScreenToClient(w.hwnd, &pt) {
		return settingsTargetNone
	}
	for _, h := range w.hits {
		if win32.PtInRect(h.rect, pt) {
			return h.target
		}
	}
	return settingsTargetNone
}

func (w *SettingsWindow) handleMessage(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case win32.WM_MOUSEACTIVATE:
		if w.hasAvoidRect {
			return win32.MA_NOACTIVATE
		}
		return win32.MA_ACTIVATE
	case win32.WM_ACTIVATE:
		if win32.LOWORD(wParam) == win32.WA_INACTIVE {
			w.Hide()
		}
		return 0
	case win32.WM_MOUSEMOVE:
		var pt win32.POINT
		win32.GetCursorPos(&pt)
		hit := w.hitTest(pt)
		if hit != w.hovered {
			w.hovered = hit
			w.render()
			w.motion.ApplyFrame(w.motion.Alpha(), 0)
		}
		cid := uintptr(win32.IDC_ARROW)
		if hit != settingsTargetNone {
			cid = win32.IDC_HAND
		}
		win32.SetCursor(win32.LoadCursor(0, cid))
		return 0
	case win32.WM_SETCURSOR:
		return 1
	case win32.WM_LBUTTONDOWN:
		var pt win32.POINT
		win32.GetCursorPos(&pt)
		switch w.hitTest(pt) {
		case settingsTargetClose:
			w.closeWithCallback()
		case settingsTargetThemeAuto:
			w.applyTheme("auto")
		case settingsTargetThemeCream:
			w.applyTheme("cream")
		case settingsTargetThemeDark:
			w.applyTheme("dark")
		case settingsTargetThemeOcean:
			w.applyTheme("ocean")
		case settingsTargetThemeEmerald:
			w.applyTheme("emerald")
		case settingsTargetThemeCustom:
			calendar.EnsureThemeFile(graphics.DefaultThemeJSON())
			w.applyTheme("custom")
		case settingsTargetEditThemeFile:
			p := calendar.EnsureThemeFile(graphics.DefaultThemeJSON())
			if p != "" {
				win32.ShellExecuteOpen(p, "", win32.SW_SHOW)
			}
		case settingsTargetToggleHover:
			w.updateConfig(func(c *calendar.Config) { c.HoverPopoverEnabled = !c.HoverPopoverEnabled })
		case settingsTargetModeHover:
			w.updateConfig(func(c *calendar.Config) { c.TriggerMode = "hover" })
		case settingsTargetModeCtrlHover:
			w.updateConfig(func(c *calendar.Config) { c.TriggerMode = "ctrl_hover" })
		case settingsTargetModeMiddleClick:
			w.updateConfig(func(c *calendar.Config) { c.TriggerMode = "middle_click" })
		case settingsTargetModeShortcutOnly:
			w.updateConfig(func(c *calendar.Config) { c.TriggerMode = "shortcut_only" })
		case settingsTargetDelay0:
			w.updateConfig(func(c *calendar.Config) { c.HoverDelayMs = 0 })
		case settingsTargetDelay120:
			w.updateConfig(func(c *calendar.Config) { c.HoverDelayMs = 120 })
		case settingsTargetDelay250:
			w.updateConfig(func(c *calendar.Config) { c.HoverDelayMs = 250 })
		case settingsTargetDelay450:
			w.updateConfig(func(c *calendar.Config) { c.HoverDelayMs = 450 })
		case settingsTargetFont90:
			w.updateConfig(func(c *calendar.Config) { c.FontScale = 90 })
		case settingsTargetFont100:
			w.updateConfig(func(c *calendar.Config) { c.FontScale = 100 })
		case settingsTargetFont115:
			w.updateConfig(func(c *calendar.Config) { c.FontScale = 115 })
		case settingsTargetFont130:
			w.updateConfig(func(c *calendar.Config) { c.FontScale = 130 })
		case settingsTargetOccAlways:
			w.updateConfig(func(c *calendar.Config) { c.PopoverOccasionsMode = "always" })
		case settingsTargetOccOnClick:
			w.updateConfig(func(c *calendar.Config) { c.PopoverOccasionsMode = "on_click" })
		case settingsTargetOrderEventsTop:
			w.updateConfig(func(c *calendar.Config) { c.PopoverLayoutOrder = "events_top" })
		case settingsTargetOrderDatesTop:
			w.updateConfig(func(c *calendar.Config) { c.PopoverLayoutOrder = "dates_top" })
		case settingsTargetCycleHotkey:
			w.updateConfig(func(c *calendar.Config) {
				presets := []string{"Ctrl+Shift+J", "Ctrl+Alt+J", "Alt+Shift+Z", "Ctrl+Shift+D"}
				idx := 0
				for i, p := range presets {
					if p == c.Hotkey {
						idx = (i + 1) % len(presets)
						break
					}
				}
				c.Hotkey = presets[idx]
			})
		case settingsTargetTaskbarOverClock:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateMode = "over_clock" })
		case settingsTargetTaskbarWindows:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateMode = "windows" })
		case settingsTargetTaskbarJalali:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateMode = "jalali" })
		case settingsTargetOpenBadgeSettings:
			if w.onOpenBadgeSettings != nil {
				w.onOpenBadgeSettings()
			}
		case settingsTargetRefreshCache:
			if w.onRefreshAll != nil {
				w.onRefreshAll()
			}
			w.refreshFeedbackUntil = win32.GetTickCount64() + 1800
			win32.SetTimer(hwnd, settingsFeedbackTimerID, 120)
			w.render()
			w.motion.ApplyFrame(w.motion.Alpha(), 0)
		case settingsTargetResetSettings:
			cfg := calendar.ResetConfig(graphics.DefaultThemeJSON())
			if w.onThemeChange != nil {
				w.onThemeChange(cfg.Theme)
			}
			if w.onConfigChange != nil {
				w.onConfigChange(cfg)
			}
			w.render()
			w.motion.ApplyFrame(w.motion.Alpha(), 0)
		}
		return 0
	case win32.WM_KEYDOWN:
		if wParam == win32.VK_ESCAPE {
			w.closeWithCallback()
		}
		return 0
	case win32.WM_TIMER:
		if wParam == settingsFeedbackTimerID {
			if win32.GetTickCount64() >= w.refreshFeedbackUntil {
				win32.KillTimer(hwnd, settingsFeedbackTimerID)
				w.refreshFeedbackUntil = 0
				w.render()
				w.motion.ApplyFrame(w.motion.Alpha(), 0)
			}
			return 0
		}
		if wParam == settingsAnimTimerID {
			if !w.motion.IsAnimating() {
				w.stopAnimationTimer()
				return 0
			}
			if w.motion.Tick() {
				if w.motion.Phase() == graphics.PhaseHidden {
					win32.ShowWindow(w.hwnd, win32.SW_HIDE)
				}
				w.stopAnimationTimer()
			}
			return 0
		}
	case win32.WM_NCHITTEST, win32.WM_ERASEBKGND:
		return win32.HTCLIENT
	case win32.WM_PAINT:
		win32.ValidateRect(hwnd)
		return 0
	case win32.WM_DESTROY:
		w.stopAnimationTimer()
		return 0
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}

func (w *SettingsWindow) updateConfig(mut func(*calendar.Config)) {
	cfg := calendar.LoadConfig()
	mut(&cfg)
	calendar.SaveConfig(cfg)
	if w.onConfigChange != nil {
		w.onConfigChange(cfg)
	}
	w.render()
	w.motion.ApplyFrame(w.motion.Alpha(), 0)
}

func (w *SettingsWindow) applyTheme(name string) {
	if w.onThemeChange != nil {
		w.onThemeChange(name)
	}
	w.render()
	w.motion.ApplyFrame(w.motion.Alpha(), 0)
}

func (w *SettingsWindow) startAnimationTimer() {
	if w.hwnd != 0 {
		win32.SetTimer(w.hwnd, settingsAnimTimerID, settingsAnimInterval)
	}
}

func (w *SettingsWindow) stopAnimationTimer() {
	if w.hwnd != 0 {
		win32.KillTimer(w.hwnd, settingsAnimTimerID)
	}
}
