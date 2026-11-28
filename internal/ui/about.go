package ui

import (
	"math"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"sezji/internal/graphics"
	"sezji/internal/win32"
)

const (
	aboutClassName      = "SezjiAboutWindow"
	aboutAnimationTimer = 1
	aboutCopyTimer      = 2
	aboutCopyFeedbackMs = 1600

	aboutCardNumber   = "6037991921284166"
	aboutCardDisplay  = "۶۰۳۷ ۹۹۱۹ ۲۱۲۸ ۴۱۶۶"
	aboutAuthorName     = "هادی اکبرزاده"
	aboutAuthorURL      = "https://herminal.ir"
	aboutWebsiteDomain  = "herminal.ir"
	aboutDonateURL      = "https://herminal.ir/founder/donate/"
	aboutTelegramHandle = "@herminal"
	aboutTelegramURL    = "tg://resolve?domain=herminal"
	aboutTitle          = "درباره سه‌زیج"
	aboutSubtitle       = "تقویم سه‌گانه خورشیدی، قمری و میلادی با مناسبت‌ها و تعطیلات دریافتی از time.ir؛ نام «سه‌زیج» برگرفته از زیج‌های جدول گاهشماری در نجوم کهن ایران است."
	aboutSupportTitle   = "حمایت از توسعه سه‌زیج"
	aboutSupportBody    = "اگر سه‌زیج برایتان مفید است، می‌توانید به‌صورت آنلاین یا با شماره کارت زیر از این پروژه حمایت کنید:"
	aboutOnlineDonate   = "حمایت آنلاین (درگاه اینترنتی)"
	aboutHeartLine      = "کدنویسی‌شده با دقت و اشتیاق"
	aboutAuthorLine     = "هادی اکبرزاده"
	aboutWebsiteLine    = "وب‌سایت: \u200Eherminal.ir"
	aboutTelegramLine   = "کانال تلگرام: \u200E@herminal"
)

type aboutTarget uint8

const (
	aboutTargetNone aboutTarget = iota
	aboutTargetClose
	aboutTargetDonate
	aboutTargetCopy
	aboutTargetAuthor
	aboutTargetWebsite
	aboutTargetTelegram
)

var (
	aboutMu        sync.RWMutex
	aboutInstances = map[uintptr]*AboutWindow{}
	aboutNextID    uintptr
	aboutWndProcCB = syscall.NewCallback(aboutWndProc)
)

func aboutWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	id := win32.GetWindowLongPtr(hwnd, win32.GWLP_USERDATA)
	if msg == win32.WM_NCCREATE {
		cs := (*win32.CREATESTRUCTW)(unsafe.Pointer(lParam))
		if cs != nil {
			id = cs.LpCreateParams
			win32.SetWindowLongPtr(hwnd, win32.GWLP_USERDATA, id)
		}
	}
	if id != 0 {
		aboutMu.RLock()
		self := aboutInstances[id]
		aboutMu.RUnlock()
		if self != nil {
			return self.handleMessage(hwnd, msg, wParam, lParam)
		}
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}

func utf16RangeOf(full, sub string) (uint32, uint32, bool) {
	idx := strings.Index(full, sub)
	if idx < 0 {
		return 0, 0, false
	}
	start := len(utf16.Encode([]rune(full[:idx])))
	length := len(utf16.Encode([]rune(sub)))
	return uint32(start), uint32(length), true
}

type AboutWindow struct {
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

	closeRect    win32.RECT
	donateRect   win32.RECT
	copyRect     win32.RECT
	authorRect   win32.RECT
	websiteRect  win32.RECT
	telegramRect win32.RECT

	onClose       func()
	hovered       aboutTarget
	copied        bool
	copiedUntil   uint64
	slideDistance int
}

func NewAboutWindow() *AboutWindow {
	return &AboutWindow{
		motion:        graphics.NewCardMotion(),
		dpi:           96,
		radius:        16.0,
		scale:         1.0,
		slideDistance: 8,
	}
}

func (a *AboutWindow) SetAvoidRect(rect win32.RECT, active bool) {
	a.avoidRect = rect
	a.hasAvoidRect = active
}

func (a *AboutWindow) SetCloseHandler(cb func()) {
	a.onClose = cb
}

func (a *AboutWindow) closeWithCallback() {
	cb := a.onClose
	a.onClose = nil
	a.Hide()
	if cb != nil {
		cb()
	}
}

func (a *AboutWindow) IsVisible() bool {
	return a.hwnd != 0 && a.motion.IsVisible()
}

