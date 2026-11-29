package ui

import (
	"math"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"sezij/internal/calendar"
	"sezij/internal/graphics"
	"sezij/internal/win32"
)

const (
	TooltipClassName      = "SezijTooltipWindow"
	tooltipAnimationTimer = 1
	tooltipLoadingTimer   = 2
	aboutRowText          = "درباره سه‌زیج"
	refreshRowText        = "بروزرسانی"
	holidayNoteText       = "امروز تعطیل است"
	loadingNoteText       = "در حال دریافت مناسبت‌ها..."
	offlineNoteText       = "داده‌های time.ir دریافت نشده است؛ تاریخ‌ها تقریبی و با دقت کمتر محاسبه شده‌اند."
)

type tooltipDateRow struct {
	date  string
	month string
}

type tooltipEventLayout struct {
	layout          uintptr
	height          int
	firstLineCenter float32
	holiday         bool
	url             string
	text            string
}

type tooltipLinkHit struct {
	rect win32.RECT
	url  string
	text string
}

var (
	tooltipMu        sync.RWMutex
	tooltipInstances = map[uintptr]*TooltipWindow{}
	tooltipNextID    uintptr
	tooltipWndProcCB = syscall.NewCallback(tooltipWndProc)
)

func tooltipWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	id := win32.GetWindowLongPtr(hwnd, win32.GWLP_USERDATA)
	if msg == win32.WM_NCCREATE {
		cs := (*win32.CREATESTRUCTW)(unsafe.Pointer(lParam))
		if cs != nil {
			id = cs.LpCreateParams
			win32.SetWindowLongPtr(hwnd, win32.GWLP_USERDATA, id)
		}
	}
	if id != 0 {
		tooltipMu.RLock()
		self := tooltipInstances[id]
		tooltipMu.RUnlock()
		if self != nil {
			return self.handleMessage(hwnd, msg, wParam, lParam)
		}
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}

func googleSearchURL(text string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	b.WriteString("https://www.google.com/search?q=")
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') ||
			(ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '.' || ch == '~' {
			b.WriteByte(ch)
		} else if ch == ' ' {
			b.WriteByte('+')
		} else {
			b.WriteByte('%')
			b.WriteByte(hexDigits[ch/16])
			b.WriteByte(hexDigits[ch%16])
		}
	}
	return b.String()
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func roundInt(v float32) int {
	return int(math.Round(float64(v)))
}

type TooltipWindow struct {
	id              uintptr
	hwnd            uintptr
	device          *graphics.Device
	instance        uintptr
	classRegistered bool
	surface         graphics.CompositionSurface
	motion          graphics.CardMotion

	targetX       int
	targetY       int
	slideDistance int
	above         bool

	bodyLeft    int
	bodyTop     int
	bodyWidth   int
	bodyHeight  int
	arrowWidth  int
	arrowHeight int
	arrowCenter int
	radius      float32
	scale       float32

	links               []tooltipLinkHit
	hoveredLink         int
	occasionsExpanded   bool
	occasionsToggleRect win32.RECT
	hoveredOccToggle    bool
	aboutRect           win32.RECT
	aboutLabelRect  win32.RECT
	hoveredAbout    bool
	settingsRect    win32.RECT
	hoveredSettings bool
	refreshRect     win32.RECT
	hoveredRefresh  bool
	aboutHandler    func()
	settingsHandler func()
	refreshHandler  func()
	eventHandler    func(title, url string)

	lastContent calendar.PopoverContent
	lastClock   win32.RECT
	lastMonitor win32.RECT
	lastDPI     uint32
}

func NewTooltipWindow() *TooltipWindow {
	return &TooltipWindow{
		motion:        graphics.NewCardMotion(),
		slideDistance: 6,
		above:         true,
		radius:        14.0,
		scale:         1.0,
		hoveredLink:   -1,
		lastDPI:       96,
	}
}

func (t *TooltipWindow) SetAboutHandler(handler func()) {
	t.aboutHandler = handler
}

func (t *TooltipWindow) SetSettingsHandler(handler func()) {
	t.settingsHandler = handler
}

func (t *TooltipWindow) SetRefreshHandler(handler func()) {
	t.refreshHandler = handler
}

func (t *TooltipWindow) SetEventHandler(handler func(title, url string)) {
	t.eventHandler = handler
}

func (t *TooltipWindow) IsVisible() bool {
	return t.motion.IsVisible()
}

func (t *TooltipWindow) IsHiding() bool {
	return t.motion.Phase() == graphics.PhaseHiding
}

func (t *TooltipWindow) Create(device *graphics.Device, instance uintptr) bool {
	if t.hwnd != 0 {
		return true
	}
	t.device = device
	t.instance = instance

	wc := win32.WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(win32.WNDCLASSEXW{})),
		Style:         win32.CS_HREDRAW | win32.CS_VREDRAW,
		LpfnWndProc:   tooltipWndProcCB,
		HInstance:     instance,
		HCursor:       0,
		LpszClassName: win32.UTF16Ptr(TooltipClassName),
	}
	atom, errno := win32.RegisterClassEx(&wc)
	if atom == 0 && errno != win32.ERROR_CLASS_ALREADY_EXISTS {
		t.Destroy()
		return false
	}
	t.classRegistered = true

	tooltipMu.Lock()
	tooltipNextID++
	t.id = tooltipNextID
	tooltipInstances[t.id] = t
	tooltipMu.Unlock()

	t.hwnd = win32.CreateWindowEx(
		win32.WS_EX_NOREDIRECTIONBITMAP|win32.WS_EX_TOOLWINDOW|win32.WS_EX_TOPMOST|win32.WS_EX_NOACTIVATE,
		TooltipClassName, "", win32.WS_POPUP,
		0, 0, 0, 0, 0, 0, instance, t.id,
	)
	if t.hwnd == 0 || !t.surface.Initialize(device) || !t.surface.BindWindow(t.hwnd) {
		t.Destroy()
		return false
	}
	t.motion.Attach(device.CompositionDevice(), t.surface.Visual(), t.surface.Effects())
	return true
}

