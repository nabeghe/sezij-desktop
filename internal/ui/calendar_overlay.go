package ui

import (
	"fmt"
	"math"
	"strconv"
	"sync"
	"syscall"
	"unsafe"

	"sezij/internal/calendar"
	"sezij/internal/graphics"
	"sezij/internal/win32"
)

const calendarOverlayClassName = "SezijCalendarOverlayWindow"

var persianWeekdayHeaders = [7]string{"ش", "ی", "د", "س", "چ", "پ", "ج"}

var (
	calOverlayMu        sync.RWMutex
	calOverlayInstances = map[uintptr]*CalendarOverlayWindow{}
	calOverlayNextID    uintptr
	calOverlayWndProcCB = syscall.NewCallback(calOverlayWndProc)
)

func calOverlayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	id := win32.GetWindowLongPtr(hwnd, win32.GWLP_USERDATA)
	if msg == win32.WM_NCCREATE {
		cs := (*win32.CREATESTRUCTW)(unsafe.Pointer(lParam))
		if cs != nil {
			id = cs.LpCreateParams
			win32.SetWindowLongPtr(hwnd, win32.GWLP_USERDATA, id)
		}
	}
	if id != 0 {
		calOverlayMu.RLock()
		self := calOverlayInstances[id]
		calOverlayMu.RUnlock()
		if self != nil {
			return self.handleMessage(hwnd, msg, wParam, lParam)
		}
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}

type overlayCellHit struct {
	rect   win32.RECT
	jalali calendar.Date
}

type overlayOccasionHit struct {
	rect win32.RECT
	text string
	url  string
}

// CalendarOverlayWindow displays a docked companion monthly calendar card right
// beside Windows 11's native Calendar Flyout, allowing day selection and viewing
// or opening that day's occasions from permanent cache or live time.ir data.
type CalendarOverlayWindow struct {
	id              uintptr
	hwnd            uintptr
	device          *graphics.Device
	instance        uintptr
	classRegistered bool
	surface         graphics.CompositionSurface
	visible         bool
	lastFlyout      *calendar.ResolvedCalendarFlyout

	yearEvents      *calendar.YearEventsService
	todayProvider   func() calendar.Snapshot
	eventHandler    func(title, url string)
	refreshHandler  func()
	settingsHandler func()
	aboutHandler    func()

	selectedDate        calendar.Date
	cellHits            []overlayCellHit
	occasionHits        []overlayOccasionHit
	occasionsToggleRect win32.RECT
	occasionsExpanded   bool
	retryRect           win32.RECT
	refreshRect         win32.RECT
	settingsRect        win32.RECT
	aboutRect           win32.RECT
	hoveredOcc          int
	hoveredOccToggle    bool
	hoveredRetry        bool
	hoveredRefresh      bool
	hoveredSettings     bool
	hoveredAbout        bool
	lastOccLoaded       bool
	lastOccPend         bool
	lastOccFailed       bool
	lastOccMode         string
	lastLayoutOrder     string
	lastOccExpanded     bool
}

func NewCalendarOverlayWindow() *CalendarOverlayWindow {
	return &CalendarOverlayWindow{
		hoveredOcc: -1,
	}
}

func (o *CalendarOverlayWindow) SetServices(ye *calendar.YearEventsService, todayProvider func() calendar.Snapshot, eventHandler func(title, url string)) {
	o.yearEvents = ye
	o.todayProvider = todayProvider
	o.eventHandler = eventHandler
}

func (o *CalendarOverlayWindow) SetActionHandlers(onRefresh, onSettings, onAbout func()) {
	o.refreshHandler = onRefresh
	o.settingsHandler = onSettings
	o.aboutHandler = onAbout
}