func (a *AboutWindow) Create(device *graphics.Device, instance uintptr) bool {
	if a.hwnd != 0 {
		return true
	}
	a.device = device
	a.instance = instance

	wc := win32.WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(win32.WNDCLASSEXW{})),
		Style:         win32.CS_HREDRAW | win32.CS_VREDRAW,
		LpfnWndProc:   aboutWndProcCB,
		HInstance:     instance,
		HCursor:       win32.LoadCursor(0, win32.IDC_ARROW),
		LpszClassName: win32.UTF16Ptr(aboutClassName),
	}
	atom, errno := win32.RegisterClassEx(&wc)
	if atom == 0 && errno != win32.ERROR_CLASS_ALREADY_EXISTS {
		a.Destroy()
		return false
	}
	a.classRegistered = true

	aboutMu.Lock()
	aboutNextID++
	a.id = aboutNextID
	aboutInstances[a.id] = a
	aboutMu.Unlock()

	a.hwnd = win32.CreateWindowEx(
		win32.WS_EX_NOREDIRECTIONBITMAP|win32.WS_EX_TOOLWINDOW|win32.WS_EX_TOPMOST,
		aboutClassName, "", win32.WS_POPUP,
		0, 0, 0, 0, 0, 0, instance, a.id,
	)
	if a.hwnd == 0 || !a.surface.Initialize(device) || !a.surface.BindWindow(a.hwnd) {
		a.Destroy()
		return false
	}
	a.motion.Attach(device.CompositionDevice(), a.surface.Visual(), a.surface.Effects())
	return true
}

func (a *AboutWindow) Destroy() {
	if a.hwnd != 0 {
		win32.KillTimer(a.hwnd, aboutAnimationTimer)
		win32.KillTimer(a.hwnd, aboutCopyTimer)
		if win32.IsWindow(a.hwnd) {
			win32.DestroyWindow(a.hwnd)
		}
	}
	a.hwnd = 0
	if a.id != 0 {
		aboutMu.Lock()
		delete(aboutInstances, a.id)
		aboutMu.Unlock()
		a.id = 0
	}
	a.surface.Shutdown()
	a.motion.Attach(0, 0, 0)
	if a.classRegistered && a.instance != 0 {
		win32.UnregisterClass(aboutClassName, a.instance)
		a.classRegistered = false
	}
	a.device = nil
	a.hovered = aboutTargetNone
	a.copied = false
}

