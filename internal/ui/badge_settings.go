package ui

import (
	"strconv"
	"sync"
	"syscall"
	"unsafe"

	"sezji/internal/calendar"
	"sezji/internal/graphics"
	"sezji/internal/win32"
)

const (
	badgeSettingsClassName = "SezjiBadgeSettingsWindow"
	badgeSettingsAnimTimer = 1
)

type badgeSettingsTarget int

const (
	bsTargetNone badgeSettingsTarget = iota
	bsTargetBack
	bsTargetStyleInline
	bsTargetStylePill
	bsTargetPosLeft
	bsTargetPosOverDate
	bsTargetPosRight
	bsTargetOffsetMinus
	bsTargetOffsetXReset
	bsTargetOffsetPlus
	bsTargetOffsetDown
	bsTargetOffsetYReset
	bsTargetOffsetUp
	bsTargetFontMinus
	bsTargetFontReset
	bsTargetFontPlus
	bsTargetPadMinus
	bsTargetPadReset
	bsTargetPadPlus
	bsTargetTransparent
	bsTargetColorAuto
	bsTargetColorWhite
	bsTargetColorBlack
	bsTargetColorGold
	bsTargetColorBlue
	bsTargetClickPopover
	bsTargetClickPassthrough
)

type badgeSettingsHit struct {
	target badgeSettingsTarget
	rect   win32.RECT
}

var (
	bsMu        sync.RWMutex
	bsInstances = map[uintptr]*BadgeSettingsWindow{}
	bsNextID    uintptr
	bsWndProcCB = syscall.NewCallback(badgeSettingsWndProc)
)

func badgeSettingsWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	id := win32.GetWindowLongPtr(hwnd, win32.GWLP_USERDATA)
	if msg == win32.WM_NCCREATE {
		cs := (*win32.CREATESTRUCTW)(unsafe.Pointer(lParam))
		if cs != nil {
			id = cs.LpCreateParams
			win32.SetWindowLongPtr(hwnd, win32.GWLP_USERDATA, id)
		}
	}
	if id != 0 {
		bsMu.RLock()
		self := bsInstances[id]
		bsMu.RUnlock()
		if self != nil {
			return self.handleMessage(hwnd, msg, wParam, lParam)
		}
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}

type BadgeSettingsWindow struct {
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

	hits    []badgeSettingsHit
	hovered badgeSettingsTarget

	onConfigChange func(calendar.Config)
	onBack         func()
	slideDistance  int
}

func NewBadgeSettingsWindow() *BadgeSettingsWindow {
	return &BadgeSettingsWindow{
		motion:        graphics.NewCardMotion(),
		dpi:           96,
		radius:        16.0,
		scale:         1.0,
		slideDistance: 8,
	}
}

func (w *BadgeSettingsWindow) SetCallbacks(onConfigChange func(calendar.Config)) {
	w.onConfigChange = onConfigChange
}

func (w *BadgeSettingsWindow) SetAvoidRect(rect win32.RECT, active bool) {
	w.avoidRect = rect
	w.hasAvoidRect = active
}

func (w *BadgeSettingsWindow) IsVisible() bool {
	return w.hwnd != 0 && w.motion.IsVisible()
}

func (w *BadgeSettingsWindow) ScreenRect(rect *win32.RECT) bool {
	if w.hwnd == 0 || !win32.IsWindow(w.hwnd) || !win32.IsWindowVisible(w.hwnd) {
		return false
	}
	return win32.GetWindowRect(w.hwnd, rect)
}