func (o *CalendarOverlayWindow) Create(device *graphics.Device, instance uintptr) bool {
	if o.hwnd != 0 {
		return true
	}
	o.device = device
	o.instance = instance

	wc := win32.WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(win32.WNDCLASSEXW{})),
		Style:         win32.CS_HREDRAW | win32.CS_VREDRAW,
		LpfnWndProc:   calOverlayWndProcCB,
		HInstance:     instance,
		LpszClassName: win32.UTF16Ptr(calendarOverlayClassName),
	}
	atom, errno := win32.RegisterClassEx(&wc)
	if atom == 0 && errno != win32.ERROR_CLASS_ALREADY_EXISTS {
		o.Destroy()
		return false
	}
	o.classRegistered = true

	calOverlayMu.Lock()
	calOverlayNextID++
	o.id = calOverlayNextID
	calOverlayInstances[o.id] = o
	calOverlayMu.Unlock()

	o.hwnd = win32.CreateWindowEx(
		win32.WS_EX_NOREDIRECTIONBITMAP|win32.WS_EX_TOOLWINDOW|win32.WS_EX_TOPMOST|win32.WS_EX_NOACTIVATE,
		calendarOverlayClassName, "", win32.WS_POPUP,
		0, 0, 0, 0, 0, 0, instance, o.id,
	)
	if o.hwnd == 0 || !o.surface.Initialize(device) || !o.surface.BindWindow(o.hwnd) {
		o.Destroy()
		return false
	}
	return true
}

func (o *CalendarOverlayWindow) Destroy() {
	if o.hwnd != 0 && win32.IsWindow(o.hwnd) {
		win32.DestroyWindow(o.hwnd)
	}
	o.hwnd = 0
	if o.id != 0 {
		calOverlayMu.Lock()
		delete(calOverlayInstances, o.id)
		calOverlayMu.Unlock()
		o.id = 0
	}
	o.visible = false
	o.lastFlyout = nil
	o.surface.Shutdown()
	if o.classRegistered && o.instance != 0 {
		win32.UnregisterClass(calendarOverlayClassName, o.instance)
		o.classRegistered = false
	}
	o.device = nil
}

func (o *CalendarOverlayWindow) Hide() {
	if !o.visible {
		return
	}
	o.visible = false
	o.lastFlyout = nil
	o.hoveredOcc = -1
	o.hoveredOccToggle = false
	o.occasionsExpanded = false
	o.hoveredRetry = false
	if o.hwnd != 0 {
		win32.ShowWindow(o.hwnd, win32.SW_HIDE)
	}
}

func (o *CalendarOverlayWindow) EnsureTopMost() {
	if o.hwnd == 0 || !o.visible || !win32.IsWindowVisible(o.hwnd) {
		return
	}
	win32.SetWindowPos(o.hwnd, win32.HWND_TOPMOST, 0, 0, 0, 0,
		win32.SWP_NOMOVE|win32.SWP_NOSIZE|win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
}

func sameFlyout(a, b *calendar.ResolvedCalendarFlyout) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.FlyoutRect == b.FlyoutRect &&
		a.CalendarRect == b.CalendarRect &&
		a.Year == b.Year &&
		a.Month == b.Month &&
		a.HeaderTitle == b.HeaderTitle &&
		a.HeaderSub == b.HeaderSub &&
		a.DPI == b.DPI &&
		len(a.Cells) == len(b.Cells)
}

func (o *CalendarOverlayWindow) dayOccasions(jalDate calendar.Date) (occasions []calendar.Occasion, holiday bool, loaded bool, pending bool, failed bool) {
	todayG := calendar.LocalGregorian()
	todayJ := calendar.GregorianToJalali(todayG.Year, todayG.Month, todayG.Day)
	if calendar.SameDate(jalDate, todayJ) && o.todayProvider != nil {
		snap := o.todayProvider()
		if snap.Valid && calendar.SameDate(snap.Jalali, todayJ) {
			return snap.Occasions, snap.Holiday, true, false, false
		}
	}
	if o.yearEvents != nil {
		return o.yearEvents.GetDay(jalDate)
	}
	return nil, false, false, false, false
}