func (a *AboutWindow) render() bool {
	context := a.surface.Context()
	d2dFactory := a.device.D2DFactory()
	dwriteFactory := a.device.TextFactory()
	if context == 0 || d2dFactory == 0 || dwriteFactory == 0 {
		return false
	}
	a.scale = (float32(a.dpi) / 96.0) * graphics.FontScale()
	s := a.scale
	margin := maxInt(6, roundInt(10.0*s))
	extraBottom := maxInt(6, roundInt(14.0*s))
	padding := maxInt(16, roundInt(22.0*s))
	verticalPadding := maxInt(20, roundInt(34.0*s))
	bodyWidth := maxInt(310, roundInt(376.0*s))
	contentWidth := bodyWidth - (padding * 2)
	radius := maxInt(10, roundInt(16.0*s))

	titleFormat := a.device.CreateTextFormat(19.0*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_NEAR)
	defer win32.ComRelease(&titleFormat)
	subtitleFormat := a.device.CreateTextFormat(12.0*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_NEAR)
	defer win32.ComRelease(&subtitleFormat)
	headingFormat := a.device.CreateTextFormat(13.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_NEAR)
	defer win32.ComRelease(&headingFormat)
	bodyFormat := a.device.CreateTextFormat(12.0*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_NEAR)
	defer win32.ComRelease(&bodyFormat)
	cardFormat := a.device.CreateTextFormat(17.0*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_LEFT_TO_RIGHT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_NEAR)
	defer win32.ComRelease(&cardFormat)
	footerFormat := a.device.CreateTextFormat(11.5*s, win32.DWRITE_TEXT_ALIGNMENT_CENTER, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_NEAR)
	defer win32.ComRelease(&footerFormat)

	if titleFormat == 0 || subtitleFormat == 0 || headingFormat == 0 ||
		bodyFormat == 0 || cardFormat == 0 || footerFormat == 0 {
		return false
	}

	makeLayout := func(text string, format uintptr, layoutWidth float32, out *uintptr) float32 {
		win32.ComRelease(out)
		if win32.FAILED(win32.IDWriteFactory5CreateTextLayout(dwriteFactory, text, format, layoutWidth, 4096.0, out)) || *out == 0 {
			return 12.0 * s
		}
		var m win32.DWriteTextMetrics
		if win32.FAILED(win32.IDWriteTextLayoutGetMetrics(*out, &m)) {
			return 12.0 * s
		}
		return float32(math.Ceil(float64(m.Height + 0.5)))
	}

	cardPad := float32(math.Round(float64(13.0 * s)))
	donateHeight := float32(roundInt(34.0 * s))
	chipHeight := float32(math.Round(float64(40.0 * s)))
	copySize := float32(math.Round(float64(30.0 * s)))
	innerWidth := float32(contentWidth) - (cardPad * 2.0)

	var (
		titleLayout        uintptr
		subtitleLayout     uintptr
		supportTitleLayout uintptr
		supportBodyLayout  uintptr
		cardLayout         uintptr
		heartLineLayout    uintptr
		authorLineLayout   uintptr
		websiteLineLayout  uintptr
		telegramLineLayout uintptr
	)
	defer func() {
		win32.ComRelease(&titleLayout)
		win32.ComRelease(&subtitleLayout)
		win32.ComRelease(&supportTitleLayout)
		win32.ComRelease(&supportBodyLayout)
		win32.ComRelease(&cardLayout)
		win32.ComRelease(&heartLineLayout)
		win32.ComRelease(&authorLineLayout)
		win32.ComRelease(&websiteLineLayout)
		win32.ComRelease(&telegramLineLayout)
	}()

	cw := float32(contentWidth)
	titleHeight := makeLayout(aboutTitle, titleFormat, cw, &titleLayout)
	subtitleHeight := makeLayout(aboutSubtitle, subtitleFormat, cw, &subtitleLayout)
	supportTitleHeight := makeLayout(aboutSupportTitle, headingFormat, innerWidth, &supportTitleLayout)
	supportBodyHeight := makeLayout(aboutSupportBody, bodyFormat, innerWidth, &supportBodyLayout)
	heartLineHeight := makeLayout(aboutHeartLine, footerFormat, cw, &heartLineLayout)
	authorLineHeight := makeLayout(aboutAuthorLine, footerFormat, cw, &authorLineLayout)
	websiteLineHeight := makeLayout(aboutWebsiteLine, footerFormat, cw, &websiteLineLayout)
	telegramLineHeight := makeLayout(aboutTelegramLine, footerFormat, cw, &telegramLineLayout)

	cardHeight := (cardPad * 2.0) + supportTitleHeight + (4.0 * s) + supportBodyHeight + (10.0 * s) + donateHeight + (8.0 * s) + chipHeight

	contentHeight := titleHeight + (4.0 * s) + subtitleHeight
	contentHeight += (16.0 * s) + 1.0 + (16.0 * s)
	contentHeight += cardHeight
	contentHeight += 16.0 * s
	contentHeight += heartLineHeight + (2.0 * s) + authorLineHeight + (2.0 * s) + websiteLineHeight + (2.0 * s) + telegramLineHeight
	bodyHeight := roundInt(contentHeight + (float32(verticalPadding) * 2.0))

	a.bodyLeft = margin
	a.bodyTop = margin
	a.bodyWidth = bodyWidth
	a.bodyHeight = bodyHeight
	a.radius = float32(radius)

	windowWidth := bodyWidth + (margin * 2)
	windowHeight := bodyHeight + margin + extraBottom
	gap := maxInt(6, roundInt(10.0*s))
	minimumX := int(a.monitor.Left) + 4
	maximumX := maxInt(minimumX, int(a.monitor.Right)-windowWidth-4)
	var windowX, windowY int
	if a.hasAvoidRect {
		dockGap := roundInt(8.0 * s)
		leftX := int(a.avoidRect.Left) - dockGap - windowWidth + margin
		rightX := int(a.avoidRect.Right) + dockGap - margin
		if leftX >= minimumX {
			windowX = leftX
		} else if rightX <= maximumX {
			windowX = rightX
		} else {
			windowX = clampInt(leftX, minimumX, maximumX)
		}
		windowY = maxInt(int(a.monitor.Top)+4, int(a.avoidRect.Bottom)-bodyHeight-margin)
	} else {
		anchorCenter := int(a.anchor.Left+a.anchor.Right) / 2
		windowX = clampInt(anchorCenter-(windowWidth/2), minimumX, maximumX)
		windowY = maxInt(int(a.monitor.Top)+4, int(a.anchor.Top)-gap-bodyHeight-margin)
	}
	if windowY+windowHeight > int(a.monitor.Bottom)-4 {
		windowY = maxInt(int(a.monitor.Top)+4, int(a.monitor.Bottom)-4-windowHeight)
	}

	win32.SetWindowPos(a.hwnd, win32.HWND_TOPMOST, int32(windowX), int32(windowY), int32(windowWidth), int32(windowHeight),
		win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
	if !a.surface.EnsureSurface(windowWidth, windowHeight) {
		return false
	}

	win32.ID2D1DeviceContextBeginDraw(context)
	win32.ID2D1DeviceContextSetTransform(context, win32.Matrix3x2Identity())
	win32.ID2D1DeviceContextClear(context, win32.D2D1ColorF{})

	bodyRect := win32.D2D1RectF{
		Left:   float32(a.bodyLeft),
		Top:    float32(a.bodyTop),
		Right:  float32(a.bodyLeft + a.bodyWidth),
		Bottom: float32(a.bodyTop + a.bodyHeight),
	}
	bodyShape := win32.D2D1RoundedRect{Rect: bodyRect, RadiusX: a.radius, RadiusY: a.radius}

	bodyBrush := graphics.CreateCardBrush(context, bodyRect)
	if bodyBrush == 0 {
		win32.ID2D1DeviceContextEndDraw(context)
		return false
	}
	defer win32.ComRelease(&bodyBrush)

	var (
		borderBrush, textBrush, mutedBrush, linkBrush, linkHoverBrush        uintptr
		separatorBrush, chipBrush, chipBorderBrush, heartBrush, checkBrush uintptr
	)
	defer func() {
		win32.ComRelease(&borderBrush)
		win32.ComRelease(&textBrush)
		win32.ComRelease(&mutedBrush)
		win32.ComRelease(&linkBrush)
		win32.ComRelease(&linkHoverBrush)
		win32.ComRelease(&separatorBrush)
		win32.ComRelease(&chipBrush)
		win32.ComRelease(&chipBorderBrush)
		win32.ComRelease(&heartBrush)
		win32.ComRelease(&checkBrush)
	}()
	th := graphics.CurrentTheme()
	if win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Border, &borderBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Text, &textBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Muted, &mutedBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Accent, &linkBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Holiday, &linkHoverBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Separator, &separatorBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.PillBg, &chipBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.PillBorder, &chipBorderBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Holiday, &heartBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Success, &checkBrush)) {
		win32.ID2D1DeviceContextEndDraw(context)
		return false
	}

	win32.ID2D1DeviceContextFillRoundedRectangle(context, bodyShape, bodyBrush)
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, bodyShape, borderBrush, 1.0)

	left := float32(a.bodyLeft + padding)
	right := float32(a.bodyLeft + a.bodyWidth - padding)
	y := float32(a.bodyTop + verticalPadding)

	closeW := float32(roundInt(54.0 * s))
	closeH := float32(roundInt(26.0 * s))
	closeRF := win32.D2D1RectF{Left: left, Top: y, Right: left + closeW, Bottom: y + closeH}
	closeRR := win32.D2D1RoundedRect{Rect: closeRF, RadiusX: 8.0 * s, RadiusY: 8.0 * s}
	win32.ID2D1DeviceContextFillRoundedRectangle(context, closeRR, chipBrush)
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, closeRR, borderBrush, 1.0)
	cb := mutedBrush
	if a.hovered == aboutTargetClose {
		cb = linkHoverBrush
	}
	closeFmt := a.device.CreateTextFormat(11.5*s, win32.DWRITE_TEXT_ALIGNMENT_CENTER, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	if closeFmt != 0 {
		win32.ID2D1DeviceContextDrawText(context, "بستن", closeFmt, closeRF, cb)
		win32.ComRelease(&closeFmt)
	}
	a.closeRect = win32.RECT{
		Left:   int32(roundInt(closeRF.Left)),
		Top:    int32(roundInt(closeRF.Top)),
		Right:  int32(roundInt(closeRF.Right)),
		Bottom: int32(roundInt(closeRF.Bottom)),
	}

	win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left, Y: y}, titleLayout, textBrush)
	y += titleHeight + (4.0 * s)
	win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left, Y: y}, subtitleLayout, mutedBrush)
	y += subtitleHeight + (16.0 * s)
	win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: left, Y: y}, win32.D2D1Point2F{X: right, Y: y}, separatorBrush, 1.0)
	y += 1.0 + (16.0 * s)

	cardShape := win32.D2D1RoundedRect{
		Rect:    win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + cardHeight},
		RadiusX: 12.0 * s,
		RadiusY: 12.0 * s,
	}
	win32.ID2D1DeviceContextFillRoundedRectangle(context, cardShape, chipBrush)
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, cardShape, chipBorderBrush, 1.0)

	cardY := y + cardPad
	win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left + cardPad, Y: cardY}, supportTitleLayout, textBrush)
	cardY += supportTitleHeight + (4.0 * s)
	win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left + cardPad, Y: cardY}, supportBodyLayout, mutedBrush)
	cardY += supportBodyHeight + (10.0 * s)

	chipLeft := left + cardPad
	chipRight := right - cardPad

	donateRF := win32.D2D1RectF{Left: chipLeft, Top: cardY, Right: chipRight, Bottom: cardY + donateHeight}
	donateRR := win32.D2D1RoundedRect{Rect: donateRF, RadiusX: 9.0 * s, RadiusY: 9.0 * s}
	donateBg := linkBrush
	if a.hovered == aboutTargetDonate {
		donateBg = linkHoverBrush
	}
	win32.ID2D1DeviceContextFillRoundedRectangle(context, donateRR, donateBg)
	var accentTextBrush uintptr
	if win32.SUCCEEDED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.AccentText, &accentTextBrush)) && accentTextBrush != 0 {
		donateFmt := a.device.CreateTextFormat(12.0*s, win32.DWRITE_TEXT_ALIGNMENT_CENTER, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
		if donateFmt != 0 {
			win32.ID2D1DeviceContextDrawText(context, aboutOnlineDonate, donateFmt, donateRF, accentTextBrush)
			win32.ComRelease(&donateFmt)
		}
		win32.ComRelease(&accentTextBrush)
	}
	a.donateRect = win32.RECT{
		Left:   int32(roundInt(donateRF.Left)),
		Top:    int32(roundInt(donateRF.Top)),
		Right:  int32(roundInt(donateRF.Right)),
		Bottom: int32(roundInt(donateRF.Bottom)),
	}
	cardY += donateHeight + (8.0 * s)

	chipShape := win32.D2D1RoundedRect{
		Rect:    win32.D2D1RectF{Left: chipLeft, Top: cardY, Right: chipRight, Bottom: cardY + chipHeight},
		RadiusX: 9.0 * s,
		RadiusY: 9.0 * s,
	}
	win32.ID2D1DeviceContextFillRoundedRectangle(context, chipShape, bodyBrush)
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, chipShape, chipBorderBrush, 1.0)

	a.copyRect.Right = int32(chipRight - (8.0 * s))
	a.copyRect.Left = int32(float32(a.copyRect.Right) - copySize)
	a.copyRect.Top = int32(cardY + ((chipHeight - copySize) / 2.0))
	a.copyRect.Bottom = int32(float32(a.copyRect.Top) + copySize)

	numberLeft := chipLeft + (12.0 * s)
	numberRight := float32(a.copyRect.Left) - (10.0 * s)
	numW := numberRight - numberLeft
	if numW < 1.0 {
		numW = 1.0
	}
	cardTextHeight := makeLayout(aboutCardDisplay, cardFormat, numW, &cardLayout)
	win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: numberLeft, Y: cardY + ((chipHeight - cardTextHeight) / 2.0)}, cardLayout, textBrush)

	copyCenter := win32.D2D1Point2F{
		X: float32(a.copyRect.Left+a.copyRect.Right) / 2.0,
		Y: float32(a.copyRect.Top+a.copyRect.Bottom) / 2.0,
	}
	if a.copied {
		check := 4.5 * s
		win32.ID2D1DeviceContextDrawLine(context,
			win32.D2D1Point2F{X: copyCenter.X - check, Y: copyCenter.Y},
			win32.D2D1Point2F{X: copyCenter.X - (check * 0.2), Y: copyCenter.Y + (check * 0.8)},
			checkBrush, 2.0*s)
		win32.ID2D1DeviceContextDrawLine(context,
			win32.D2D1Point2F{X: copyCenter.X - (check * 0.2), Y: copyCenter.Y + (check * 0.8)},
			win32.D2D1Point2F{X: copyCenter.X + check, Y: copyCenter.Y - (check * 0.7)},
			checkBrush, 2.0*s)
	} else {
		iconBrush := mutedBrush
		if a.hovered == aboutTargetCopy {
			iconBrush = linkHoverBrush
		}
		icon := 5.0 * s
		back := win32.D2D1RoundedRect{
			Rect:    win32.D2D1RectF{Left: copyCenter.X - icon, Top: copyCenter.Y - icon, Right: copyCenter.X + (icon * 0.55), Bottom: copyCenter.Y + (icon * 0.55)},
			RadiusX: 2.0 * s,
			RadiusY: 2.0 * s,
		}
		front := win32.D2D1RoundedRect{
			Rect:    win32.D2D1RectF{Left: copyCenter.X - (icon * 0.55), Top: copyCenter.Y - (icon * 0.55), Right: copyCenter.X + icon, Bottom: copyCenter.Y + icon},
			RadiusX: 2.0 * s,
			RadiusY: 2.0 * s,
		}
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, back, iconBrush, 1.4*s)
		win32.ID2D1DeviceContextFillRoundedRectangle(context, front, bodyBrush)
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, front, iconBrush, 1.4*s)
	}

	y += cardHeight + (16.0 * s)

	var heartMetrics win32.DWriteTextMetrics
	heartLineWidth := float32(0)
	if heartLineLayout != 0 && win32.SUCCEEDED(win32.IDWriteTextLayoutGetMetrics(heartLineLayout, &heartMetrics)) {
		heartLineWidth = heartMetrics.Width
	}
	heartSize := 11.0 * s
	heartY := y + (heartLineHeight / 2.0)
	win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left, Y: y}, heartLineLayout, mutedBrush)
	if heartLineWidth > 0 {
		heartX := ((left + right) / 2.0) - (heartLineWidth / 2.0) - (5.0 * s) - heartSize
		a.drawHeart(win32.D2D1Point2F{X: heartX + (heartSize / 2.0), Y: heartY}, heartSize, heartBrush)
	}
	y += heartLineHeight + (2.0 * s)

	a.authorRect = win32.RECT{}
	if start, length, ok := utf16RangeOf(aboutAuthorLine, aboutAuthorName); ok && authorLineLayout != 0 {
		brush := linkBrush
		if a.hovered == aboutTargetAuthor {
			brush = linkHoverBrush
		}
		win32.IDWriteTextLayoutSetDrawingEffect(authorLineLayout, brush, start, length)
		var hit win32.DWriteHitTestMetrics
		var actual uint32
		if win32.SUCCEEDED(win32.IDWriteTextLayoutHitTestTextRange(authorLineLayout, start, length, 0, 0, &hit, 1, &actual)) && actual > 0 {
			a.authorRect = win32.RECT{
				Left:   int32(left + hit.Left),
				Top:    int32(y + hit.Top),
				Right:  int32(left + hit.Left + hit.Width),
				Bottom: int32(y + hit.Top + hit.Height),
			}
		}
	}
	win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left, Y: y}, authorLineLayout, mutedBrush)
	y += authorLineHeight + (2.0 * s)

	a.websiteRect = win32.RECT{}
	if start, length, ok := utf16RangeOf(aboutWebsiteLine, aboutWebsiteDomain); ok && websiteLineLayout != 0 {
		brush := linkBrush
		if a.hovered == aboutTargetWebsite {
			brush = linkHoverBrush
		}
		win32.IDWriteTextLayoutSetDrawingEffect(websiteLineLayout, brush, start, length)
		var hit win32.DWriteHitTestMetrics
		var actual uint32
		if win32.SUCCEEDED(win32.IDWriteTextLayoutHitTestTextRange(websiteLineLayout, start, length, 0, 0, &hit, 1, &actual)) && actual > 0 {
			a.websiteRect = win32.RECT{
				Left:   int32(left + hit.Left),
				Top:    int32(y + hit.Top),
				Right:  int32(left + hit.Left + hit.Width),
				Bottom: int32(y + hit.Top + hit.Height),
			}
		}
	}
	win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left, Y: y}, websiteLineLayout, mutedBrush)
	y += websiteLineHeight + (2.0 * s)

	a.telegramRect = win32.RECT{}
	if start, length, ok := utf16RangeOf(aboutTelegramLine, aboutTelegramHandle); ok && telegramLineLayout != 0 {
		brush := linkBrush
		if a.hovered == aboutTargetTelegram {
			brush = linkHoverBrush
		}
		win32.IDWriteTextLayoutSetDrawingEffect(telegramLineLayout, brush, start, length)
		var hit win32.DWriteHitTestMetrics
		var actual uint32
		if win32.SUCCEEDED(win32.IDWriteTextLayoutHitTestTextRange(telegramLineLayout, start, length, 0, 0, &hit, 1, &actual)) && actual > 0 {
			a.telegramRect = win32.RECT{
				Left:   int32(left + hit.Left),
				Top:    int32(y + hit.Top),
				Right:  int32(left + hit.Left + hit.Width),
				Bottom: int32(y + hit.Top + hit.Height),
			}
		}
	}
	win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left, Y: y}, telegramLineLayout, mutedBrush)

	if win32.FAILED(win32.ID2D1DeviceContextEndDraw(context)) {
		return false
	}
	return a.surface.Present()
}