func (w *BadgeSettingsWindow) Create(device *graphics.Device, instance uintptr) bool {
	if w.hwnd != 0 {
		return true
	}
	w.device = device
	w.instance = instance

	wc := win32.WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(win32.WNDCLASSEXW{})),
		Style:         win32.CS_HREDRAW | win32.CS_VREDRAW,
		LpfnWndProc:   bsWndProcCB,
		HInstance:     instance,
		HCursor:       win32.LoadCursor(0, win32.IDC_ARROW),
		LpszClassName: win32.UTF16Ptr(badgeSettingsClassName),
	}
	atom, errno := win32.RegisterClassEx(&wc)
	if atom == 0 && errno != win32.ERROR_CLASS_ALREADY_EXISTS {
		w.Destroy()
		return false
	}
	w.classRegistered = true

	bsMu.Lock()
	bsNextID++
	w.id = bsNextID
	bsInstances[w.id] = w
	bsMu.Unlock()

	w.hwnd = win32.CreateWindowEx(
		win32.WS_EX_NOREDIRECTIONBITMAP|win32.WS_EX_TOOLWINDOW|win32.WS_EX_TOPMOST,
		badgeSettingsClassName, "", win32.WS_POPUP,
		0, 0, 0, 0, 0, 0, instance, w.id,
	)
	if w.hwnd == 0 || !w.surface.Initialize(device) || !w.surface.BindWindow(w.hwnd) {
		w.Destroy()
		return false
	}
	w.motion.Attach(device.CompositionDevice(), w.surface.Visual(), w.surface.Effects())
	return true
}

func (w *BadgeSettingsWindow) Destroy() {
	if w.hwnd != 0 {
		win32.KillTimer(w.hwnd, badgeSettingsAnimTimer)
		win32.DestroyWindow(w.hwnd)
		w.hwnd = 0
	}
	w.motion.HideNow()
	if w.id != 0 {
		bsMu.Lock()
		delete(bsInstances, w.id)
		bsMu.Unlock()
		w.id = 0
	}
	w.surface.Shutdown()
	if w.classRegistered && w.instance != 0 {
		win32.UnregisterClass(badgeSettingsClassName, w.instance)
		w.classRegistered = false
	}
	w.device = nil
}

func (w *BadgeSettingsWindow) Show(owner uintptr, anchor, monitor win32.RECT, dpi uint32, onBack func()) bool {
	if w.hwnd == 0 {
		return false
	}
	w.owner = owner
	w.anchor = anchor
	w.monitor = monitor
	w.dpi = dpi
	w.onBack = onBack
	w.hovered = bsTargetNone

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
	win32.SetTimer(w.hwnd, badgeSettingsAnimTimer, 15)
	return true
}

func (w *BadgeSettingsWindow) Hide() {
	if !w.motion.IsVisible() {
		return
	}
	if w.hwnd != 0 {
		win32.KillTimer(w.hwnd, badgeSettingsAnimTimer)
	}
	w.motion.HideNow()
	if w.hwnd != 0 {
		win32.ShowWindow(w.hwnd, win32.SW_HIDE)
	}
	w.hovered = bsTargetNone
}