func (o *CalendarOverlayWindow) Sync(flyout *calendar.ResolvedCalendarFlyout) bool {
	if o.hwnd == 0 {
		return false
	}
	if flyout == nil || len(flyout.Cells) == 0 {
		o.Hide()
		return true
	}

	// Default selectedDate when opening or switching month.
	if o.selectedDate.Year == 0 || !o.visible ||
		(o.lastFlyout != nil && (o.lastFlyout.Year != flyout.Year || o.lastFlyout.Month != flyout.Month)) {
		todayG := calendar.LocalGregorian()
		todayJ := calendar.GregorianToJalali(todayG.Year, todayG.Month, todayG.Day)
		if todayJ.Year == flyout.Year && todayJ.Month == flyout.Month {
			o.selectedDate = todayJ
		} else {
			o.selectedDate = calendar.Date{Year: flyout.Year, Month: flyout.Month, Day: 1}
		}
		o.hoveredOcc = -1
		o.occasionsExpanded = false
	}

	cfg := calendar.LoadConfig()
	occMode := calendar.NormalizePopoverOccasionsMode(cfg.PopoverOccasionsMode)
	layoutOrder := calendar.NormalizePopoverLayoutOrder(cfg.PopoverLayoutOrder)

	_, _, loaded, pending, failed := o.dayOccasions(o.selectedDate)
	if o.visible && sameFlyout(o.lastFlyout, flyout) &&
		loaded == o.lastOccLoaded && pending == o.lastOccPend && failed == o.lastOccFailed &&
		occMode == o.lastOccMode && layoutOrder == o.lastLayoutOrder && o.occasionsExpanded == o.lastOccExpanded {
		return true
	}

	if !o.render(flyout) {
		return false
	}
	cp := *flyout
	cp.Cells = append([]calendar.ResolvedFlyoutCell(nil), flyout.Cells...)
	o.lastFlyout = &cp
	o.lastOccLoaded = loaded
	o.lastOccPend = pending
	o.lastOccFailed = failed
	o.lastOccMode = occMode
	o.lastLayoutOrder = layoutOrder
	o.lastOccExpanded = o.occasionsExpanded
	o.visible = true
	if !win32.IsWindowVisible(o.hwnd) {
		win32.ShowWindow(o.hwnd, win32.SW_SHOWNOACTIVATE)
	}
	return true
}