func (a *AboutWindow) drawHeart(center win32.D2D1Point2F, size float32, brush uintptr) {
	d2dFactory := a.device.D2DFactory()
	context := a.surface.Context()
	if d2dFactory == 0 || context == 0 || brush == 0 {
		return
	}
	half := size * 0.5
	var geo, sink uintptr
	if win32.FAILED(win32.ID2D1Factory1CreatePathGeometry(d2dFactory, &geo)) || geo == 0 {
		return
	}
	defer win32.ComRelease(&geo)
	if win32.FAILED(win32.ID2D1PathGeometryOpen(geo, &sink)) || sink == 0 {
		return
	}
	win32.ID2D1GeometrySinkBeginFigure(sink, win32.D2D1Point2F{X: center.X, Y: center.Y + (half * 0.95)}, win32.D2D1_FIGURE_BEGIN_FILLED)
	win32.ID2D1GeometrySinkAddLine(sink, win32.D2D1Point2F{X: center.X - half, Y: center.Y - (half * 0.12)})
	win32.ID2D1GeometrySinkAddLine(sink, win32.D2D1Point2F{X: center.X + half, Y: center.Y - (half * 0.12)})
	win32.ID2D1GeometrySinkEndFigure(sink, win32.D2D1_FIGURE_END_CLOSED)
	hr := win32.ID2D1GeometrySinkClose(sink)
	win32.ComRelease(&sink)
	if win32.FAILED(hr) {
		return
	}
	win32.ID2D1DeviceContextFillGeometry(context, geo, brush)
	lobeRadius := half * 0.53
	win32.ID2D1DeviceContextFillEllipse(context, win32.D2D1Ellipse{
		Point:   win32.D2D1Point2F{X: center.X - (half * 0.47), Y: center.Y - (half * 0.38)},
		RadiusX: lobeRadius,
		RadiusY: lobeRadius,
	}, brush)
	win32.ID2D1DeviceContextFillEllipse(context, win32.D2D1Ellipse{
		Point:   win32.D2D1Point2F{X: center.X + (half * 0.47), Y: center.Y - (half * 0.38)},
		RadiusX: lobeRadius,
		RadiusY: lobeRadius,
	}, brush)
}