func (t *TooltipWindow) Destroy() {
	t.stopAnimationTimer()
	if t.hwnd != 0 && win32.IsWindow(t.hwnd) {
		win32.DestroyWindow(t.hwnd)
	}
	t.hwnd = 0
	if t.id != 0 {
		tooltipMu.Lock()
		delete(tooltipInstances, t.id)
		tooltipMu.Unlock()
		t.id = 0
	}
	t.surface.Shutdown()
	t.motion.Attach(0, 0, 0)
	if t.classRegistered && t.instance != 0 {
		win32.UnregisterClass(TooltipClassName, t.instance)
		t.classRegistered = false
	}
	t.device = nil
	t.links = nil
	t.hoveredLink = -1
	t.hoveredAbout = false
	t.hoveredSettings = false
	t.hoveredRefresh = false
	t.hoveredOccToggle = false
	t.occasionsExpanded = false
}

func (t *TooltipWindow) render(content calendar.PopoverContent, clock, monitor win32.RECT, dpi uint32) bool {
	context := t.surface.Context()
	d2dFactory := t.device.D2DFactory()
	dwriteFactory := t.device.TextFactory()
	if context == 0 || d2dFactory == 0 || dwriteFactory == 0 {
		return false
	}
	t.scale = (float32(dpi) / 96.0) * graphics.FontScale()
	s := t.scale
	margin := maxInt(8, roundInt(12.0*s))
	padding := maxInt(11, roundInt(15.0*s))
	minimumBodyWidth := maxInt(220, roundInt(248.0*s))
	rowHeight := maxInt(21, roundInt(29.0*s))
	arrowWidth := maxInt(10, roundInt(14.0*s))
	arrowHeight := maxInt(6, roundInt(8.0*s))
	radius := maxInt(9, roundInt(15.0*s))
	gap := maxInt(4, roundInt(6.0*s))
	separatorGap := maxInt(4, roundInt(6.0*s))
	headerHeight := maxInt(19, roundInt(26.0*s))
	headerGap := maxInt(4, roundInt(7.0*s))
	holidayHeight := maxInt(16, roundInt(21.0*s))
	holidayGap := maxInt(2, roundInt(3.0*s))

	rows := make([]tooltipDateRow, 0, 3)
	rows = append(rows, tooltipDateRow{date: calendar.ToPersianDigits(calendar.FormatDate(content.Jalali)), month: content.JalaliMonthName})
	rows = append(rows, tooltipDateRow{date: calendar.ToPersianDigits(calendar.FormatDate(content.Gregorian)), month: content.GregorianMonthName})
	if content.HasHijri {
		rows = append(rows, tooltipDateRow{date: calendar.ToPersianDigits(calendar.FormatDate(content.Hijri)), month: content.HijriMonthName})
	}

	dateFormat := t.device.CreateTextFormat(16.0*s, win32.DWRITE_TEXT_ALIGNMENT_TRAILING, win32.DWRITE_READING_DIRECTION_LEFT_TO_RIGHT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	defer win32.ComRelease(&dateFormat)
	monthFormat := t.device.CreateTextFormat(16.0*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	defer win32.ComRelease(&monthFormat)
	weekdayFormat := t.device.CreateTextFormat(18.0*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	defer win32.ComRelease(&weekdayFormat)
	occasionFormat := t.device.CreateTextFormat(12.0*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_NEAR)
	defer win32.ComRelease(&occasionFormat)
	holidayFormat := t.device.CreateTextFormat(12.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	defer win32.ComRelease(&holidayFormat)
	aboutFormat := t.device.CreateTextFormat(12.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	defer win32.ComRelease(&aboutFormat)
	dayNumberFormat := t.device.CreateTextFormat(54.0*s, win32.DWRITE_TEXT_ALIGNMENT_CENTER, win32.DWRITE_READING_DIRECTION_LEFT_TO_RIGHT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	defer win32.ComRelease(&dayNumberFormat)
	noteFormat := t.device.CreateTextFormat(11.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_NEAR)
	defer win32.ComRelease(&noteFormat)

	if dateFormat == 0 || monthFormat == 0 || weekdayFormat == 0 || occasionFormat == 0 ||
		holidayFormat == 0 || aboutFormat == 0 || dayNumberFormat == 0 || noteFormat == 0 {
		return false
	}
	win32.IDWriteTextFormatSetLineSpacing(occasionFormat, win32.DWRITE_LINE_SPACING_METHOD_PROPORTIONAL, 1.05, 1.0)
	win32.IDWriteTextFormatSetParagraphAlignment(occasionFormat, win32.DWRITE_PARAGRAPH_ALIGNMENT_NEAR)

	if content.Weekday != "" {
		var weekdayLayout uintptr
		if win32.SUCCEEDED(win32.IDWriteFactory5CreateTextLayout(dwriteFactory, content.Weekday, weekdayFormat, 4096.0, 4096.0, &weekdayLayout)) && weekdayLayout != 0 {
			var m win32.DWriteTextMetrics
			if win32.SUCCEEDED(win32.IDWriteTextLayoutGetMetrics(weekdayLayout, &m)) && m.Height > 0 {
				headerHeight = int(math.Ceil(float64(m.Height)))
			}
			win32.ComRelease(&weekdayLayout)
		}
	}

	bulletSpace := maxInt(9, roundInt(13.0*s))
	events := make([]calendar.Occasion, 0, len(content.Occasions))
	for _, occ := range content.Occasions {
		if occ.Text != "" {
			events = append(events, occ)
		}
	}
	maximumBodyWidth := minInt(
		maxInt(minimumBodyWidth, roundInt(340.0*s)),
		maxInt(minimumBodyWidth, int(monitor.Right-monitor.Left)-(margin*4)),
	)
	bodyWidth := maximumBodyWidth

	cfg := calendar.LoadConfig()
	occMode := calendar.NormalizePopoverOccasionsMode(cfg.PopoverOccasionsMode)
	layoutOrder := calendar.NormalizePopoverLayoutOrder(cfg.PopoverLayoutOrder)
	showOccToggle := occMode == "on_click" && !t.occasionsExpanded
	occToggleHeight := 0
	if showOccToggle {
		occToggleHeight = maxInt(22, roundInt(26.0*s))
	}

	noteHeight := 0
	var noteLayout uintptr
	defer func() { win32.ComRelease(&noteLayout) }()
	loadingHeight := 0
	emptyNoteText := ""
	if !showOccToggle {
		if !content.FromAPI {
			if content.Loading {
				loadingHeight = maxInt(20, roundInt(24.0*s))
			} else {
				emptyNoteText = offlineNoteText
			}
		} else if len(events) == 0 {
			emptyNoteText = "امروز مناسبت ثبت‌شده‌ای وجود ندارد"
		}
		if emptyNoteText != "" {
			noteWidth := float32(bodyWidth - (padding * 2))
			if win32.SUCCEEDED(win32.IDWriteFactory5CreateTextLayout(dwriteFactory, emptyNoteText, noteFormat, noteWidth, 4096.0, &noteLayout)) && noteLayout != 0 {
				var m win32.DWriteTextMetrics
				if win32.SUCCEEDED(win32.IDWriteTextLayoutGetMetrics(noteLayout, &m)) {
					noteHeight = maxInt(1, int(math.Ceil(float64(m.Height+1.0))))
				}
			}
			if noteHeight <= 0 {
				win32.ComRelease(&noteLayout)
			}
		}
	}

	eventGap := maxInt(2, roundInt(3.0*s))
	var eventLayouts []tooltipEventLayout
	if !showOccToggle {
		eventLayouts = make([]tooltipEventLayout, 0, len(events))
	}
	defer func() {
		for i := range eventLayouts {
			win32.ComRelease(&eventLayouts[i].layout)
		}
	}()
	eventsHeight := 0
	if !showOccToggle {
		for _, occ := range events {
			ev := tooltipEventLayout{
				url:     occ.URL,
				text:    occ.Text,
				holiday: occ.Holiday,
			}
			layoutWidth := float32(bodyWidth - (padding * 2) - bulletSpace)
			if win32.SUCCEEDED(win32.IDWriteFactory5CreateTextLayout(dwriteFactory, occ.Text, occasionFormat, layoutWidth, 4096.0, &ev.layout)) && ev.layout != 0 {
				var m win32.DWriteTextMetrics
				if win32.SUCCEEDED(win32.IDWriteTextLayoutGetMetrics(ev.layout, &m)) {
					if m.LineCount > 0 {
						lines := make([]win32.DWriteLineMetrics, m.LineCount)
						var actual uint32
						if win32.SUCCEEDED(win32.IDWriteTextLayoutGetLineMetrics(ev.layout, lines, &actual)) && actual > 0 {
							center := lines[0].Baseline - (4.2 * s)
							if center < 4.0 {
								center = 4.0
							}
							ev.firstLineCenter = center
						}
					}
					ev.height = maxInt(1, int(math.Ceil(float64(m.Height+1.0))))
				}
			}
			if ev.firstLineCenter <= 0 {
				ev.firstLineCenter = 8.0 * s
			}
			if ev.height <= 0 {
				ev.height = maxInt(20, roundInt(24.0*s))
			}
			eventsHeight += ev.height
			eventLayouts = append(eventLayouts, ev)
		}
		if len(eventLayouts) > 1 {
			eventsHeight += eventGap * (len(eventLayouts) - 1)
		}
	}

	aboutHeight := maxInt(20, roundInt(26.0*s))
	aboutGap := maxInt(8, roundInt(14.0*s))
	aboutTopGap := maxInt(4, roundInt(7.0*s))
	aboutBottomGap := maxInt(6, roundInt(12.0*s))

	topEventsHeight := 0
	if showOccToggle {
		topEventsHeight = occToggleHeight
	} else if loadingHeight > 0 {
		topEventsHeight = loadingHeight
	} else if noteLayout != 0 {
		topEventsHeight = noteHeight
	} else if len(eventLayouts) > 0 {
		topEventsHeight = eventsHeight
	}

	contentHeight := headerHeight + headerGap + (len(rows) * rowHeight)
	if content.Holiday {
		contentHeight += holidayGap + holidayHeight
	}
	if topEventsHeight > 0 {
		contentHeight += topEventsHeight + separatorGap + 1 + padding
	}
	contentHeight += aboutGap + 1 + aboutTopGap + aboutHeight + aboutBottomGap
	bodyHeight := maxInt(padding+contentHeight, (padding*2)+rowHeight)

	t.bodyLeft = margin
	t.bodyWidth = bodyWidth
	t.bodyHeight = bodyHeight
	t.arrowWidth = arrowWidth
	t.arrowHeight = arrowHeight
	t.radius = float32(radius)

	width := bodyWidth + (margin * 2)
	aboveHeight := margin + bodyHeight + arrowHeight + margin
	aboveTargetY := int(clock.Top) - gap - (margin + bodyHeight + arrowHeight)
	belowHeight := margin + arrowHeight + bodyHeight + margin
	t.above = true
	if aboveTargetY < int(monitor.Top)+2 {
		t.above = false
	}
	if !t.above {
		belowTargetY := int(clock.Bottom) + gap - margin
		if belowTargetY+belowHeight > int(monitor.Bottom)-2 {
			t.above = true
		}
	}

	clockCenter := int(clock.Left+clock.Right) / 2
	minimumX := int(monitor.Left) + 2
	maximumX := maxInt(minimumX, int(monitor.Right)-width-2)
	t.targetX = clampInt(clockCenter-(width/2), minimumX, maximumX)
	if t.above {
		t.bodyTop = margin
		t.targetY = maxInt(int(monitor.Top)+2, aboveTargetY)
	} else {
		t.bodyTop = margin + arrowHeight
		t.targetY = int(clock.Bottom) + gap - margin
	}
	leftArrowLimit := t.bodyLeft + radius + (arrowWidth / 2)
	rightArrowLimit := t.bodyLeft + bodyWidth - radius - (arrowWidth / 2)
	t.arrowCenter = clampInt(clockCenter-t.targetX, leftArrowLimit, rightArrowLimit)
	t.slideDistance = maxInt(4, roundInt(6.0*s))

	windowHeight := belowHeight
	if t.above {
		windowHeight = aboveHeight
	}
	if t.hwnd != 0 {
		win32.SetWindowPos(t.hwnd, win32.HWND_TOPMOST, int32(t.targetX), int32(t.targetY), int32(width), int32(windowHeight),
			win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
	}
	if !t.surface.EnsureSurface(width, windowHeight) {
		return false
	}

	win32.ID2D1DeviceContextBeginDraw(context)
	win32.ID2D1DeviceContextSetTransform(context, win32.Matrix3x2Identity())
	win32.ID2D1DeviceContextClear(context, win32.D2D1ColorF{})

	bodyRect := win32.D2D1RectF{
		Left:   float32(t.bodyLeft),
		Top:    float32(t.bodyTop),
		Right:  float32(t.bodyLeft + bodyWidth),
		Bottom: float32(t.bodyTop + bodyHeight),
	}
	bodyShape := win32.D2D1RoundedRect{Rect: bodyRect, RadiusX: t.radius, RadiusY: t.radius}

	bodyBrush := graphics.CreateCardBrush(context, bodyRect)
	if bodyBrush == 0 {
		win32.ID2D1DeviceContextEndDraw(context)
		return false
	}
	defer win32.ComRelease(&bodyBrush)
	win32.ID2D1DeviceContextFillRoundedRectangle(context, bodyShape, bodyBrush)

	var borderBrush, textBrush, occasionBrush, holidayBrush, separatorBrush, linkBrush, dayNumberBrush uintptr
	defer func() {
		win32.ComRelease(&borderBrush)
		win32.ComRelease(&textBrush)
		win32.ComRelease(&occasionBrush)
		win32.ComRelease(&holidayBrush)
		win32.ComRelease(&separatorBrush)
		win32.ComRelease(&linkBrush)
		win32.ComRelease(&dayNumberBrush)
	}()
	th := graphics.CurrentTheme()
	if win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Border, &borderBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Text, &textBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.BodyText, &occasionBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Holiday, &holidayBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Separator, &separatorBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Accent, &linkBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.DayNumber, &dayNumberBrush)) {
		win32.ID2D1DeviceContextEndDraw(context)
		return false
	}
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, bodyShape, borderBrush, 1.0)

	baseY := bodyRect.Top + 1.0
	tipY := bodyRect.Top - float32(arrowHeight)
	arrowColor := th.CardTop
	if t.above {
		baseY = bodyRect.Bottom - 1.0
		tipY = bodyRect.Bottom + float32(arrowHeight)
		arrowColor = th.CardBottom
	}
	arrowPts := [3]win32.D2D1Point2F{
		{X: float32(t.arrowCenter) - (float32(arrowWidth) / 2.0), Y: baseY},
		{X: float32(t.arrowCenter) + (float32(arrowWidth) / 2.0), Y: baseY},
		{X: float32(t.arrowCenter), Y: tipY},
	}
	var arrowBrush uintptr
	if win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, arrowColor, &arrowBrush)) {
		win32.ID2D1DeviceContextEndDraw(context)
		return false
	}
	defer win32.ComRelease(&arrowBrush)

	var arrowGeo, arrowSink uintptr
	if win32.SUCCEEDED(win32.ID2D1Factory1CreatePathGeometry(d2dFactory, &arrowGeo)) && arrowGeo != 0 {
		if win32.SUCCEEDED(win32.ID2D1PathGeometryOpen(arrowGeo, &arrowSink)) && arrowSink != 0 {
			win32.ID2D1GeometrySinkBeginFigure(arrowSink, arrowPts[0], win32.D2D1_FIGURE_BEGIN_FILLED)
			win32.ID2D1GeometrySinkAddLine(arrowSink, arrowPts[1])
			win32.ID2D1GeometrySinkAddLine(arrowSink, arrowPts[2])
			win32.ID2D1GeometrySinkEndFigure(arrowSink, win32.D2D1_FIGURE_END_CLOSED)
			if win32.SUCCEEDED(win32.ID2D1GeometrySinkClose(arrowSink)) {
				win32.ID2D1DeviceContextFillGeometry(context, arrowGeo, arrowBrush)
				win32.ID2D1DeviceContextDrawLine(context, arrowPts[0], arrowPts[2], borderBrush, 1.0)
				win32.ID2D1DeviceContextDrawLine(context, arrowPts[1], arrowPts[2], borderBrush, 1.0)
			}
			win32.ComRelease(&arrowSink)
		}
		win32.ComRelease(&arrowGeo)
	}

	right := float32(t.bodyLeft + bodyWidth - padding)
	left := float32(t.bodyLeft + padding)

	dayText := calendar.ToPersianDigits(strconv.Itoa(content.Jalali.Day))
	var dayTextWidth, dayTextHeight float32
	{
		var probe uintptr
		if win32.SUCCEEDED(win32.IDWriteFactory5CreateTextLayout(dwriteFactory, dayText, dayNumberFormat, 4096.0, 4096.0, &probe)) && probe != 0 {
			var m win32.DWriteTextMetrics
			if win32.SUCCEEDED(win32.IDWriteTextLayoutGetMetrics(probe, &m)) {
				w := m.Width
				if m.WidthIncludingTrailingWhitespace > w {
					w = m.WidthIncludingTrailingWhitespace
				}
				dayTextWidth = float32(math.Ceil(float64(w)))
				dayTextHeight = float32(math.Ceil(float64(m.Height)))
			}
			win32.ComRelease(&probe)
		}
	}

	dayColumnGap := float32(6.0) * s
	if dayColumnGap < 3.0 {
		dayColumnGap = 3.0
	}
	dayBaseWidth := dayTextWidth
	if dayBaseWidth <= 0 {
		dayBaseWidth = 24.0 * s
	}
	dayColumnWidth := dayBaseWidth + dayColumnGap
	contentLeft := left + dayColumnWidth
	dateColumnWidth := 90.0 * s
	columnGap := 8.0 * s
	monthColumnWidth := float32(bodyWidth-(padding*2)) - dayColumnWidth - dateColumnWidth - columnGap
	if monthColumnWidth < 1.0 {
		monthColumnWidth = 1.0
	}
	rowTop := float32(t.bodyTop + padding)

	t.links = t.links[:0]
	t.occasionsToggleRect = win32.RECT{}
	hasEventsBlock := showOccToggle || loadingHeight > 0 || noteLayout != 0 || len(eventLayouts) > 0

	drawSectionSeparator := func() {
		rowTop += float32(separatorGap)
		win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: left, Y: rowTop}, win32.D2D1Point2F{X: right, Y: rowTop}, separatorBrush, 1.0)
		rowTop += 1.0 + float32(padding)
	}

	drawEventsBlock := func() {
		if showOccToggle {
			togRF := win32.D2D1RectF{Left: left, Top: rowTop, Right: right, Bottom: rowTop + float32(occToggleHeight)}
			togRR := win32.D2D1RoundedRect{Rect: togRF, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
			var togBg uintptr
			_ = win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.PillBg, &togBg)
			if togBg != 0 {
				win32.ID2D1DeviceContextFillRoundedRectangle(context, togRR, togBg)
				win32.ComRelease(&togBg)
			}
			tb := separatorBrush
			tt := linkBrush
			if t.hoveredOccToggle {
				tb = linkBrush
				tt = holidayBrush
			}
			win32.ID2D1DeviceContextDrawRoundedRectangle(context, togRR, tb, 1.0)
			togFmt := t.device.CreateTextFormat(11.5*s, win32.DWRITE_TEXT_ALIGNMENT_CENTER, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
			if togFmt != 0 {
				win32.ID2D1DeviceContextDrawText(context, "نمایش مناسبت‌های امروز ▼", togFmt, togRF, tt)
				win32.ComRelease(&togFmt)
			}
			t.occasionsToggleRect = win32.RECT{Left: int32(left), Top: int32(rowTop), Right: int32(right), Bottom: int32(rowTop + float32(occToggleHeight))}
			rowTop += float32(occToggleHeight)
		} else if loadingHeight > 0 {
			dotRadius := float32(2.6) * s
			dotSpacing := float32(8.5) * s
			dotCenterY := rowTop + float32(loadingHeight)*0.5
			phase := float64(win32.GetTickCount64()%900) / 900.0 * 2.0 * math.Pi
			for i := 0; i < 3; i++ {
				wave := 0.5 + 0.5*math.Sin(phase-float64(i)*(2.0*math.Pi/3.0))
				alpha := float32(0.28 + 0.72*wave)
				r := dotRadius * float32(0.75+0.35*wave)
				var dotBrush uintptr
				if win32.SUCCEEDED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, graphics.WithAlpha(th.Accent, alpha), &dotBrush)) && dotBrush != 0 {
					dotX := right - dotRadius - float32(i)*dotSpacing - (2.0 * s)
					win32.ID2D1DeviceContextFillEllipse(context, win32.D2D1Ellipse{
						Point:   win32.D2D1Point2F{X: dotX, Y: dotCenterY},
						RadiusX: r,
						RadiusY: r,
					}, dotBrush)
					win32.ComRelease(&dotBrush)
				}
			}
			dotsTotalW := float32(3)*dotSpacing + (6.0 * s)
			loadingTextRect := win32.D2D1RectF{
				Left:   left,
				Top:    rowTop,
				Right:  right - dotsTotalW,
				Bottom: rowTop + float32(loadingHeight),
			}
			var mutedBrush uintptr
			if win32.SUCCEEDED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Muted, &mutedBrush)) && mutedBrush != 0 {
				win32.ID2D1DeviceContextDrawText(context, loadingNoteText, holidayFormat, loadingTextRect, mutedBrush)
				win32.ComRelease(&mutedBrush)
			}
			rowTop += float32(loadingHeight)
		} else if noteLayout != 0 {
			var mutedBrush uintptr
			_ = win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Muted, &mutedBrush)
			nb := linkBrush
			if mutedBrush != 0 {
				nb = mutedBrush
			}
			win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left, Y: rowTop}, noteLayout, nb)
			win32.ComRelease(&mutedBrush)
			rowTop += float32(noteHeight)
		} else if len(eventLayouts) > 0 {
			for idx, ev := range eventLayouts {
				hovered := idx == t.hoveredLink
				evBrush := occasionBrush
				if ev.holiday || hovered {
					evBrush = holidayBrush
				}
				if ev.layout != 0 {
					win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left, Y: rowTop}, ev.layout, evBrush)
				}
				bulletRadius := 1.9 * s
				if bulletRadius < 1.5 {
					bulletRadius = 1.5
				}
				bulletX := right - bulletRadius - (2.0 * s)
				win32.ID2D1DeviceContextFillEllipse(context, win32.D2D1Ellipse{
					Point:   win32.D2D1Point2F{X: bulletX, Y: rowTop + ev.firstLineCenter},
					RadiusX: bulletRadius,
					RadiusY: bulletRadius,
				}, evBrush)

				t.links = append(t.links, tooltipLinkHit{
					rect: win32.RECT{
						Left:   int32(left),
						Top:    int32(rowTop),
						Right:  int32(right),
						Bottom: int32(rowTop + float32(ev.height)),
					},
					url:  ev.url,
					text: ev.text,
				})
				rowTop += float32(ev.height)
				if idx < len(eventLayouts)-1 {
					rowTop += float32(eventGap)
				}
			}
		}
	}

	drawDatesBlock := func() {
		dateLeft := right - dateColumnWidth
		monthRight := dateLeft - columnGap
		monthLeft := monthRight - monthColumnWidth
		blockTop := rowTop

		if content.Weekday != "" {
			weekdayRect := win32.D2D1RectF{Left: contentLeft, Top: rowTop, Right: right, Bottom: rowTop + float32(headerHeight)}
			brush := textBrush
			if content.Holiday {
				brush = holidayBrush
			}
			win32.ID2D1DeviceContextDrawText(context, content.Weekday, weekdayFormat, weekdayRect, brush)
		}
		rowTop += float32(headerHeight)
		if content.Holiday {
			rowTop += float32(holidayGap)
			holidayRect := win32.D2D1RectF{Left: contentLeft, Top: rowTop, Right: right, Bottom: rowTop + float32(holidayHeight)}
			win32.ID2D1DeviceContextDrawText(context, holidayNoteText, holidayFormat, holidayRect, holidayBrush)
			rowTop += float32(holidayHeight)
		}
		rowTop += float32(headerGap)
		for _, row := range rows {
			dateRect := win32.D2D1RectF{Left: dateLeft, Top: rowTop, Right: right, Bottom: rowTop + float32(rowHeight)}
			monthRect := win32.D2D1RectF{Left: monthLeft, Top: rowTop, Right: monthRight, Bottom: rowTop + float32(rowHeight)}
			win32.ID2D1DeviceContextDrawText(context, row.date, dateFormat, dateRect, textBrush)
			win32.ID2D1DeviceContextDrawText(context, row.month, monthFormat, monthRect, textBrush)
			rowTop += float32(rowHeight)
		}

		measureWidth := func(text string, format uintptr) float32 {
			var probe uintptr
			if win32.SUCCEEDED(win32.IDWriteFactory5CreateTextLayout(dwriteFactory, text, format, 4096.0, 4096.0, &probe)) && probe != 0 {
				defer win32.ComRelease(&probe)
				var m win32.DWriteTextMetrics
				if win32.SUCCEEDED(win32.IDWriteTextLayoutGetMetrics(probe, &m)) {
					w := m.Width
					if m.WidthIncludingTrailingWhitespace > w {
						w = m.WidthIncludingTrailingWhitespace
					}
					return float32(math.Ceil(float64(w)))
				}
			}
			return 0
		}

		textLeftEdge := right
		if content.Weekday != "" {
			if w := measureWidth(content.Weekday, weekdayFormat); w > 0 && right-w < textLeftEdge {
				textLeftEdge = right - w
			}
		}
		for _, row := range rows {
			if w := measureWidth(row.date, dateFormat); w > 0 && right-w < textLeftEdge {
				textLeftEdge = right - w
			}
			if w := measureWidth(row.month, monthFormat); w > 0 && monthRight-w < textLeftEdge {
				textLeftEdge = monthRight - w
			}
		}
		if textLeftEdge < contentLeft {
			textLeftEdge = contentLeft
		}
		dayBandWidth := textLeftEdge - dayColumnGap - left
		if dayTextWidth > dayBandWidth {
			dayBandWidth = dayTextWidth
		}

		dayBoxH := dayTextHeight
		if dayBoxH < 1.0 {
			dayBoxH = 1.0
		}
		var dayLayout uintptr
		if win32.SUCCEEDED(win32.IDWriteFactory5CreateTextLayout(dwriteFactory, dayText, dayNumberFormat, dayBandWidth, dayBoxH, &dayLayout)) && dayLayout != 0 {
			extra := (rowTop - blockTop - dayTextHeight) * 0.5
			if extra < 0 {
				extra = 0
			}
			dayTop := blockTop + extra
			brush := dayNumberBrush
			if content.Holiday {
				brush = holidayBrush
			}
			win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left, Y: dayTop}, dayLayout, brush)
			win32.ComRelease(&dayLayout)
		}
	}

	if layoutOrder == "dates_top" {
		drawDatesBlock()
		if hasEventsBlock {
			drawSectionSeparator()
			drawEventsBlock()
		}
	} else {
		if hasEventsBlock {
			drawEventsBlock()
			drawSectionSeparator()
		}
		drawDatesBlock()
	}

	measureWidth := func(text string, format uintptr) float32 {
		var probe uintptr
		if win32.SUCCEEDED(win32.IDWriteFactory5CreateTextLayout(dwriteFactory, text, format, 4096.0, 4096.0, &probe)) && probe != 0 {
			defer win32.ComRelease(&probe)
			var m win32.DWriteTextMetrics
			if win32.SUCCEEDED(win32.IDWriteTextLayoutGetMetrics(probe, &m)) {
				w := m.Width
				if m.WidthIncludingTrailingWhitespace > w {
					w = m.WidthIncludingTrailingWhitespace
				}
				return float32(math.Ceil(float64(w)))
			}
		}
		return 0
	}

	rowTop += float32(aboutGap)
	win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: left, Y: rowTop}, win32.D2D1Point2F{X: right, Y: rowTop}, separatorBrush, 1.0)
	rowTop += 1.0 + float32(aboutTopGap)

	titleW := measureWidth("سه‌زیج", aboutFormat) + 4.0*s
	if titleW < 36.0*s {
		titleW = 36.0 * s
	}
	t.aboutLabelRect = win32.RECT{
		Left:   int32(right - titleW),
		Top:    int32(rowTop),
		Right:  int32(right),
		Bottom: int32(rowTop + float32(aboutHeight)),
	}
	titleBrush := dayNumberBrush
	if t.hoveredAbout {
		titleBrush = holidayBrush
	}
	win32.ID2D1DeviceContextDrawText(context, "سه‌زیج", aboutFormat,
		win32.D2D1RectF{Left: left + 86.0*s, Top: rowTop, Right: right, Bottom: rowTop + float32(aboutHeight)}, titleBrush)

	var iconHoverBg uintptr
	_ = win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.PillBg, &iconHoverBg)
	defer win32.ComRelease(&iconHoverBg)

	iconSize := roundInt(24.0 * s)
	iconGap := roundInt(4.0 * s)
	iconTop := roundInt(rowTop + (float32(aboutHeight)-float32(iconSize))*0.5)

	t.refreshRect = win32.RECT{Left: int32(left), Top: int32(iconTop), Right: int32(left) + int32(iconSize), Bottom: int32(iconTop + iconSize)}
	t.settingsRect = win32.RECT{Left: t.refreshRect.Right + int32(iconGap), Top: int32(iconTop), Right: t.refreshRect.Right + int32(iconGap) + int32(iconSize), Bottom: int32(iconTop + iconSize)}
	t.aboutRect = win32.RECT{Left: t.settingsRect.Right + int32(iconGap), Top: int32(iconTop), Right: t.settingsRect.Right + int32(iconGap) + int32(iconSize), Bottom: int32(iconTop + iconSize)}

	drawIconButtonBg(context, t.refreshRect, t.hoveredRefresh, iconHoverBg, borderBrush, s)
	refBrush := linkBrush
	if t.hoveredRefresh {
		refBrush = holidayBrush
	}
	DrawRefreshIcon(context, t.refreshRect, refBrush, s)

	drawIconButtonBg(context, t.settingsRect, t.hoveredSettings, iconHoverBg, borderBrush, s)
	setBrush := linkBrush
	if t.hoveredSettings {
		setBrush = holidayBrush
	}
	DrawSettingsIcon(context, t.settingsRect, setBrush, s)

	drawIconButtonBg(context, t.aboutRect, t.hoveredAbout, iconHoverBg, borderBrush, s)
	abBrush := linkBrush
	if t.hoveredAbout {
		abBrush = holidayBrush
	}
	DrawInfoIcon(context, t.aboutRect, abBrush, s)

	if t.hoveredLink >= len(t.links) {
		t.hoveredLink = -1
	}

	if win32.FAILED(win32.ID2D1DeviceContextEndDraw(context)) {
		return false
	}
	return t.surface.Present()
}