func (o *CalendarOverlayWindow) render(flyout *calendar.ResolvedCalendarFlyout) bool {
	context := o.surface.Context()
	dwriteFactory := o.device.TextFactory()
	if context == 0 || dwriteFactory == 0 {
		return false
	}

	dpi := flyout.DPI
	if dpi == 0 {
		dpi = 96
	}
	s := (float32(dpi) / 96.0) * graphics.FontScale()

	rows := len(flyout.Cells) / 7
	if rows <= 0 {
		return false
	}

	margin := maxInt(8, roundInt(10.0*s))
	pad := maxInt(12, roundInt(16.0*s))
	cellW := maxInt(36, roundInt(42.0*s))
	cellH := maxInt(34, roundInt(38.0*s))
	headerH := maxInt(26, roundInt(30.0*s))
	weekdayH := maxInt(20, roundInt(24.0*s))
	sepGap := maxInt(6, roundInt(8.0*s))
	radius := float32(maxInt(10, roundInt(15.0*s)))

	gridW := cellW * 7
	gridH := cellH * rows
	bodyW := gridW + pad*2

	titleFormat := o.device.CreateTextFormat(15.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	defer win32.ComRelease(&titleFormat)
	subFormat := o.device.CreateTextFormat(11.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_LEFT_TO_RIGHT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	defer win32.ComRelease(&subFormat)
	weekFormat := o.device.CreateTextFormat(11.5*s, win32.DWRITE_TEXT_ALIGNMENT_CENTER, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	defer win32.ComRelease(&weekFormat)
	jalDayFormat := o.device.CreateTextFormat(14.0*s, win32.DWRITE_TEXT_ALIGNMENT_CENTER, win32.DWRITE_READING_DIRECTION_LEFT_TO_RIGHT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	defer win32.ComRelease(&jalDayFormat)
	gregDayFormat := o.device.CreateTextFormat(8.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_LEFT_TO_RIGHT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	defer win32.ComRelease(&gregDayFormat)
	occTitleFormat := o.device.CreateTextFormat(12.0*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	defer win32.ComRelease(&occTitleFormat)
	occFormat := o.device.CreateTextFormat(11.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_NEAR)
	defer win32.ComRelease(&occFormat)

	if titleFormat == 0 || subFormat == 0 || weekFormat == 0 || jalDayFormat == 0 || gregDayFormat == 0 || occTitleFormat == 0 || occFormat == 0 {
		return false
	}

	cfg := calendar.LoadConfig()
	occMode := calendar.NormalizePopoverOccasionsMode(cfg.PopoverOccasionsMode)
	layoutOrder := calendar.NormalizePopoverLayoutOrder(cfg.PopoverLayoutOrder)
	showOccToggle := occMode == "on_click" && !o.occasionsExpanded

	// Measure selected day occasions panel.
	occasions, dayHoliday, loaded, pending, failed := o.dayOccasions(o.selectedDate)
	selGreg := calendar.JalaliToGregorian(o.selectedDate.Year, o.selectedDate.Month, o.selectedDate.Day)
	selTitle := fmt.Sprintf("%s %s %s %s",
		calendar.WeekdayName(selGreg),
		calendar.ToPersianDigits(strconv.Itoa(o.selectedDate.Day)),
		calendar.JalaliMonthName(o.selectedDate.Month),
		calendar.ToPersianDigits(strconv.Itoa(o.selectedDate.Year)),
	)
	if dayHoliday {
		selTitle += "  (تعطیل)"
	}

	type occLayout struct {
		text    string
		url     string
		holiday bool
		layout  uintptr
		height  float32
	}
	var occLayouts []occLayout
	defer func() {
		for i := range occLayouts {
			win32.ComRelease(&occLayouts[i].layout)
		}
	}()

	occToggleH := float32(maxInt(22, roundInt(26.0*s)))
	occAreaH := float32(22.0 * s) // selected day header line
	bulletSpace := 12.0 * s
	if showOccToggle {
		occAreaH += 4.0*s + occToggleH
	} else if loaded && len(occasions) > 0 {
		maxShow := len(occasions)
		if maxShow > 4 {
			maxShow = 4
		}
		for i := 0; i < maxShow; i++ {
			occ := occasions[i]
			var lay uintptr
			h := float32(18.0 * s)
			if win32.SUCCEEDED(win32.IDWriteFactory5CreateTextLayout(dwriteFactory, occ.Text, occFormat, float32(gridW)-bulletSpace, 4096.0, &lay)) && lay != 0 {
				var m win32.DWriteTextMetrics
				if win32.SUCCEEDED(win32.IDWriteTextLayoutGetMetrics(lay, &m)) {
					h = float32(math.Ceil(float64(m.Height + 1.0)))
				}
			}
			occLayouts = append(occLayouts, occLayout{text: occ.Text, url: occ.URL, holiday: occ.Holiday, layout: lay, height: h})
			occAreaH += 4.0*s + h
		}
	} else {
		occAreaH += 22.0 * s
	}

	footerH := maxInt(26, roundInt(28.0*s))
	calendarBlockH := headerH + sepGap + 1 + sepGap + weekdayH + gridH
	bodyH := pad + calendarBlockH + sepGap + 1 + sepGap + roundInt(occAreaH) + sepGap + 1 + sepGap + footerH + pad
	winW := bodyW + margin*2
	winH := bodyH + margin*2

	anchor := flyout.CalendarRect
	if flyout.FlyoutRect.Right > flyout.FlyoutRect.Left {
		if flyout.FlyoutRect.Left < anchor.Left {
			anchor.Left = flyout.FlyoutRect.Left
		}
		if flyout.FlyoutRect.Bottom > anchor.Bottom {
			anchor.Bottom = flyout.FlyoutRect.Bottom
		}
	}
	mon := flyout.MonitorRect
	if mon.Right <= mon.Left {
		mon = win32.RECT{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	}

	gap := maxInt(6, roundInt(8.0*s))
	winX := int(anchor.Left) - gap - winW + margin
	if winX < int(mon.Left)+4 {
		winX = int(anchor.Right) + gap - margin
	}
	winX = clampInt(winX, int(mon.Left)+4, maxInt(int(mon.Left)+4, int(mon.Right)-winW-4))

	winY := int(anchor.Bottom) - winH + margin
	winY = clampInt(winY, int(mon.Top)+4, maxInt(int(mon.Top)+4, int(mon.Bottom)-winH-4))

	win32.SetWindowPos(o.hwnd, win32.HWND_TOPMOST, int32(winX), int32(winY), int32(winW), int32(winH),
		win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
	if !o.surface.EnsureSurface(winW, winH) {
		return false
	}

	win32.ID2D1DeviceContextBeginDraw(context)
	win32.ID2D1DeviceContextSetTransform(context, win32.Matrix3x2Identity())
	win32.ID2D1DeviceContextClear(context, win32.D2D1ColorF{})

	bodyRect := win32.D2D1RectF{
		Left:   float32(margin),
		Top:    float32(margin),
		Right:  float32(margin + bodyW),
		Bottom: float32(margin + bodyH),
	}
	bodyShape := win32.D2D1RoundedRect{Rect: bodyRect, RadiusX: radius, RadiusY: radius}

	bodyBrush := graphics.CreateCardBrush(context, bodyRect)
	if bodyBrush == 0 {
		win32.ID2D1DeviceContextEndDraw(context)
		return false
	}
	defer win32.ComRelease(&bodyBrush)

	var borderBrush, textBrush, mutedBrush, subBrush, holidayBrush, sepBrush, todayBgBrush, todayTextBrush, selBgBrush, linkBrush uintptr
	defer func() {
		win32.ComRelease(&borderBrush)
		win32.ComRelease(&textBrush)
		win32.ComRelease(&mutedBrush)
		win32.ComRelease(&subBrush)
		win32.ComRelease(&holidayBrush)
		win32.ComRelease(&sepBrush)
		win32.ComRelease(&todayBgBrush)
		win32.ComRelease(&todayTextBrush)
		win32.ComRelease(&selBgBrush)
		win32.ComRelease(&linkBrush)
	}()

	th := graphics.CurrentTheme()
	if win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Border, &borderBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Text, &textBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, graphics.WithAlpha(th.Muted, 0.55), &mutedBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.SubText, &subBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Holiday, &holidayBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Separator, &sepBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Accent, &todayBgBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.AccentText, &todayTextBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, graphics.WithAlpha(th.Accent, 0.16), &selBgBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Accent, &linkBrush)) {
		win32.ID2D1DeviceContextEndDraw(context)
		return false
	}

	win32.ID2D1DeviceContextFillRoundedRectangle(context, bodyShape, bodyBrush)
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, bodyShape, borderBrush, 1.0)

	left := bodyRect.Left + float32(pad)
	right := bodyRect.Right - float32(pad)
	y := bodyRect.Top + float32(pad)

	var iconHoverBg uintptr
	_ = win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.PillBg, &iconHoverBg)
	defer win32.ComRelease(&iconHoverBg)

	o.cellHits = o.cellHits[:0]
	o.occasionHits = o.occasionHits[:0]
	o.occasionsToggleRect = win32.RECT{}
	o.retryRect = win32.RECT{}

	drawCalendarBlock := func() {
		headerRect := win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + float32(headerH)}
		win32.ID2D1DeviceContextDrawText(context, flyout.HeaderTitle, titleFormat, headerRect, textBrush)
		if flyout.HeaderSub != "" {
			subR := win32.D2D1RectF{Left: left, Top: y, Right: right - 120.0*s, Bottom: y + float32(headerH)}
			win32.ID2D1DeviceContextDrawText(context, flyout.HeaderSub, subFormat, subR, subBrush)
		}
		y += float32(headerH) + float32(sepGap)

		win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: left, Y: y}, win32.D2D1Point2F{X: right, Y: y}, sepBrush, 1.0)
		y += 1.0 + float32(sepGap)

		for col := 0; col < 7; col++ {
			cRight := right - float32(col*cellW)
			cLeft := cRight - float32(cellW)
			wRect := win32.D2D1RectF{Left: cLeft, Top: y, Right: cRight, Bottom: y + float32(weekdayH)}
			b := subBrush
			if col == 6 {
				b = holidayBrush
			}
			win32.ID2D1DeviceContextDrawText(context, persianWeekdayHeaders[col], weekFormat, wRect, b)
		}
		y += float32(weekdayH)

		todayGreg := calendar.LocalGregorian()
		for idx, cell := range flyout.Cells {
			row := idx / 7
			col := idx % 7
			cRight := right - float32(col*cellW)
			cLeft := cRight - float32(cellW)
			cTop := y + float32(row*cellH)
			cBottom := cTop + float32(cellH)

			o.cellHits = append(o.cellHits, overlayCellHit{
				rect:   win32.RECT{Left: int32(cLeft), Top: int32(cTop), Right: int32(cRight), Bottom: int32(cBottom)},
				jalali: cell.Jalali,
			})

			isToday := calendar.SameDate(cell.Gregorian, todayGreg)
			isSelected := calendar.SameDate(cell.Jalali, o.selectedDate)
			inset := 2.0 * s
			cRect := win32.D2D1RectF{Left: cLeft + inset, Top: cTop + inset, Right: cRight - inset, Bottom: cBottom - inset}
			cRR := win32.D2D1RoundedRect{Rect: cRect, RadiusX: 8.0 * s, RadiusY: 8.0 * s}
			if isToday {
				win32.ID2D1DeviceContextFillRoundedRectangle(context, cRR, todayBgBrush)
			} else if isSelected {
				win32.ID2D1DeviceContextFillRoundedRectangle(context, cRR, selBgBrush)
				win32.ID2D1DeviceContextDrawRoundedRectangle(context, cRR, linkBrush, 1.2)
			}
			if isToday && isSelected {
				win32.ID2D1DeviceContextDrawRoundedRectangle(context, cRR, textBrush, 1.2)
			}

			jalBrush := textBrush
			gregBrush := subBrush
			if isToday {
				jalBrush = todayTextBrush
				gregBrush = todayTextBrush
			} else if !cell.IsMainMonth {
				jalBrush = mutedBrush
				gregBrush = mutedBrush
			} else if cell.IsFriday {
				jalBrush = holidayBrush
			}

			jalRect := win32.D2D1RectF{Left: cLeft, Top: cTop + 2.0*s, Right: cRight, Bottom: cBottom - 8.0*s}
			win32.ID2D1DeviceContextDrawText(context, cell.PrimaryLabel, jalDayFormat, jalRect, jalBrush)

			gregText := strconv.Itoa(cell.Gregorian.Day)
			gregRect := win32.D2D1RectF{Left: cLeft + 4.0*s, Top: cBottom - 13.0*s, Right: cRight - 2.0*s, Bottom: cBottom - 1.5*s}
			win32.ID2D1DeviceContextDrawText(context, gregText, gregDayFormat, gregRect, gregBrush)
		}
		y += float32(gridH)
	}

	drawOccasionsBlock := func() {
		selHeaderBr := textBrush
		if dayHoliday {
			selHeaderBr = holidayBrush
		}
		win32.ID2D1DeviceContextDrawText(context, selTitle, occTitleFormat,
			win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 20.0*s}, selHeaderBr)
		y += 22.0 * s

		if showOccToggle {
			y += 4.0 * s
			togRF := win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + occToggleH}
			togRR := win32.D2D1RoundedRect{Rect: togRF, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
			if iconHoverBg != 0 {
				win32.ID2D1DeviceContextFillRoundedRectangle(context, togRR, iconHoverBg)
			}
			tb := sepBrush
			tt := linkBrush
			if o.hoveredOccToggle {
				tb = linkBrush
				tt = holidayBrush
			}
			win32.ID2D1DeviceContextDrawRoundedRectangle(context, togRR, tb, 1.0)
			togFmt := o.device.CreateTextFormat(11.5*s, win32.DWRITE_TEXT_ALIGNMENT_CENTER, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
			if togFmt != 0 {
				win32.ID2D1DeviceContextDrawText(context, "نمایش مناسبت‌های این روز ▼", togFmt, togRF, tt)
				win32.ComRelease(&togFmt)
			}
			o.occasionsToggleRect = win32.RECT{Left: int32(left), Top: int32(y), Right: int32(right), Bottom: int32(y + occToggleH)}
			y += occToggleH
		} else if loaded && len(occLayouts) > 0 {
			for idx, ol := range occLayouts {
				y += 4.0 * s
				br := subBrush
				if ol.holiday || idx == o.hoveredOcc {
					br = holidayBrush
				}
				if ol.layout != 0 {
					win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left, Y: y}, ol.layout, br)
				}
				win32.ID2D1DeviceContextFillEllipse(context, win32.D2D1Ellipse{
					Point:   win32.D2D1Point2F{X: right - 3.0*s, Y: y + 9.0*s},
					RadiusX: 1.8 * s,
					RadiusY: 1.8 * s,
				}, br)
				o.occasionHits = append(o.occasionHits, overlayOccasionHit{
					rect: win32.RECT{Left: int32(left), Top: int32(y), Right: int32(right), Bottom: int32(y + ol.height)},
					text: ol.text,
					url:  ol.url,
				})
				y += ol.height
			}
		} else if pending {
			win32.ID2D1DeviceContextDrawText(context, "در حال دریافت مناسبت‌ها...", occTitleFormat,
				win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 20.0*s}, subBrush)
			y += 22.0 * s
		} else if failed {
			win32.ID2D1DeviceContextDrawText(context, "دریافت مناسبت‌ها ناموفق بود", occTitleFormat,
				win32.D2D1RectF{Left: left + 65.0*s, Top: y, Right: right, Bottom: y + 20.0*s}, subBrush)
			o.retryRect = win32.RECT{Left: int32(left), Top: int32(y), Right: int32(left + 62.0*s), Bottom: int32(y + 20.0*s)}
			rBr := linkBrush
			if o.hoveredRetry {
				rBr = holidayBrush
			}
			win32.ID2D1DeviceContextDrawText(context, "تلاش مجدد", subFormat,
				win32.D2D1RectF{Left: left, Top: y, Right: left + 62.0*s, Bottom: y + 20.0*s}, rBr)
			y += 22.0 * s
		} else {
			win32.ID2D1DeviceContextDrawText(context, "مناسبتی برای این روز ثبت نشده است.", occTitleFormat,
				win32.D2D1RectF{Left: left, Top: y, Right: right, Bottom: y + 20.0*s}, subBrush)
			y += 22.0 * s
		}
	}

	if layoutOrder == "dates_top" {
		drawCalendarBlock()
		y += float32(sepGap)
		win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: left, Y: y}, win32.D2D1Point2F{X: right, Y: y}, sepBrush, 1.0)
		y += 1.0 + float32(sepGap)
		drawOccasionsBlock()
	} else {
		drawOccasionsBlock()
		y += float32(sepGap)
		win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: left, Y: y}, win32.D2D1Point2F{X: right, Y: y}, sepBrush, 1.0)
		y += 1.0 + float32(sepGap)
		drawCalendarBlock()
	}

	// Bottom footer bar (matching TooltipWindow)
	y += float32(sepGap)
	win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: left, Y: y}, win32.D2D1Point2F{X: right, Y: y}, sepBrush, 1.0)
	y += 1.0 + float32(sepGap)

	iconSize := roundInt(24.0 * s)
	iconGap := roundInt(4.0 * s)
	iconTop := roundInt(y + (float32(footerH)-float32(iconSize))*0.5)
	o.refreshRect = win32.RECT{Left: int32(left), Top: int32(iconTop), Right: int32(left) + int32(iconSize), Bottom: int32(iconTop + iconSize)}
	o.settingsRect = win32.RECT{Left: o.refreshRect.Right + int32(iconGap), Top: int32(iconTop), Right: o.refreshRect.Right + int32(iconGap) + int32(iconSize), Bottom: int32(iconTop + iconSize)}
	o.aboutRect = win32.RECT{Left: o.settingsRect.Right + int32(iconGap), Top: int32(iconTop), Right: o.settingsRect.Right + int32(iconGap) + int32(iconSize), Bottom: int32(iconTop + iconSize)}

	drawIconButtonBg(context, o.refreshRect, o.hoveredRefresh, iconHoverBg, borderBrush, s)
	rBrush := linkBrush
	if o.hoveredRefresh {
		rBrush = holidayBrush
	}
	DrawRefreshIcon(context, o.refreshRect, rBrush, s)

	drawIconButtonBg(context, o.settingsRect, o.hoveredSettings, iconHoverBg, borderBrush, s)
	sBrush := linkBrush
	if o.hoveredSettings {
		sBrush = holidayBrush
	}
	DrawSettingsIcon(context, o.settingsRect, sBrush, s)

	drawIconButtonBg(context, o.aboutRect, o.hoveredAbout, iconHoverBg, borderBrush, s)
	aBrush := linkBrush
	if o.hoveredAbout {
		aBrush = holidayBrush
	}
	DrawInfoIcon(context, o.aboutRect, aBrush, s)

	win32.ID2D1DeviceContextDrawText(context, "سه‌زیج", occTitleFormat,
		win32.D2D1RectF{Left: left + 86.0*s, Top: y, Right: right, Bottom: y + float32(footerH)}, subBrush)

	if win32.FAILED(win32.ID2D1DeviceContextEndDraw(context)) {
		return false
	}
	return o.surface.Present()
}