func (a *AboutWindow) hitTest(screenPoint win32.POINT) aboutTarget {
	if a.hwnd == 0 {
		return aboutTargetNone
	}
	pt := screenPoint
	if !win32.ScreenToClient(a.hwnd, &pt) {
		return aboutTargetNone
	}
	if win32.PtInRect(a.closeRect, pt) {
		return aboutTargetClose
	}
	if win32.PtInRect(a.donateRect, pt) {
		return aboutTargetDonate
	}
	if win32.PtInRect(a.copyRect, pt) {
		return aboutTargetCopy
	}
	if win32.PtInRect(a.authorRect, pt) {
		return aboutTargetAuthor
	}
	if win32.PtInRect(a.websiteRect, pt) {
		return aboutTargetWebsite
	}
	if win32.PtInRect(a.telegramRect, pt) {
		return aboutTargetTelegram
	}
	return aboutTargetNone
}

func (a *AboutWindow) updateHover(screenPoint win32.POINT) {
	target := a.hitTest(screenPoint)
	if target != a.hovered {
		a.hovered = target
		a.render()
		a.motion.ApplyFrame(a.motion.Alpha(), 0)
	}
	cursorID := uintptr(win32.IDC_ARROW)
	if target == aboutTargetClose || target == aboutTargetDonate || target == aboutTargetCopy || target == aboutTargetAuthor || target == aboutTargetWebsite || target == aboutTargetTelegram {
		cursorID = win32.IDC_HAND
	}
	win32.SetCursor(win32.LoadCursor(0, cursorID))
}