func (t *TooltipWindow) refresh() {
	if t.hwnd == 0 || !t.motion.IsVisible() {
		return
	}
	if !t.render(t.lastContent, t.lastClock, t.lastMonitor, t.lastDPI) {
		return
	}
	win32.SetWindowPos(t.hwnd, win32.HWND_TOPMOST, 0, 0, 0, 0,
		win32.SWP_NOMOVE|win32.SWP_NOSIZE|win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
	t.motion.ApplyFrame(t.motion.Alpha(), 0)
}

func (t *TooltipWindow) hitTestLink(screenPoint win32.POINT) int {
	if t.hwnd == 0 || len(t.links) == 0 {
		return -1
	}
	pt := screenPoint
	if !win32.ScreenToClient(t.hwnd, &pt) {
		return -1
	}
	for i, link := range t.links {
		if win32.PtInRect(link.rect, pt) {
			return i
		}
	}
	return -1
}

func (t *TooltipWindow) handleMouseMove(screenPoint win32.POINT) {
	hit := t.hitTestLink(screenPoint)
	pt := screenPoint
	clientOk := t.hwnd != 0 && win32.ScreenToClient(t.hwnd, &pt)
	overAbout := clientOk && (win32.PtInRect(t.aboutRect, pt) || win32.PtInRect(t.aboutLabelRect, pt))
	overSettings := clientOk && win32.PtInRect(t.settingsRect, pt)
	overRefresh := clientOk && win32.PtInRect(t.refreshRect, pt)
	overOccToggle := clientOk && win32.PtInRect(t.occasionsToggleRect, pt)
	if hit != t.hoveredLink || overAbout != t.hoveredAbout || overSettings != t.hoveredSettings || overRefresh != t.hoveredRefresh || overOccToggle != t.hoveredOccToggle {
		t.hoveredLink = hit
		t.hoveredAbout = overAbout
		t.hoveredSettings = overSettings
		t.hoveredRefresh = overRefresh
		t.hoveredOccToggle = overOccToggle
		t.refresh()
	}
	cursorID := uintptr(win32.IDC_ARROW)
	if hit >= 0 || overAbout || overSettings || overRefresh || overOccToggle {
		cursorID = win32.IDC_HAND
	}
	win32.SetCursor(win32.LoadCursor(0, cursorID))
}

func (t *TooltipWindow) handleClick(screenPoint win32.POINT) {
	if t.hwnd != 0 {
		pt := screenPoint
		if win32.ScreenToClient(t.hwnd, &pt) {
			if win32.PtInRect(t.occasionsToggleRect, pt) {
				t.occasionsExpanded = true
				t.hoveredOccToggle = false
				t.refresh()
				return
			}
			if win32.PtInRect(t.aboutRect, pt) || win32.PtInRect(t.aboutLabelRect, pt) {
				if t.aboutHandler != nil {
					t.aboutHandler()
				}
				return
			}
			if win32.PtInRect(t.settingsRect, pt) {
				if t.settingsHandler != nil {
					t.settingsHandler()
				}
				return
			}
			if win32.PtInRect(t.refreshRect, pt) {
				if t.refreshHandler != nil {
					t.refreshHandler()
				}
				return
			}
		}
	}
	hit := t.hitTestLink(screenPoint)
	if hit < 0 || hit >= len(t.links) {
		return
	}
	link := t.links[hit]
	if t.eventHandler != nil {
		t.eventHandler(link.text, link.url)
		return
	}
	url := link.url
	if url == "" {
		url = googleSearchURL(link.text)
	}
	if url != "" {
		win32.ShellExecuteOpen(url, "", win32.SW_SHOWNORMAL)
	}
}

func (t *TooltipWindow) ContainsPoint(point win32.POINT, tolerance int32) bool {
	if t.hwnd == 0 || !t.motion.IsVisible() {
		return false
	}
	var rect win32.RECT
	if !win32.GetWindowRect(t.hwnd, &rect) {
		return false
	}
	if tolerance > 0 {
		win32.InflateRect(&rect, tolerance, tolerance)
	}
	return win32.PtInRect(rect, point)
}

func (t *TooltipWindow) handleMessage(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case win32.WM_NCHITTEST:
		pt := win32.POINT{X: win32.GET_X_LPARAM(lParam), Y: win32.GET_Y_LPARAM(lParam)}
		var rect win32.RECT
		if !win32.GetWindowRect(t.hwnd, &rect) {
			return win32.HTTRANSPARENT
		}
		body := win32.RECT{
			Left:   rect.Left + int32(t.bodyLeft),
			Top:    rect.Top + int32(t.bodyTop),
			Right:  rect.Left + int32(t.bodyLeft+t.bodyWidth),
			Bottom: rect.Top + int32(t.bodyTop+t.bodyHeight),
		}
		if win32.PtInRect(body, pt) {
			return win32.HTCLIENT
		}
		return win32.HTTRANSPARENT
	case win32.WM_MOUSEACTIVATE:
		return win32.MA_NOACTIVATE
	case win32.WM_MOUSEMOVE:
		tme := win32.TRACKMOUSEEVENT{
			DwFlags:   win32.TME_LEAVE,
			HwndTrack: hwnd,
		}
		win32.TrackMouseEvent(&tme)
		var pt win32.POINT
		win32.GetCursorPos(&pt)
		t.handleMouseMove(pt)
		return 0
	case win32.WM_LBUTTONDOWN:
		var pt win32.POINT
		win32.GetCursorPos(&pt)
		t.handleClick(pt)
		return 0
	case win32.WM_LBUTTONUP, win32.WM_RBUTTONDOWN, win32.WM_RBUTTONUP:
		return 0
	case win32.WM_MOUSELEAVE:
		if t.hoveredLink >= 0 || t.hoveredAbout || t.hoveredSettings || t.hoveredRefresh {
			t.hoveredLink = -1
			t.hoveredAbout = false
			t.hoveredSettings = false
			t.hoveredRefresh = false
			t.refresh()
		}
		return 0
	case win32.WM_SETCURSOR, win32.WM_ERASEBKGND:
		return 1
	case win32.WM_PAINT:
		win32.ValidateRect(hwnd)
		return 0
	case win32.WM_TIMER:
		if wParam == tooltipAnimationTimer {
			t.animate()
			return 0
		}
		if wParam == tooltipLoadingTimer {
			if t.lastContent.Loading && t.motion.IsVisible() {
				t.refresh()
			} else {
				t.stopLoadingTimer()
			}
			return 0
		}
	case win32.WM_DESTROY:
		win32.KillTimer(hwnd, tooltipAnimationTimer)
		win32.KillTimer(hwnd, tooltipLoadingTimer)
		return 0
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}

func (t *TooltipWindow) Show(content calendar.PopoverContent, clock, monitor win32.RECT, dpi uint32) bool {
	if t.hwnd == 0 || content.Jalali.Year == 0 {
		return false
	}
	t.lastContent = content
	t.lastClock = clock
	t.lastMonitor = monitor
	t.lastDPI = dpi
	t.hoveredLink = -1
	t.hoveredAbout = false
	t.hoveredSettings = false
	t.hoveredRefresh = false
	t.hoveredOccToggle = false
	t.occasionsExpanded = false
	if !t.render(content, clock, monitor, dpi) {
		return false
	}
	dir := -1
	if t.above {
		dir = 1
	}
	t.motion.BeginShow(t.slideDistance, dir, 125.0)
	t.startAnimationTimer()
	if content.Loading {
		t.startLoadingTimer()
	} else {
		t.stopLoadingTimer()
	}

	win32.SetWindowPos(t.hwnd, win32.HWND_TOPMOST, 0, 0, 0, 0,
		win32.SWP_NOMOVE|win32.SWP_NOSIZE|win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
	if !win32.IsWindowVisible(t.hwnd) {
		win32.ShowWindow(t.hwnd, win32.SW_SHOWNOACTIVATE)
	}
	return true
}

func (t *TooltipWindow) Update(content calendar.PopoverContent, clock, monitor win32.RECT, dpi uint32) bool {
	if t.hwnd == 0 || content.Jalali.Year == 0 || !t.motion.IsVisible() {
		return false
	}
	t.lastContent = content
	t.lastClock = clock
	t.lastMonitor = monitor
	t.lastDPI = dpi
	if !t.render(content, clock, monitor, dpi) {
		return false
	}
	win32.SetWindowPos(t.hwnd, win32.HWND_TOPMOST, 0, 0, 0, 0,
		win32.SWP_NOMOVE|win32.SWP_NOSIZE|win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
	t.motion.ApplyFrame(t.motion.Alpha(), 0)
	if content.Loading {
		t.startLoadingTimer()
	} else {
		t.stopLoadingTimer()
	}
	if !win32.IsWindowVisible(t.hwnd) {
		win32.ShowWindow(t.hwnd, win32.SW_SHOWNOACTIVATE)
	}
	return true
}

func (t *TooltipWindow) Hide() {
	if !t.motion.IsVisible() || t.motion.Phase() == graphics.PhaseHiding {
		return
	}
	t.hoveredLink = -1
	t.hoveredAbout = false
	t.hoveredSettings = false
	t.hoveredRefresh = false
	t.hoveredOccToggle = false
	t.occasionsExpanded = false
	dir := -1
	if t.above {
		dir = 1
	}
	t.motion.BeginHide(t.motion.Alpha(), t.slideDistance, dir, 85.0)
	t.startAnimationTimer()
}

func (t *TooltipWindow) HideNow() {
	t.stopAnimationTimer()
	t.stopLoadingTimer()
	t.hoveredLink = -1
	t.hoveredAbout = false
	t.hoveredSettings = false
	t.hoveredRefresh = false
	t.hoveredOccToggle = false
	t.occasionsExpanded = false
	t.motion.HideNow()
	if t.hwnd != 0 {
		win32.ShowWindow(t.hwnd, win32.SW_HIDE)
	}
}

func (t *TooltipWindow) EnsureTopMost() {
	if t.hwnd == 0 || !t.motion.IsVisible() || !win32.IsWindowVisible(t.hwnd) {
		return
	}
	win32.SetWindowPos(t.hwnd, win32.HWND_TOPMOST, 0, 0, 0, 0,
		win32.SWP_NOMOVE|win32.SWP_NOSIZE|win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
}

func (t *TooltipWindow) animate() {
	if !t.motion.IsAnimating() {
		t.stopAnimationTimer()
		return
	}
	if t.motion.Tick() {
		if t.motion.Phase() == graphics.PhaseHidden {
			t.stopLoadingTimer()
			win32.ShowWindow(t.hwnd, win32.SW_HIDE)
		}
		t.stopAnimationTimer()
	}
}

func (t *TooltipWindow) startLoadingTimer() {
	if t.hwnd == 0 {
		return
	}
	win32.SetTimer(t.hwnd, tooltipLoadingTimer, 50)
}

func (t *TooltipWindow) stopLoadingTimer() {
	if t.hwnd != 0 {
		win32.KillTimer(t.hwnd, tooltipLoadingTimer)
	}
}

func (t *TooltipWindow) startAnimationTimer() {
	if t.hwnd == 0 {
		return
	}
	win32.KillTimer(t.hwnd, tooltipAnimationTimer)
	win32.SetTimer(t.hwnd, tooltipAnimationTimer, 15)
}

func (t *TooltipWindow) stopAnimationTimer() {
	if t.hwnd != 0 {
		win32.KillTimer(t.hwnd, tooltipAnimationTimer)
	}
}