func (o *CalendarOverlayWindow) handleMessage(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case win32.WM_NCHITTEST:
		return win32.HTCLIENT
	case win32.WM_MOUSEACTIVATE:
		return win32.MA_NOACTIVATE
	case win32.WM_MOUSEMOVE:
		var pt win32.POINT
		win32.GetCursorPos(&pt)
		if win32.ScreenToClient(hwnd, &pt) {
			hitOcc := -1
			for i, oh := range o.occasionHits {
				if win32.PtInRect(oh.rect, pt) {
					hitOcc = i
					break
				}
			}
			overOccToggle := win32.PtInRect(o.occasionsToggleRect, pt)
			overRetry := win32.PtInRect(o.retryRect, pt)
			overRefresh := win32.PtInRect(o.refreshRect, pt)
			overSettings := win32.PtInRect(o.settingsRect, pt)
			overAbout := win32.PtInRect(o.aboutRect, pt)
			overCell := false
			for _, ch := range o.cellHits {
				if win32.PtInRect(ch.rect, pt) {
					overCell = true
					break
				}
			}
			if hitOcc != o.hoveredOcc || overOccToggle != o.hoveredOccToggle || overRetry != o.hoveredRetry ||
				overRefresh != o.hoveredRefresh || overSettings != o.hoveredSettings || overAbout != o.hoveredAbout {
				o.hoveredOcc = hitOcc
				o.hoveredOccToggle = overOccToggle
				o.hoveredRetry = overRetry
				o.hoveredRefresh = overRefresh
				o.hoveredSettings = overSettings
				o.hoveredAbout = overAbout
				if o.lastFlyout != nil {
					o.render(o.lastFlyout)
				}
			}
			cid := uintptr(win32.IDC_ARROW)
			if hitOcc >= 0 || overOccToggle || overRetry || overRefresh || overSettings || overAbout || overCell {
				cid = win32.IDC_HAND
			}
			win32.SetCursor(win32.LoadCursor(0, cid))
		}
		return 0
	case win32.WM_SETCURSOR:
		return 1
	case win32.WM_LBUTTONDOWN:
		var pt win32.POINT
		win32.GetCursorPos(&pt)
		if win32.ScreenToClient(hwnd, &pt) {
			if win32.PtInRect(o.refreshRect, pt) {
				if o.refreshHandler != nil {
					o.refreshHandler()
				}
				if o.lastFlyout != nil {
					o.render(o.lastFlyout)
				}
				return 0
			}
			if win32.PtInRect(o.settingsRect, pt) {
				if o.settingsHandler != nil {
					o.settingsHandler()
				}
				return 0
			}
			if win32.PtInRect(o.aboutRect, pt) {
				if o.aboutHandler != nil {
					o.aboutHandler()
				}
				return 0
			}
			if win32.PtInRect(o.occasionsToggleRect, pt) {
				o.occasionsExpanded = true
				o.hoveredOccToggle = false
				if o.lastFlyout != nil {
					o.render(o.lastFlyout)
				}
				return 0
			}
			if win32.PtInRect(o.retryRect, pt) {
				if o.yearEvents != nil && o.selectedDate.Year > 0 {
					o.yearEvents.ForceRefresh(o.selectedDate.Year)
					if o.lastFlyout != nil {
						o.render(o.lastFlyout)
					}
				}
				return 0
			}
			for _, oh := range o.occasionHits {
				if win32.PtInRect(oh.rect, pt) {
					if o.eventHandler != nil {
						o.eventHandler(oh.text, oh.url)
					}
					return 0
				}
			}
			for _, ch := range o.cellHits {
				if win32.PtInRect(ch.rect, pt) {
					o.selectedDate = ch.jalali
					o.hoveredOcc = -1
					if o.lastFlyout != nil {
						o.render(o.lastFlyout)
					}
					return 0
				}
			}
		}
		return 0
	case win32.WM_ERASEBKGND:
		return 1
	case win32.WM_PAINT:
		win32.ValidateRect(hwnd)
		return 0
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}