func (w *BadgeSettingsWindow) EnsureTopMost() {
	if w.hwnd == 0 || !w.motion.IsVisible() || !win32.IsWindowVisible(w.hwnd) {
		return
	}
	win32.SetWindowPos(w.hwnd, win32.HWND_TOPMOST, 0, 0, 0, 0,
		win32.SWP_NOMOVE|win32.SWP_NOSIZE|win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
}

func (w *BadgeSettingsWindow) render() bool {
	context := w.surface.Context()
	dwrite := w.device.TextFactory()
	if context == 0 || dwrite == 0 {
		return false
	}
	dpi := w.dpi
	if dpi == 0 {
		dpi = 96
	}
	s := (float32(dpi) / 96.0) * graphics.FontScale()
	const baseBodyH = float32(432.0)
	if monH := int(w.monitor.Bottom - w.monitor.Top); monH > 200 {
		maxWinH := float32(monH - 16)
		if (baseBodyH+16.0)*s > maxWinH {
			s = maxWinH / (baseBodyH + 16.0)
		}
	}
	w.scale = s
	w.slideDistance = roundInt(8.0 * s)

	margin := roundInt(8.0 * s)
	pad := roundInt(14.0 * s)
	bodyW := roundInt(346.0 * s)
	bodyH := roundInt(baseBodyH * s)
	radius := 16.0 * s

	var titleFmt, sectionFmt, btnFmt, itemFmt uintptr
	defer func() {
		win32.ComRelease(&titleFmt)
		win32.ComRelease(&sectionFmt)
		win32.ComRelease(&btnFmt)
		win32.ComRelease(&itemFmt)
	}()
	titleFmt = w.device.CreateTextFormat(14.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	sectionFmt = w.device.CreateTextFormat(11.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	btnFmt = w.device.CreateTextFormat(11.0*s, win32.DWRITE_TEXT_ALIGNMENT_CENTER, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	itemFmt = w.device.CreateTextFormat(11.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	if titleFmt == 0 || sectionFmt == 0 || btnFmt == 0 || itemFmt == 0 {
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

	bodyRect := win32.D2D1RectF{Left: float32(w.bodyLeft), Top: float32(w.bodyTop), Right: float32(w.bodyLeft + w.bodyWidth), Bottom: float32(w.bodyTop + w.bodyHeight)}
	bodyShape := win32.D2D1RoundedRect{Rect: bodyRect, RadiusX: w.radius, RadiusY: w.radius}
	bodyBrush := graphics.CreateCardBrush(context, bodyRect)
	if bodyBrush == 0 {
		win32.ID2D1DeviceContextEndDraw(context)
		return false
	}
	defer win32.ComRelease(&bodyBrush)

	th := graphics.CurrentTheme()
	var borderBrush, textBrush, mutedBrush, accentBrush, accentTextBrush, sepBrush, pillBrush, okBrush uintptr
	defer func() {
		win32.ComRelease(&borderBrush)
		win32.ComRelease(&textBrush)
		win32.ComRelease(&mutedBrush)
		win32.ComRelease(&accentBrush)
		win32.ComRelease(&accentTextBrush)
		win32.ComRelease(&sepBrush)
		win32.ComRelease(&pillBrush)
		win32.ComRelease(&okBrush)
	}()
	if win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Border, &borderBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Text, &textBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Muted, &mutedBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Accent, &accentBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.AccentText, &accentTextBrush)) ||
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
	gap := 6.0 * s

	// Header
	backW := float32(roundInt(60.0 * s))
	backH := float32(roundInt(26.0 * s))
	backRF := win32.D2D1RectF{Left: left, Top: y, Right: left + backW, Bottom: y + backH}
	backRR := win32.D2D1RoundedRect{Rect: backRF, RadiusX: 8.0 * s, RadiusY: 8.0 * s}
	win32.ID2D1DeviceContextFillRoundedRectangle(context, backRR, pillBrush)
	bb := borderBrush
	if w.hovered == bsTargetBack {
		bb = accentBrush
	}
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, backRR, bb, 1.0)
	win32.ID2D1DeviceContextDrawText(context, "بازگشت", btnFmt, backRF, accentBrush)
	w.hits = append(w.hits, badgeSettingsHit{target: bsTargetBack, rect: rectFToWin32(backRF)})

	win32.ID2D1DeviceContextDrawText(context, "جایگاه و ظاهر تاریخ تسکبار", titleFmt,
		win32.D2D1RectF{Left: left + backW + 8.0*s, Top: y, Right: right, Bottom: y + backH}, textBrush)
	y += backH + 10.0*s
	win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: left, Y: y}, win32.D2D1Point2F{X: right, Y: y}, sepBrush, 1.0)
	y += 12.0 * s

	cfg := calendar.LoadConfig()
	halfW := (right - left - gap) * 0.5

	// Style selector: Inline vs Floating Pill
	tbStyle := calendar.NormalizeTaskbarDateStyle(cfg.TaskbarDateStyle)
	inlRF := win32.D2D1RectF{Left: right - halfW, Top: y, Right: right, Bottom: y + 26.0*s}
	inlRR := win32.D2D1RoundedRect{Rect: inlRF, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
	if tbStyle == "inline" {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, inlRR, accentBrush)
		win32.ID2D1DeviceContextDrawText(context, "هم‌تراز تسکبار (پیش‌فرض)", btnFmt, inlRF, accentTextBrush)
	} else {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, inlRR, pillBrush)
		b := borderBrush
		if w.hovered == bsTargetStyleInline {
			b = accentBrush
		}
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, inlRR, b, 1.0)
		win32.ID2D1DeviceContextDrawText(context, "هم‌تراز تسکبار (پیش‌فرض)", btnFmt, inlRF, textBrush)
	}
	w.hits = append(w.hits, badgeSettingsHit{target: bsTargetStyleInline, rect: rectFToWin32(inlRF)})

	pilRF := win32.D2D1RectF{Left: left, Top: y, Right: left + halfW, Bottom: y + 26.0*s}
	pilRR := win32.D2D1RoundedRect{Rect: pilRF, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
	if tbStyle == "pill" {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, pilRR, accentBrush)
		win32.ID2D1DeviceContextDrawText(context, "کپسول شناور (مدل قبلی)", btnFmt, pilRF, accentTextBrush)
	} else {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, pilRR, pillBrush)
		b := borderBrush
		if w.hovered == bsTargetStylePill {
			b = accentBrush
		}
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, pilRR, b, 1.0)
		win32.ID2D1DeviceContextDrawText(context, "کپسول شناور (مدل قبلی)", btnFmt, pilRF, textBrush)
	}
	w.hits = append(w.hits, badgeSettingsHit{target: bsTargetStylePill, rect: rectFToWin32(pilRF)})
	y += 32.0 * s

	tbPos := calendar.NormalizeTaskbarDatePos(cfg.TaskbarDatePos)
	posW := (right - left - gap*2.0) / 3.0
	type posChip struct {
		id     string
		label  string
		target badgeSettingsTarget
	}
	for i, pc := range []posChip{
		{"left", "چپ ساعت", bsTargetPosLeft},
		{"over_date", "روی تاریخ", bsTargetPosOverDate},
		{"right", "راست ساعت", bsTargetPosRight},
	} {
		px1 := right - float32(i+1)*posW - float32(i)*gap
		rf := win32.D2D1RectF{Left: px1, Top: y, Right: px1 + posW, Bottom: y + 26.0*s}
		rr := win32.D2D1RoundedRect{Rect: rf, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
		if tbPos == pc.id {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, accentBrush)
			win32.ID2D1DeviceContextDrawText(context, pc.label, btnFmt, rf, accentTextBrush)
		} else {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, pillBrush)
			b := borderBrush
			if w.hovered == pc.target {
				b = accentBrush
			}
			win32.ID2D1DeviceContextDrawRoundedRectangle(context, rr, b, 1.0)
			win32.ID2D1DeviceContextDrawText(context, pc.label, btnFmt, rf, textBrush)
		}
		w.hits = append(w.hits, badgeSettingsHit{target: pc.target, rect: rectFToWin32(rf)})
	}
	y += 32.0 * s

	nudgeBtnW := 56.0 * s
	nudgeMidW := right - left - nudgeBtnW*2.0 - gap*2.0
	drawSmallBtn := func(rf win32.D2D1RectF, label string, target badgeSettingsTarget) {
		rr := win32.D2D1RoundedRect{Rect: rf, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
		win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, pillBrush)
		b := borderBrush
		if w.hovered == target {
			b = accentBrush
		}
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, rr, b, 1.0)
		win32.ID2D1DeviceContextDrawText(context, label, btnFmt, rf, textBrush)
		w.hits = append(w.hits, badgeSettingsHit{target: target, rect: rectFToWin32(rf)})
	}

	drawNudgeRow := func(lLabel string, lTarget badgeSettingsTarget, midLabel string, mTarget badgeSettingsTarget, rLabel string, rTarget badgeSettingsTarget) {
		drawSmallBtn(win32.D2D1RectF{Left: left, Top: y, Right: left + nudgeBtnW, Bottom: y + 24.0*s}, lLabel, lTarget)
		drawSmallBtn(win32.D2D1RectF{Left: left + nudgeBtnW + gap, Top: y, Right: left + nudgeBtnW + gap + nudgeMidW, Bottom: y + 24.0*s}, midLabel, mTarget)
		drawSmallBtn(win32.D2D1RectF{Left: right - nudgeBtnW, Top: y, Right: right, Bottom: y + 24.0*s}, rLabel, rTarget)
		y += 29.0 * s
	}

	drawNudgeRow("◀ چپ", bsTargetOffsetMinus, "افقی: "+calendar.ToPersianDigits(strconv.Itoa(cfg.TaskbarDateOffsetX)), bsTargetOffsetXReset, "راست ▶", bsTargetOffsetPlus)
	drawNudgeRow("▼ پایین", bsTargetOffsetDown, "عمودی: "+calendar.ToPersianDigits(strconv.Itoa(cfg.TaskbarDateOffsetY)), bsTargetOffsetYReset, "▲ بالا", bsTargetOffsetUp)

	tbFont := cfg.TaskbarDateFontScale
	if tbFont < 80 || tbFont > 150 {
		tbFont = 100
	}
	drawNudgeRow("− کوچک", bsTargetFontMinus, "فونت: "+calendar.ToPersianDigits(strconv.Itoa(tbFont))+"٪", bsTargetFontReset, "+ بزرگ", bsTargetFontPlus)

	tbPad := cfg.TaskbarDatePadding
	if tbPad < 2 || tbPad > 24 {
		tbPad = 6
	}
	drawNudgeRow("− کم", bsTargetPadMinus, "پدینگ: "+calendar.ToPersianDigits(strconv.Itoa(tbPad)), bsTargetPadReset, "+ زیاد", bsTargetPadPlus)

	y += 4.0 * s
	win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: left, Y: y}, win32.D2D1Point2F{X: right, Y: y}, sepBrush, 1.0)
	y += 10.0 * s

	// Transparent toggle
	pillW := 68.0 * s
	trRF := win32.D2D1RectF{Left: left, Top: y, Right: left + pillW, Bottom: y + 26.0*s}
	trRR := win32.D2D1RoundedRect{Rect: trRF, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
	if cfg.TaskbarDateTransparent {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, trRR, okBrush)
		win32.ID2D1DeviceContextDrawText(context, "فعال", btnFmt, trRF, accentTextBrush)
	} else {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, trRR, pillBrush)
		tb := borderBrush
		if w.hovered == bsTargetTransparent {
			tb = accentBrush
		}
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, trRR, tb, 1.0)
		win32.ID2D1DeviceContextDrawText(context, "غیرفعال", btnFmt, trRF, mutedBrush)
	}
	win32.ID2D1DeviceContextDrawText(context, "پس‌زمینه شفاف (بدون کادر)", itemFmt,
		win32.D2D1RectF{Left: left + pillW + 10.0*s, Top: y, Right: right, Bottom: y + 26.0*s}, textBrush)
	w.hits = append(w.hits, badgeSettingsHit{target: bsTargetTransparent, rect: rectFToWin32(trRF)})
	y += 32.0 * s

	// Badge text color
	win32.ID2D1DeviceContextDrawText(context, "رنگ متن تاریخ", sectionFmt,
		win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 18.0*s}, mutedBrush)
	y += 21.0 * s

	curColor := cfg.TaskbarDateColor
	if curColor == "" {
		curColor = "auto"
	}
	type colorOpt struct {
		val    string
		label  string
		target badgeSettingsTarget
	}
	colorOpts := []colorOpt{
		{"auto", "خودکار", bsTargetColorAuto},
		{"#FFFFFF", "سفید", bsTargetColorWhite},
		{"#1A1A1A", "مشکی", bsTargetColorBlack},
		{"#E5A952", "طلایی", bsTargetColorGold},
		{"#4DA3FF", "آبی", bsTargetColorBlue},
	}
	colW := (right - left - gap*4.0) / 5.0
	for i, co := range colorOpts {
		cx1 := right - float32(i+1)*colW - float32(i)*gap
		rf := win32.D2D1RectF{Left: cx1, Top: y, Right: cx1 + colW, Bottom: y + 24.0*s}
		rr := win32.D2D1RoundedRect{Rect: rf, RadiusX: 6.0 * s, RadiusY: 6.0 * s}
		if curColor == co.val {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, accentBrush)
			win32.ID2D1DeviceContextDrawText(context, co.label, btnFmt, rf, accentTextBrush)
		} else {
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, pillBrush)
			b := borderBrush
			if w.hovered == co.target {
				b = accentBrush
			}
			win32.ID2D1DeviceContextDrawRoundedRectangle(context, rr, b, 1.0)
			win32.ID2D1DeviceContextDrawText(context, co.label, btnFmt, rf, textBrush)
		}
		w.hits = append(w.hits, badgeSettingsHit{target: co.target, rect: rectFToWin32(rf)})
	}
	y += 30.0 * s

	// Click action
	win32.ID2D1DeviceContextDrawText(context, "عملکرد کلیک روی تاریخ تسکبار", sectionFmt,
		win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 18.0*s}, mutedBrush)
	y += 22.0 * s

	clickAct := calendar.NormalizeTaskbarDateClickAction(cfg.TaskbarDateClickAction)
	popRF := win32.D2D1RectF{Left: right - halfW, Top: y, Right: right, Bottom: y + 26.0*s}
	popRR := win32.D2D1RoundedRect{Rect: popRF, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
	if clickAct == "popover" {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, popRR, accentBrush)
		win32.ID2D1DeviceContextDrawText(context, "نمایش تاریخ امروز", btnFmt, popRF, accentTextBrush)
	} else {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, popRR, pillBrush)
		b := borderBrush
		if w.hovered == bsTargetClickPopover {
			b = accentBrush
		}
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, popRR, b, 1.0)
		win32.ID2D1DeviceContextDrawText(context, "نمایش تاریخ امروز", btnFmt, popRF, textBrush)
	}
	w.hits = append(w.hits, badgeSettingsHit{target: bsTargetClickPopover, rect: rectFToWin32(popRF)})

	passRF := win32.D2D1RectF{Left: left, Top: y, Right: left + halfW, Bottom: y + 26.0*s}
	passRR := win32.D2D1RoundedRect{Rect: passRF, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
	if clickAct == "passthrough" {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, passRR, accentBrush)
		win32.ID2D1DeviceContextDrawText(context, "عبور کلیک به تسکبار", btnFmt, passRF, accentTextBrush)
	} else {
		win32.ID2D1DeviceContextFillRoundedRectangle(context, passRR, pillBrush)
		b := borderBrush
		if w.hovered == bsTargetClickPassthrough {
			b = accentBrush
		}
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, passRR, b, 1.0)
		win32.ID2D1DeviceContextDrawText(context, "عبور کلیک به تسکبار", btnFmt, passRF, textBrush)
	}
	w.hits = append(w.hits, badgeSettingsHit{target: bsTargetClickPassthrough, rect: rectFToWin32(passRF)})

	if win32.FAILED(win32.ID2D1DeviceContextEndDraw(context)) {
		return false
	}
	return w.surface.Present()
}