func (a *AboutWindow) copyCardNumber() {
	if a.hwnd == 0 {
		return
	}
	if !win32.CopyUnicodeToClipboard(a.hwnd, aboutCardNumber) {
		return
	}
	a.copied = true
	a.copiedUntil = win32.GetTickCount64() + aboutCopyFeedbackMs
	win32.SetTimer(a.hwnd, aboutCopyTimer, 100)
	a.render()
	a.motion.ApplyFrame(a.motion.Alpha(), 0)
}

func (a *AboutWindow) onCopyTimer() {
	if a.hwnd == 0 {
		return
	}
	if win32.GetTickCount64() < a.copiedUntil {
		return
	}
	win32.KillTimer(a.hwnd, aboutCopyTimer)
	if !a.copied {
		return
	}
	a.copied = false
	a.render()
	a.motion.ApplyFrame(a.motion.Alpha(), 0)
}

func (a *AboutWindow) handleMessage(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case win32.WM_MOUSEACTIVATE:
		if a.hasAvoidRect {
			return win32.MA_NOACTIVATE
		}
		return win32.MA_ACTIVATE
	case win32.WM_ACTIVATE:
		if win32.LOWORD(wParam) == win32.WA_INACTIVE {
			a.Hide()
		}
		return 0
	case win32.WM_MOUSEMOVE:
		var pt win32.POINT
		win32.GetCursorPos(&pt)
		a.updateHover(pt)
		return 0
	case win32.WM_SETCURSOR:
		return 1
	case win32.WM_LBUTTONDOWN:
		var pt win32.POINT
		win32.GetCursorPos(&pt)
		switch a.hitTest(pt) {
		case aboutTargetClose:
			a.closeWithCallback()
		case aboutTargetDonate:
			win32.ShellExecuteOpen(aboutDonateURL, "", win32.SW_SHOWNORMAL)
		case aboutTargetCopy:
			a.copyCardNumber()
		case aboutTargetAuthor, aboutTargetWebsite:
			win32.ShellExecuteOpen(aboutAuthorURL, "", win32.SW_SHOWNORMAL)
		case aboutTargetTelegram:
			win32.ShellExecuteOpen(aboutTelegramURL, "", win32.SW_SHOWNORMAL)
		}
		return 0
	case win32.WM_LBUTTONUP:
		return 0
	case win32.WM_KEYDOWN:
		if wParam == win32.VK_ESCAPE {
			a.closeWithCallback()
		}
		return 0
	case win32.WM_TIMER:
		if wParam == aboutAnimationTimer {
			a.animate()
			return 0
		}
		if wParam == aboutCopyTimer {
			a.onCopyTimer()
			return 0
		}
	case win32.WM_NCHITTEST, win32.WM_ERASEBKGND:
		return win32.HTCLIENT
	case win32.WM_PAINT:
		win32.ValidateRect(hwnd)
		return 0
	case win32.WM_DESTROY:
		win32.KillTimer(hwnd, aboutAnimationTimer)
		win32.KillTimer(hwnd, aboutCopyTimer)
		return 0
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}

func (a *AboutWindow) Show(owner uintptr, anchor, monitor win32.RECT, dpi uint32) bool {
	if a.hwnd == 0 {
		return false
	}
	a.owner = owner
	a.anchor = anchor
	a.monitor = monitor
	a.dpi = dpi
	a.hovered = aboutTargetNone
	a.copied = false
	win32.KillTimer(a.hwnd, aboutCopyTimer)

	exStyle := win32.GetWindowLongPtr(a.hwnd, win32.GWL_EXSTYLE)
	if a.hasAvoidRect {
		win32.SetWindowLongPtr(a.hwnd, win32.GWLP_HWNDPARENT, 0)
		win32.SetWindowLongPtr(a.hwnd, win32.GWL_EXSTYLE, exStyle|win32.WS_EX_NOACTIVATE)
	} else {
		win32.SetWindowLongPtr(a.hwnd, win32.GWLP_HWNDPARENT, owner)
		win32.SetWindowLongPtr(a.hwnd, win32.GWL_EXSTYLE, exStyle&^uintptr(win32.WS_EX_NOACTIVATE))
	}
	if !a.render() {
		return false
	}

	a.motion.BeginShow(a.slideDistance, 1, 170.0)
	win32.SetWindowPos(a.hwnd, win32.HWND_TOPMOST, 0, 0, 0, 0,
		win32.SWP_NOMOVE|win32.SWP_NOSIZE|win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
	if a.hasAvoidRect {
		win32.ShowWindow(a.hwnd, win32.SW_SHOWNOACTIVATE)
	} else {
		win32.ShowWindow(a.hwnd, win32.SW_SHOW)
		win32.SetForegroundWindow(a.hwnd)
	}
	a.startAnimationTimer()
	return true
}

func (a *AboutWindow) Hide() {
	if !a.motion.IsVisible() {
		return
	}
	if a.hwnd != 0 {
		win32.KillTimer(a.hwnd, aboutCopyTimer)
	}
	a.stopAnimationTimer()
	a.motion.HideNow()
	if a.hwnd != 0 {
		win32.ShowWindow(a.hwnd, win32.SW_HIDE)
	}
	a.hovered = aboutTargetNone
	a.copied = false
}

func (a *AboutWindow) EnsureTopMost() {
	if a.hwnd == 0 || !a.motion.IsVisible() || !win32.IsWindowVisible(a.hwnd) {
		return
	}
	win32.SetWindowPos(a.hwnd, win32.HWND_TOPMOST, 0, 0, 0, 0,
		win32.SWP_NOMOVE|win32.SWP_NOSIZE|win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
}

func (a *AboutWindow) ScreenRect(rect *win32.RECT) bool {
	if a.hwnd == 0 || !win32.IsWindow(a.hwnd) || !win32.IsWindowVisible(a.hwnd) {
		return false
	}
	return win32.GetWindowRect(a.hwnd, rect)
}

func (a *AboutWindow) animate() {
	if a.motion.Phase() != graphics.PhaseShowing {
		a.stopAnimationTimer()
		return
	}
	if a.motion.Tick() {
		a.stopAnimationTimer()
	}
}

func (a *AboutWindow) startAnimationTimer() {
	if a.hwnd == 0 {
		return
	}
	win32.KillTimer(a.hwnd, aboutAnimationTimer)
	win32.SetTimer(a.hwnd, aboutAnimationTimer, 15)
}

func (a *AboutWindow) stopAnimationTimer() {
	if a.hwnd != 0 {
		win32.KillTimer(a.hwnd, aboutAnimationTimer)
	}
}