func (w *BadgeSettingsWindow) hitTest(screenPt win32.POINT) badgeSettingsTarget {
	if w.hwnd == 0 {
		return bsTargetNone
	}
	pt := screenPt
	if !win32.ScreenToClient(w.hwnd, &pt) {
		return bsTargetNone
	}
	for _, h := range w.hits {
		if win32.PtInRect(h.rect, pt) {
			return h.target
		}
	}
	return bsTargetNone
}

func (w *BadgeSettingsWindow) updateConfig(mut func(*calendar.Config)) {
	cfg := calendar.LoadConfig()
	mut(&cfg)
	calendar.SaveConfig(cfg)
	if w.onConfigChange != nil {
		w.onConfigChange(cfg)
	}
	w.render()
	w.motion.ApplyFrame(w.motion.Alpha(), 0)
}

func (w *BadgeSettingsWindow) closeWithBack() {
	cb := w.onBack
	w.onBack = nil
	w.Hide()
	if cb != nil {
		cb()
	}
}

func (w *BadgeSettingsWindow) handleMessage(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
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
		if hit != bsTargetNone {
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
		case bsTargetBack:
			w.closeWithBack()
		case bsTargetStyleInline:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateStyle = "inline" })
		case bsTargetStylePill:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateStyle = "pill" })
		case bsTargetPosLeft:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDatePos = "left" })
		case bsTargetPosOverDate:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDatePos = "over_date" })
		case bsTargetPosRight:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDatePos = "right" })
		case bsTargetOffsetMinus:
			w.updateConfig(func(c *calendar.Config) {
				c.TaskbarDateOffsetX -= 4
				if c.TaskbarDateOffsetX < -200 {
					c.TaskbarDateOffsetX = -200
				}
			})
		case bsTargetOffsetXReset:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateOffsetX = 18 })
		case bsTargetOffsetPlus:
			w.updateConfig(func(c *calendar.Config) {
				c.TaskbarDateOffsetX += 4
				if c.TaskbarDateOffsetX > 200 {
					c.TaskbarDateOffsetX = 200
				}
			})
		case bsTargetOffsetDown:
			w.updateConfig(func(c *calendar.Config) {
				c.TaskbarDateOffsetY += 2
				if c.TaskbarDateOffsetY > 40 {
					c.TaskbarDateOffsetY = 40
				}
			})
		case bsTargetOffsetYReset:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateOffsetY = -10 })
		case bsTargetOffsetUp:
			w.updateConfig(func(c *calendar.Config) {
				c.TaskbarDateOffsetY -= 2
				if c.TaskbarDateOffsetY < -40 {
					c.TaskbarDateOffsetY = -40
				}
			})
		case bsTargetFontMinus:
			w.updateConfig(func(c *calendar.Config) {
				if c.TaskbarDateFontScale < 80 || c.TaskbarDateFontScale > 150 {
					c.TaskbarDateFontScale = 100
				}
				c.TaskbarDateFontScale -= 10
				if c.TaskbarDateFontScale < 80 {
					c.TaskbarDateFontScale = 80
				}
			})
		case bsTargetFontReset:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateFontScale = 100 })
		case bsTargetFontPlus:
			w.updateConfig(func(c *calendar.Config) {
				if c.TaskbarDateFontScale < 80 || c.TaskbarDateFontScale > 150 {
					c.TaskbarDateFontScale = 100
				}
				c.TaskbarDateFontScale += 10
				if c.TaskbarDateFontScale > 150 {
					c.TaskbarDateFontScale = 150
				}
			})
		case bsTargetPadMinus:
			w.updateConfig(func(c *calendar.Config) {
				if c.TaskbarDatePadding < 2 || c.TaskbarDatePadding > 24 {
					c.TaskbarDatePadding = 6
				}
				c.TaskbarDatePadding -= 2
				if c.TaskbarDatePadding < 2 {
					c.TaskbarDatePadding = 2
				}
			})
		case bsTargetPadReset:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDatePadding = 6 })
		case bsTargetPadPlus:
			w.updateConfig(func(c *calendar.Config) {
				if c.TaskbarDatePadding < 2 || c.TaskbarDatePadding > 24 {
					c.TaskbarDatePadding = 6
				}
				c.TaskbarDatePadding += 2
				if c.TaskbarDatePadding > 24 {
					c.TaskbarDatePadding = 24
				}
			})
		case bsTargetTransparent:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateTransparent = !c.TaskbarDateTransparent })
		case bsTargetColorAuto:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateColor = "auto" })
		case bsTargetColorWhite:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateColor = "#FFFFFF" })
		case bsTargetColorBlack:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateColor = "#1A1A1A" })
		case bsTargetColorGold:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateColor = "#E5A952" })
		case bsTargetColorBlue:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateColor = "#4DA3FF" })
		case bsTargetClickPopover:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateClickAction = "popover" })
		case bsTargetClickPassthrough:
			w.updateConfig(func(c *calendar.Config) { c.TaskbarDateClickAction = "passthrough" })
		}
		return 0
	case win32.WM_KEYDOWN:
		if wParam == win32.VK_ESCAPE {
			w.closeWithBack()
		}
		return 0
	case win32.WM_TIMER:
		if wParam == badgeSettingsAnimTimer {
			if !w.motion.IsAnimating() {
				win32.KillTimer(w.hwnd, badgeSettingsAnimTimer)
				return 0
			}
			if w.motion.Tick() {
				if w.motion.Phase() == graphics.PhaseHidden {
					win32.ShowWindow(w.hwnd, win32.SW_HIDE)
				}
				win32.KillTimer(w.hwnd, badgeSettingsAnimTimer)
			}
			return 0
		}
	case win32.WM_NCHITTEST, win32.WM_ERASEBKGND:
		return win32.HTCLIENT
	case win32.WM_PAINT:
		win32.ValidateRect(hwnd)
		return 0
	case win32.WM_DESTROY:
		win32.KillTimer(w.hwnd, badgeSettingsAnimTimer)
		return 0
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}
