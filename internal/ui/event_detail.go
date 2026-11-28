package ui

import (
	"math"
	"os"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"sezji/internal/calendar"
	"sezji/internal/graphics"
	"sezji/internal/win32"
)

const (
	eventDetailClassName  = "SezjiEventDetailWindow"
	eventDetailAnimTimer  = 1
	eventDetailLoadTimer  = 2
	eventDetailCopyTimer  = 3
	wmEventDetailLoaded   = win32.WM_APP + 10
	eventLoadingText      = "در حال دریافت جزئیات مناسبت..."
	eventNoDetailText     = "جزئیات بیشتری برای این مناسبت ثبت نشده است."
	eventFetchFailedText  = "ارتباط با time.ir برقرار نشد. اتصال اینترنت را بررسی کرده و دوباره تلاش کنید."
	eventOpenBrowserText  = "مشاهده در مرورگر"
	eventRefreshText      = "بروزرسانی"
	eventRefreshingText   = "در حال بروزرسانی..."
	eventBackText         = "بازگشت"
	eventRetryText        = "تلاش مجدد"
	eventCopyTextLabel    = "کپی متن"
	eventCopyImageLabel   = "کپی تصویر"
	eventSaveImageLabel   = "ذخیره تصویر"
	eventCopiedLabel      = "✓ کپی شد"
	eventSavedLabel       = "✓ ذخیره شد"
)

var (
	eventDetailMu        sync.RWMutex
	eventDetailInstances = map[uintptr]*EventDetailWindow{}
	eventDetailNextID    uintptr
	eventDetailWndProcCB = syscall.NewCallback(eventDetailWndProc)
)

func eventDetailWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	id := win32.GetWindowLongPtr(hwnd, win32.GWLP_USERDATA)
	if msg == win32.WM_NCCREATE {
		cs := (*win32.CREATESTRUCTW)(unsafe.Pointer(lParam))
		if cs != nil {
			id = cs.LpCreateParams
			win32.SetWindowLongPtr(hwnd, win32.GWLP_USERDATA, id)
		}
	}
	if id != 0 {
		eventDetailMu.RLock()
		self := eventDetailInstances[id]
		eventDetailMu.RUnlock()
		if self != nil {
			return self.handleMessage(hwnd, msg, wParam, lParam)
		}
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}

type eventTarget uint8

const (
	eventTargetNone eventTarget = iota
	eventTargetClose
	eventTargetBack
	eventTargetRefresh
	eventTargetRetry
	eventTargetCopyText
	eventTargetCopyImage
	eventTargetSaveImage
	eventTargetBrowser
	eventTargetThumb
)

type EventDetailWindow struct {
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

	closeRect     win32.RECT
	backRect      win32.RECT
	refreshRect   win32.RECT
	retryRect     win32.RECT
	copyTextRect  win32.RECT
	copyImageRect win32.RECT
	saveImageRect win32.RECT
	browserRect   win32.RECT
	thumbRect     win32.RECT
	trackTop      float32
	trackH        float32
	thumbH        float32
	hovered       eventTarget

	draggingThumb   bool
	dragStartY      int32
	dragStartScroll float32
	inModalDialog   bool

	copiedTextUntil  uint64
	copiedImageUntil uint64
	savedImageUntil  uint64

	mu            sync.Mutex
	cache         map[string]calendar.EventDetail
	pendingSeq    uint64
	pendingResult *calendar.EventDetail
	pendingFailed bool

	seq                uint64
	loading            bool
	refreshing         bool
	failed             bool
	allowOpenInBrowser bool
	onBack             func()
	title              string
	url                string
	detail             calendar.EventDetail
	bitmap             uintptr
	bitmapURL          string
	bitmapW            uint32
	bitmapH            uint32
	scrollY            float32
	maxScroll          float32

	slideDistance int
}

func NewEventDetailWindow() *EventDetailWindow {
	return &EventDetailWindow{
		motion:        graphics.NewCardMotion(),
		dpi:           96,
		radius:        16.0,
		scale:         1.0,
		slideDistance: 8,
		cache:         make(map[string]calendar.EventDetail),
	}
}

func (e *EventDetailWindow) Create(device *graphics.Device, instance uintptr) bool {
	if e.hwnd != 0 {
		return true
	}
	e.device = device
	e.instance = instance

	wc := win32.WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(win32.WNDCLASSEXW{})),
		Style:         win32.CS_HREDRAW | win32.CS_VREDRAW,
		LpfnWndProc:   eventDetailWndProcCB,
		HInstance:     instance,
		HCursor:       win32.LoadCursor(0, win32.IDC_ARROW),
		LpszClassName: win32.UTF16Ptr(eventDetailClassName),
	}
	atom, errno := win32.RegisterClassEx(&wc)
	if atom == 0 && errno != win32.ERROR_CLASS_ALREADY_EXISTS {
		e.Destroy()
		return false
	}
	e.classRegistered = true

	eventDetailMu.Lock()
	eventDetailNextID++
	e.id = eventDetailNextID
	eventDetailInstances[e.id] = e
	eventDetailMu.Unlock()

	e.hwnd = win32.CreateWindowEx(
		win32.WS_EX_NOREDIRECTIONBITMAP|win32.WS_EX_TOOLWINDOW|win32.WS_EX_TOPMOST,
		eventDetailClassName, "", win32.WS_POPUP,
		0, 0, 0, 0, 0, 0, instance, e.id,
	)
	if e.hwnd == 0 || !e.surface.Initialize(device) || !e.surface.BindWindow(e.hwnd) {
		e.Destroy()
		return false
	}
	e.motion.Attach(device.CompositionDevice(), e.surface.Visual(), e.surface.Effects())
	return true
}

func (e *EventDetailWindow) releaseBitmap() {
	win32.ComRelease(&e.bitmap)
	e.bitmapURL = ""
	e.bitmapW = 0
	e.bitmapH = 0
}

func (e *EventDetailWindow) Destroy() {
	if e.hwnd != 0 {
		win32.KillTimer(e.hwnd, eventDetailAnimTimer)
		win32.KillTimer(e.hwnd, eventDetailLoadTimer)
		win32.KillTimer(e.hwnd, eventDetailCopyTimer)
		if win32.IsWindow(e.hwnd) {
			win32.DestroyWindow(e.hwnd)
		}
	}
	e.hwnd = 0
	e.releaseBitmap()
	if e.id != 0 {
		eventDetailMu.Lock()
		delete(eventDetailInstances, e.id)
		eventDetailMu.Unlock()
		e.id = 0
	}
	e.surface.Shutdown()
	e.motion.Attach(0, 0, 0)
	if e.classRegistered && e.instance != 0 {
		win32.UnregisterClass(eventDetailClassName, e.instance)
		e.classRegistered = false
	}
	e.device = nil
	e.hovered = eventTargetNone
}

func (e *EventDetailWindow) startFetch(force bool) {
	if e.url == "" {
		return
	}
	e.seq++
	curSeq := e.seq
	e.refreshing = true
	e.failed = false
	if force && len(e.detail.Blocks) == 0 && len(e.detail.ImageData) == 0 {
		e.loading = true
	}
	win32.SetTimer(e.hwnd, eventDetailLoadTimer, 50)
	hwnd := e.hwnd
	fetchURL := e.url
	go func() {
		det, ok := calendar.FetchEventDetail(fetchURL)
		e.mu.Lock()
		if ok {
			e.cache[fetchURL] = det
			e.pendingSeq = curSeq
			cp := det
			e.pendingResult = &cp
			e.pendingFailed = false
		} else {
			e.pendingSeq = curSeq
			e.pendingResult = nil
			e.pendingFailed = true
		}
		e.mu.Unlock()
		win32.PostMessage(hwnd, wmEventDetailLoaded, uintptr(curSeq), 0)
	}()
}

// SetAvoidRect configures a screen rectangle (such as Windows 11's Calendar Flyout
// in ZBID_IMMERSIVE_NOTIFICATIONS) that EventDetailWindow must dock beside instead
// of overlapping.
func (e *EventDetailWindow) SetAvoidRect(rect win32.RECT, active bool) {
	e.avoidRect = rect
	e.hasAvoidRect = active
}

func (e *EventDetailWindow) Show(owner uintptr, title, url string, anchor, monitor win32.RECT, dpi uint32, onBack func()) bool {
	if e.hwnd == 0 {
		return false
	}
	e.owner = owner
	e.anchor = anchor
	e.monitor = monitor
	e.dpi = dpi
	e.onBack = onBack
	e.hovered = eventTargetNone
	e.draggingThumb = false
	e.title = title
	e.url = url
	e.scrollY = 0
	e.maxScroll = 0
	e.failed = false
	e.copiedTextUntil = 0
	e.copiedImageUntil = 0
	e.savedImageUntil = 0
	e.allowOpenInBrowser = calendar.LoadConfig().AllowOpenInBrowser
	e.releaseBitmap()

	e.mu.Lock()
	cached, hasCached := e.cache[url]
	e.pendingResult = nil
	e.pendingFailed = false
	e.mu.Unlock()

	if url != "" && !hasCached {
		if diskCached, ok := calendar.LoadCachedEventDetail(url); ok {
			cached = diskCached
			hasCached = true
			e.mu.Lock()
			e.cache[url] = diskCached
			e.mu.Unlock()
		}
	}

	if url != "" && hasCached {
		e.loading = false
		e.refreshing = false
		e.detail = cached
		win32.KillTimer(e.hwnd, eventDetailLoadTimer)
		if calendar.IsEventCacheStale(cached) {
			e.startFetch(false)
		}
	} else if url != "" {
		e.loading = true
		e.refreshing = false
		e.detail = calendar.EventDetail{Title: title, URL: url}
		e.startFetch(false)
	} else {
		e.loading = false
		e.refreshing = false
		e.detail = calendar.EventDetail{
			Title: title,
			Blocks: []calendar.EventBlock{
				{Kind: calendar.BlockParagraph, Text: eventNoDetailText},
			},
		}
		win32.KillTimer(e.hwnd, eventDetailLoadTimer)
	}

	exStyle := win32.GetWindowLongPtr(e.hwnd, win32.GWL_EXSTYLE)
	if e.hasAvoidRect {
		win32.SetWindowLongPtr(e.hwnd, win32.GWLP_HWNDPARENT, 0)
		win32.SetWindowLongPtr(e.hwnd, win32.GWL_EXSTYLE, exStyle|win32.WS_EX_NOACTIVATE)
	} else {
		win32.SetWindowLongPtr(e.hwnd, win32.GWLP_HWNDPARENT, owner)
		win32.SetWindowLongPtr(e.hwnd, win32.GWL_EXSTYLE, exStyle&^uintptr(win32.WS_EX_NOACTIVATE))
	}
	if !e.render() {
		return false
	}

	e.motion.BeginShow(e.slideDistance, 1, 160.0)
	win32.SetWindowPos(e.hwnd, win32.HWND_TOPMOST, 0, 0, 0, 0,
		win32.SWP_NOMOVE|win32.SWP_NOSIZE|win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
	if e.hasAvoidRect {
		win32.ShowWindow(e.hwnd, win32.SW_SHOWNOACTIVATE)
	} else {
		win32.ShowWindow(e.hwnd, win32.SW_SHOW)
		win32.SetForegroundWindow(e.hwnd)
	}
	e.startAnimationTimer()
	return true
}

func (e *EventDetailWindow) Hide() {
	if !e.motion.IsVisible() {
		return
	}
	if e.draggingThumb {
		win32.ReleaseCapture()
		e.draggingThumb = false
	}
	if e.hwnd != 0 {
		win32.KillTimer(e.hwnd, eventDetailLoadTimer)
		win32.KillTimer(e.hwnd, eventDetailCopyTimer)
	}
	e.stopAnimationTimer()
	e.motion.HideNow()
	if e.hwnd != 0 {
		win32.ShowWindow(e.hwnd, win32.SW_HIDE)
	}
	e.hovered = eventTargetNone
}

func (e *EventDetailWindow) IsVisible() bool {
	return e.hwnd != 0 && e.motion.IsVisible()
}

func (e *EventDetailWindow) EnsureTopMost() {
	if e.hwnd == 0 || !e.motion.IsVisible() || !win32.IsWindowVisible(e.hwnd) {
		return
	}
	win32.SetWindowPos(e.hwnd, win32.HWND_TOPMOST, 0, 0, 0, 0,
		win32.SWP_NOMOVE|win32.SWP_NOSIZE|win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
}

func (e *EventDetailWindow) ScreenRect(rect *win32.RECT) bool {
	if e.hwnd == 0 || !win32.IsWindow(e.hwnd) || !win32.IsWindowVisible(e.hwnd) {
		return false
	}
	return win32.GetWindowRect(e.hwnd, rect)
}

func (e *EventDetailWindow) ensureBitmap(context uintptr) {
	if len(e.detail.ImageData) == 0 {
		e.releaseBitmap()
		return
	}
	key := e.detail.ImageURL
	if key == "" {
		key = e.url
	}
	if e.bitmap != 0 && e.bitmapURL == key {
		return
	}
	e.releaseBitmap()
	bmp, w, h, ok := win32.DecodeImageBytesToD2DBitmap(context, e.detail.ImageData)
	if ok {
		e.bitmap = bmp
		e.bitmapURL = key
		e.bitmapW = w
		e.bitmapH = h
	}
}

func (e *EventDetailWindow) fullArticleText() string {
	var b strings.Builder
	title := e.detail.Title
	if title == "" {
		title = e.title
	}
	if title != "" {
		b.WriteString(title)
	}
	if e.detail.DateLabel != "" {
		b.WriteString("\r\n[")
		b.WriteString(e.detail.DateLabel)
		b.WriteByte(']')
	}
	for _, blk := range e.detail.Blocks {
		if blk.Text == "" {
			continue
		}
		b.WriteString("\r\n\r\n")
		if blk.Kind == calendar.BlockBullet {
			b.WriteString("• ")
		}
		b.WriteString(blk.Text)
	}
	return b.String()
}

func (e *EventDetailWindow) render() bool {
	context := e.surface.Context()
	dwriteFactory := e.device.TextFactory()
	if context == 0 || dwriteFactory == 0 {
		return false
	}
	dpi := e.dpi
	if dpi == 0 {
		dpi = 96
	}
	e.scale = (float32(dpi) / 96.0) * graphics.FontScale()
	s := e.scale

	e.ensureBitmap(context)

	margin := maxInt(6, roundInt(10.0*s))
	pad := maxInt(16, roundInt(22.0*s))
	bodyWidth := minInt(maxInt(380, roundInt(460.0*s)), maxInt(320, int(e.monitor.Right-e.monitor.Left)-margin*4))
	contentWidth := bodyWidth - pad*2
	radius := float32(maxInt(10, roundInt(16.0*s)))

	titleFormat := e.device.CreateTextFormat(16.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_NEAR)
	defer win32.ComRelease(&titleFormat)
	badgeFormat := e.device.CreateTextFormat(11.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	defer win32.ComRelease(&badgeFormat)
	headingFormat := e.device.CreateTextFormat(13.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_NEAR)
	defer win32.ComRelease(&headingFormat)
	bodyFormat := e.device.CreateTextFormat(12.5*s, win32.DWRITE_TEXT_ALIGNMENT_LEADING, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_NEAR)
	defer win32.ComRelease(&bodyFormat)
	actionFormat := e.device.CreateTextFormat(11.0*s, win32.DWRITE_TEXT_ALIGNMENT_CENTER, win32.DWRITE_READING_DIRECTION_RIGHT_TO_LEFT, win32.DWRITE_WORD_WRAPPING_NO_WRAP, win32.DWRITE_PARAGRAPH_ALIGNMENT_CENTER)
	defer win32.ComRelease(&actionFormat)

	if titleFormat == 0 || badgeFormat == 0 || headingFormat == 0 || bodyFormat == 0 || actionFormat == 0 {
		return false
	}
	win32.IDWriteTextFormatSetLineSpacing(bodyFormat, win32.DWRITE_LINE_SPACING_METHOD_PROPORTIONAL, 1.35, 1.05)

	makeLayout := func(text string, format uintptr, maxW float32, out *uintptr) float32 {
		win32.ComRelease(out)
		if text == "" {
			return 0
		}
		if win32.FAILED(win32.IDWriteFactory5CreateTextLayout(dwriteFactory, text, format, maxW, 8192.0, out)) || *out == 0 {
			return 14.0 * s
		}
		var m win32.DWriteTextMetrics
		if win32.SUCCEEDED(win32.IDWriteTextLayoutGetMetrics(*out, &m)) {
			return float32(math.Ceil(float64(m.Height + 1.0)))
		}
		return 14.0 * s
	}

	displayTitle := e.detail.Title
	if displayTitle == "" {
		displayTitle = e.title
	}
	closeSize := 24.0 * s
	actionsW := closeSize
	if e.onBack != nil {
		actionsW += 54.0 * s
	}
	if e.url != "" {
		actionsW += 62.0 * s
	}
	titleMaxW := float32(contentWidth) - actionsW - 10.0*s
	if titleMaxW < 100 {
		titleMaxW = float32(contentWidth)
	}

	var titleLayout uintptr
	defer win32.ComRelease(&titleLayout)
	titleH := makeLayout(displayTitle, titleFormat, titleMaxW, &titleLayout)

	badgeH := float32(0)
	if e.detail.DateLabel != "" || e.refreshing {
		badgeH = 20.0 * s
	}

	type blockLayout struct {
		kind   calendar.EventBlockKind
		layout uintptr
		height float32
	}
	var blocks []blockLayout
	defer func() {
		for i := range blocks {
			win32.ComRelease(&blocks[i].layout)
		}
	}()

	imgDrawW := float32(contentWidth) - 8.0*s
	imgDrawH := float32(0)
	if e.bitmap != 0 && e.bitmapW > 0 && e.bitmapH > 0 {
		imgDrawH = imgDrawW * float32(e.bitmapH) / float32(e.bitmapW)
		maxImgH := 210.0 * s
		if imgDrawH > maxImgH {
			imgDrawH = maxImgH
			imgDrawW = imgDrawH * float32(e.bitmapW) / float32(e.bitmapH)
		}
	}

	totalBlocksH := float32(0)
	showRetryInBody := false
	if !e.loading {
		if imgDrawH > 0 {
			totalBlocksH += imgDrawH + 12.0*s
		}
		rawBlocks := e.detail.Blocks
		if e.failed && len(rawBlocks) == 0 {
			rawBlocks = []calendar.EventBlock{{Kind: calendar.BlockParagraph, Text: eventFetchFailedText}}
			showRetryInBody = true
		} else if len(rawBlocks) == 0 {
			rawBlocks = []calendar.EventBlock{{Kind: calendar.BlockParagraph, Text: eventNoDetailText}}
		}
		for idx, b := range rawBlocks {
			var lay uintptr
			fmtPtr := bodyFormat
			w := float32(contentWidth) - 8.0*s
			if b.Kind == calendar.BlockHeading {
				fmtPtr = headingFormat
				if idx > 0 {
					totalBlocksH += 8.0 * s
				}
			} else if b.Kind == calendar.BlockBullet {
				w -= 14.0 * s
			}
			h := makeLayout(b.Text, fmtPtr, w, &lay)
			blocks = append(blocks, blockLayout{kind: b.Kind, layout: lay, height: h})
			totalBlocksH += h + 8.0*s
		}
		if showRetryInBody {
			totalBlocksH += 34.0 * s
		}
	} else {
		totalBlocksH = 34.0 * s
	}

	headerAreaH := float32(pad) + titleH
	if badgeH > 0 {
		headerAreaH += 4.0*s + badgeH
	}
	headerAreaH += 12.0*s + 1.0

	hasText := !e.loading && (displayTitle != "" || len(e.detail.Blocks) > 0)
	hasImage := !e.loading && len(e.detail.ImageData) > 0
	showBrowserFooter := e.allowOpenInBrowser && e.url != ""
	showFooterBar := hasText || hasImage || showBrowserFooter
	footerAreaH := float32(pad)
	if showFooterBar {
		footerAreaH = 10.0*s + 1.0 + 28.0*s + float32(pad)
	}

	maxBodyH := int(e.monitor.Bottom-e.monitor.Top) - margin*2 - roundInt(48.0*s)
	if maxBodyH < 260 {
		maxBodyH = 260
	}
	if maxBodyH > roundInt(560.0*s) {
		maxBodyH = roundInt(560.0 * s)
	}

	desiredBodyH := roundInt(headerAreaH + 12.0*s + totalBlocksH + footerAreaH)
	bodyHeight := desiredBodyH
	if bodyHeight > maxBodyH {
		bodyHeight = maxBodyH
	}
	if bodyHeight < roundInt(150.0*s) {
		bodyHeight = roundInt(150.0 * s)
	}

	viewportH := float32(bodyHeight) - headerAreaH - footerAreaH - 12.0*s
	if viewportH < 40 {
		viewportH = 40
	}
	e.maxScroll = totalBlocksH - viewportH
	if e.maxScroll < 0 {
		e.maxScroll = 0
	}
	if e.scrollY > e.maxScroll {
		e.scrollY = e.maxScroll
	}
	if e.scrollY < 0 {
		e.scrollY = 0
	}

	e.bodyLeft = margin
	e.bodyTop = margin
	e.bodyWidth = bodyWidth
	e.bodyHeight = bodyHeight
	e.radius = radius

	winW := bodyWidth + margin*2
	winH := bodyHeight + margin*2
	minX := int(e.monitor.Left) + 4
	maxX := maxInt(minX, int(e.monitor.Right)-winW-4)
	var winX, winY int
	if e.hasAvoidRect {
		gap := roundInt(8.0 * s)
		leftX := int(e.avoidRect.Left) - gap - winW + margin
		rightX := int(e.avoidRect.Right) + gap - margin
		if leftX >= minX {
			winX = leftX
		} else if rightX <= maxX {
			winX = rightX
		} else {
			winX = clampInt(leftX, minX, maxX)
		}
		winY = maxInt(int(e.monitor.Top)+4, int(e.avoidRect.Bottom)-bodyHeight-margin)
	} else {
		anchorCenter := int(e.anchor.Left+e.anchor.Right) / 2
		winX = clampInt(anchorCenter-(winW/2), minX, maxX)
		winY = maxInt(int(e.monitor.Top)+4, int(e.anchor.Top)-roundInt(10.0*s)-bodyHeight-margin)
	}
	if winY+winH > int(e.monitor.Bottom)-4 {
		winY = maxInt(int(e.monitor.Top)+4, int(e.monitor.Bottom)-4-winH)
	}

	win32.SetWindowPos(e.hwnd, win32.HWND_TOPMOST, int32(winX), int32(winY), int32(winW), int32(winH),
		win32.SWP_NOACTIVATE|win32.SWP_NOOWNERZORDER)
	if !e.surface.EnsureSurface(winW, winH) {
		return false
	}

	win32.ID2D1DeviceContextBeginDraw(context)
	win32.ID2D1DeviceContextSetTransform(context, win32.Matrix3x2Identity())
	win32.ID2D1DeviceContextClear(context, win32.D2D1ColorF{})

	bodyRect := win32.D2D1RectF{
		Left:   float32(e.bodyLeft),
		Top:    float32(e.bodyTop),
		Right:  float32(e.bodyLeft + e.bodyWidth),
		Bottom: float32(e.bodyTop + e.bodyHeight),
	}
	bodyShape := win32.D2D1RoundedRect{Rect: bodyRect, RadiusX: e.radius, RadiusY: e.radius}

	bodyBrush := graphics.CreateCardBrush(context, bodyRect)
	if bodyBrush == 0 {
		win32.ID2D1DeviceContextEndDraw(context)
		return false
	}
	defer win32.ComRelease(&bodyBrush)

	var borderBrush, textBrush, mutedBrush, headingBrush, linkBrush, linkHoverBrush, sepBrush, scrollBrush, pillBrush, okBrush uintptr
	defer func() {
		win32.ComRelease(&borderBrush)
		win32.ComRelease(&textBrush)
		win32.ComRelease(&mutedBrush)
		win32.ComRelease(&headingBrush)
		win32.ComRelease(&linkBrush)
		win32.ComRelease(&linkHoverBrush)
		win32.ComRelease(&sepBrush)
		win32.ComRelease(&scrollBrush)
		win32.ComRelease(&pillBrush)
		win32.ComRelease(&okBrush)
	}()
	th := graphics.CurrentTheme()
	if win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Border, &borderBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Text, &textBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Muted, &mutedBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Accent, &headingBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Accent, &linkBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Holiday, &linkHoverBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Separator, &sepBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, graphics.WithAlpha(th.Accent, 0.45), &scrollBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.PillBg, &pillBrush)) ||
		win32.FAILED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, th.Success, &okBrush)) {
		win32.ID2D1DeviceContextEndDraw(context)
		return false
	}

	win32.ID2D1DeviceContextFillRoundedRectangle(context, bodyShape, bodyBrush)

	left := bodyRect.Left + float32(pad)
	right := bodyRect.Right - float32(pad)
	viewTop := bodyRect.Top + headerAreaH + 12.0*s
	viewBottom := bodyRect.Bottom - footerAreaH

	e.retryRect = win32.RECT{}
	if e.loading {
		dotRadius := 2.6 * s
		dotSpacing := 8.5 * s
		dotCenterY := viewTop + 14.0*s
		phase := float64(win32.GetTickCount64()%900) / 900.0 * 2.0 * math.Pi
		for i := 0; i < 3; i++ {
			wave := 0.5 + 0.5*math.Sin(phase-float64(i)*(2.0*math.Pi/3.0))
			alpha := float32(0.28 + 0.72*wave)
			r := dotRadius * float32(0.75+0.35*wave)
			var dotBrush uintptr
			if win32.SUCCEEDED(win32.ID2D1DeviceContextCreateSolidColorBrush(context, graphics.WithAlpha(th.Accent, alpha), &dotBrush)) && dotBrush != 0 {
				dotX := right - dotRadius - float32(i)*dotSpacing - 2.0*s
				win32.ID2D1DeviceContextFillEllipse(context, win32.D2D1Ellipse{
					Point:   win32.D2D1Point2F{X: dotX, Y: dotCenterY},
					RadiusX: r,
					RadiusY: r,
				}, dotBrush)
				win32.ComRelease(&dotBrush)
			}
		}
		dotsW := float32(3)*dotSpacing + 6.0*s
		win32.ID2D1DeviceContextDrawText(context, eventLoadingText, badgeFormat,
			win32.D2D1RectF{Left: left, Top: viewTop + 2.0*s, Right: right - dotsW, Bottom: viewTop + 26.0*s}, mutedBrush)
	} else {
		curY := viewTop - e.scrollY
		if imgDrawH > 0 && e.bitmap != 0 {
			imgBottom := curY + imgDrawH
			if imgBottom >= viewTop-4.0*s && curY <= viewBottom+4.0*s {
				imgLeft := left + ((float32(contentWidth) - imgDrawW) * 0.5)
				imgRect := win32.D2D1RectF{
					Left:   imgLeft,
					Top:    curY,
					Right:  imgLeft + imgDrawW,
					Bottom: imgBottom,
				}
				win32.ID2D1DeviceContextDrawBitmap(context, e.bitmap, imgRect, 1.0)
				win32.ID2D1DeviceContextDrawRoundedRectangle(context, win32.D2D1RoundedRect{Rect: imgRect, RadiusX: 4.0 * s, RadiusY: 4.0 * s}, sepBrush, 1.0)
			}
			curY += imgDrawH + 12.0*s
		}

		for idx, b := range blocks {
			if b.kind == calendar.BlockHeading && idx > 0 {
				curY += 8.0 * s
			}
			bBottom := curY + b.height
			if bBottom >= viewTop-4.0*s && curY <= viewBottom+4.0*s {
				switch b.kind {
				case calendar.BlockHeading:
					win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left + 8.0*s, Y: curY}, b.layout, headingBrush)
				case calendar.BlockBullet:
					win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left + 8.0*s, Y: curY}, b.layout, textBrush)
					win32.ID2D1DeviceContextFillEllipse(context, win32.D2D1Ellipse{
						Point:   win32.D2D1Point2F{X: right - 4.0*s, Y: curY + 10.0*s},
						RadiusX: 2.0 * s,
						RadiusY: 2.0 * s,
					}, headingBrush)
				default:
					win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left + 8.0*s, Y: curY}, b.layout, textBrush)
				}
			}
			curY += b.height + 8.0*s
		}

		if showRetryInBody {
			btnW := 96.0 * s
			btnH := 26.0 * s
			btnRect := win32.D2D1RectF{Left: right - btnW, Top: curY + 2.0*s, Right: right, Bottom: curY + 2.0*s + btnH}
			e.retryRect = win32.RECT{Left: int32(btnRect.Left), Top: int32(btnRect.Top), Right: int32(btnRect.Right), Bottom: int32(btnRect.Bottom)}
			win32.ID2D1DeviceContextFillRoundedRectangle(context, win32.D2D1RoundedRect{Rect: btnRect, RadiusX: 7.0 * s, RadiusY: 7.0 * s}, pillBrush)
			win32.ID2D1DeviceContextDrawRoundedRectangle(context, win32.D2D1RoundedRect{Rect: btnRect, RadiusX: 7.0 * s, RadiusY: 7.0 * s}, borderBrush, 1.0)
			rBr := linkBrush
			if e.hovered == eventTargetRetry {
				rBr = linkHoverBrush
			}
			win32.ID2D1DeviceContextDrawText(context, eventRetryText, actionFormat, btnRect, rBr)
		}
	}

	headerMask := win32.D2D1RectF{Left: bodyRect.Left, Top: bodyRect.Top, Right: bodyRect.Right, Bottom: bodyRect.Top + headerAreaH}
	win32.ID2D1DeviceContextFillRoundedRectangle(context, win32.D2D1RoundedRect{Rect: headerMask, RadiusX: e.radius, RadiusY: e.radius}, bodyBrush)
	footerMask := win32.D2D1RectF{Left: bodyRect.Left, Top: viewBottom, Right: bodyRect.Right, Bottom: bodyRect.Bottom}
	win32.ID2D1DeviceContextFillRoundedRectangle(context, win32.D2D1RoundedRect{Rect: footerMask, RadiusX: e.radius, RadiusY: e.radius}, bodyBrush)

	win32.ID2D1DeviceContextDrawRoundedRectangle(context, bodyShape, borderBrush, 1.0)

	// Header buttons (left side): [×] [بازگشت] [بروزرسانی]
	btnTop := bodyRect.Top + float32(pad)
	e.closeRect = win32.RECT{
		Left:   int32(left),
		Top:    int32(btnTop),
		Right:  int32(left + closeSize),
		Bottom: int32(btnTop + closeSize),
	}
	closeBrush := mutedBrush
	if e.hovered == eventTargetClose {
		closeBrush = linkHoverBrush
	}
	cx := (float32(e.closeRect.Left) + float32(e.closeRect.Right)) * 0.5
	cy := (float32(e.closeRect.Top) + float32(e.closeRect.Bottom)) * 0.5
	cr := 4.5 * s
	win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: cx - cr, Y: cy - cr}, win32.D2D1Point2F{X: cx + cr, Y: cy + cr}, closeBrush, 1.6*s)
	win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: cx + cr, Y: cy - cr}, win32.D2D1Point2F{X: cx - cr, Y: cy + cr}, closeBrush, 1.6*s)

	nextBtnX := float32(e.closeRect.Right) + 6.0*s
	e.backRect = win32.RECT{}
	if e.onBack != nil {
		bW := 50.0 * s
		e.backRect = win32.RECT{Left: int32(nextBtnX), Top: e.closeRect.Top, Right: int32(nextBtnX + bW), Bottom: e.closeRect.Bottom}
		bBr := linkBrush
		if e.hovered == eventTargetBack {
			bBr = linkHoverBrush
		}
		win32.ID2D1DeviceContextDrawText(context, eventBackText, actionFormat,
			win32.D2D1RectF{Left: nextBtnX, Top: btnTop, Right: nextBtnX + bW, Bottom: btnTop + closeSize}, bBr)
		nextBtnX += bW + 4.0*s
	}

	e.refreshRect = win32.RECT{}
	if e.url != "" {
		rW := 58.0 * s
		e.refreshRect = win32.RECT{Left: int32(nextBtnX), Top: e.closeRect.Top, Right: int32(nextBtnX + rW), Bottom: e.closeRect.Bottom}
		rBr := linkBrush
		if e.hovered == eventTargetRefresh {
			rBr = linkHoverBrush
		}
		win32.ID2D1DeviceContextDrawText(context, eventRefreshText, actionFormat,
			win32.D2D1RectF{Left: nextBtnX, Top: btnTop, Right: nextBtnX + rW, Bottom: btnTop + closeSize}, rBr)
	}

	hy := btnTop
	if titleLayout != 0 {
		win32.ID2D1DeviceContextDrawTextLayout(context, win32.D2D1Point2F{X: left + actionsW + 10.0*s, Y: hy}, titleLayout, textBrush)
	}
	hy += titleH
	if badgeH > 0 {
		hy += 4.0 * s
		badgeText := e.detail.DateLabel
		if e.refreshing && !e.loading {
			if badgeText != "" {
				badgeText += "  •  " + eventRefreshingText
			} else {
				badgeText = eventRefreshingText
			}
		}
		win32.ID2D1DeviceContextDrawText(context, badgeText, badgeFormat,
			win32.D2D1RectF{Left: left, Top: hy, Right: right, Bottom: hy + badgeH}, headingBrush)
		hy += badgeH
	}
	hy += 12.0 * s
	win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: left, Y: hy}, win32.D2D1Point2F{X: right, Y: hy}, sepBrush, 1.0)

	// Draggable scrollbar thumb.
	e.thumbRect = win32.RECT{}
	if e.maxScroll > 0 && viewportH > 20 {
		e.trackTop = viewTop + 2.0*s
		e.trackH = viewBottom - viewTop - 4.0*s
		totalH := viewportH + e.maxScroll
		e.thumbH = e.trackH * (viewportH / totalH)
		if e.thumbH < 28.0*s {
			e.thumbH = 28.0 * s
		}
		thumbTop := e.trackTop + (e.trackH-e.thumbH)*(e.scrollY/e.maxScroll)
		sbLeft := bodyRect.Left + 5.0*s
		sbW := 5.5 * s
		if e.hovered == eventTargetThumb || e.draggingThumb {
			sbW = 7.0 * s
		}
		// Wider hit target for effortless mouse grab
		e.thumbRect = win32.RECT{
			Left:   int32(bodyRect.Left + 2.0*s),
			Top:    int32(thumbTop - 2.0*s),
			Right:  int32(bodyRect.Left + 16.0*s),
			Bottom: int32(thumbTop + e.thumbH + 2.0*s),
		}
		tBr := scrollBrush
		if e.hovered == eventTargetThumb || e.draggingThumb {
			tBr = headingBrush
		}
		win32.ID2D1DeviceContextFillRoundedRectangle(context, win32.D2D1RoundedRect{
			Rect:    win32.D2D1RectF{Left: sbLeft, Top: thumbTop, Right: sbLeft + sbW, Bottom: thumbTop + e.thumbH},
			RadiusX: sbW * 0.5,
			RadiusY: sbW * 0.5,
		}, tBr)
	}

	// Footer action bar: کپی متن | کپی تصویر | ذخیره تصویر | [مشاهده در مرورگر if enabled]
	e.copyTextRect = win32.RECT{}
	e.copyImageRect = win32.RECT{}
	e.saveImageRect = win32.RECT{}
	e.browserRect = win32.RECT{}
	if showFooterBar {
		now := win32.GetTickCount64()
		fy := viewBottom
		win32.ID2D1DeviceContextDrawLine(context, win32.D2D1Point2F{X: left, Y: fy}, win32.D2D1Point2F{X: right, Y: fy}, sepBrush, 1.0)
		fy += 1.0 + 6.0*s
		pillH := 24.0 * s
		curR := right

		drawPill := func(label string, width float32, target eventTarget, activeFeedback bool) win32.RECT {
			pRect := win32.D2D1RectF{Left: curR - width, Top: fy, Right: curR, Bottom: fy + pillH}
			rr := win32.D2D1RoundedRect{Rect: pRect, RadiusX: 6.0 * s, RadiusY: 6.0 * s}
			win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, pillBrush)
			win32.ID2D1DeviceContextDrawRoundedRectangle(context, rr, borderBrush, 1.0)
			br := linkBrush
			if activeFeedback {
				br = okBrush
			} else if e.hovered == target {
				br = linkHoverBrush
			}
			win32.ID2D1DeviceContextDrawText(context, label, actionFormat, pRect, br)
			curR -= width + 6.0*s
			return win32.RECT{Left: int32(pRect.Left), Top: int32(pRect.Top), Right: int32(pRect.Right), Bottom: int32(pRect.Bottom)}
		}

		if hasText {
			lbl := eventCopyTextLabel
			fb := now < e.copiedTextUntil
			if fb {
				lbl = eventCopiedLabel
			}
			e.copyTextRect = drawPill(lbl, 66.0*s, eventTargetCopyText, fb)
		}
		if hasImage {
			lblImg := eventCopyImageLabel
			fbImg := now < e.copiedImageUntil
			if fbImg {
				lblImg = eventCopiedLabel
			}
			e.copyImageRect = drawPill(lblImg, 74.0*s, eventTargetCopyImage, fbImg)

			lblSave := eventSaveImageLabel
			fbSave := now < e.savedImageUntil
			if fbSave {
				lblSave = eventSavedLabel
			}
			e.saveImageRect = drawPill(lblSave, 76.0*s, eventTargetSaveImage, fbSave)
		}
		if showBrowserFooter {
			bRect := win32.D2D1RectF{Left: left, Top: fy, Right: left + 104.0*s, Bottom: fy + pillH}
			e.browserRect = win32.RECT{Left: int32(bRect.Left), Top: int32(bRect.Top), Right: int32(bRect.Right), Bottom: int32(bRect.Bottom)}
			bBr := linkBrush
			if e.hovered == eventTargetBrowser {
				bBr = linkHoverBrush
			}
			win32.ID2D1DeviceContextDrawText(context, eventOpenBrowserText, actionFormat, bRect, bBr)
		}
	}

	if win32.FAILED(win32.ID2D1DeviceContextEndDraw(context)) {
		return false
	}
	return e.surface.Present()
}

func (e *EventDetailWindow) hitTest(screenPoint win32.POINT) eventTarget {
	if e.hwnd == 0 {
		return eventTargetNone
	}
	pt := screenPoint
	if !win32.ScreenToClient(e.hwnd, &pt) {
		return eventTargetNone
	}
	if win32.PtInRect(e.closeRect, pt) {
		return eventTargetClose
	}
	if e.onBack != nil && win32.PtInRect(e.backRect, pt) {
		return eventTargetBack
	}
	if e.url != "" && win32.PtInRect(e.refreshRect, pt) {
		return eventTargetRefresh
	}
	if win32.PtInRect(e.retryRect, pt) {
		return eventTargetRetry
	}
	if win32.PtInRect(e.copyTextRect, pt) {
		return eventTargetCopyText
	}
	if win32.PtInRect(e.copyImageRect, pt) {
		return eventTargetCopyImage
	}
	if win32.PtInRect(e.saveImageRect, pt) {
		return eventTargetSaveImage
	}
	if e.allowOpenInBrowser && e.url != "" && win32.PtInRect(e.browserRect, pt) {
		return eventTargetBrowser
	}
	if win32.PtInRect(e.thumbRect, pt) {
		return eventTargetThumb
	}
	return eventTargetNone
}

func (e *EventDetailWindow) updateHover(screenPoint win32.POINT) {
	target := e.hitTest(screenPoint)
	if target != e.hovered {
		e.hovered = target
		e.render()
		e.motion.ApplyFrame(e.motion.Alpha(), 0)
	}
	cursorID := uintptr(win32.IDC_ARROW)
	if target != eventTargetNone && target != eventTargetThumb {
		cursorID = win32.IDC_HAND
	}
	win32.SetCursor(win32.LoadCursor(0, cursorID))
}

func (e *EventDetailWindow) handleMessage(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case win32.WM_MOUSEACTIVATE:
		if e.hasAvoidRect {
			return win32.MA_NOACTIVATE
		}
		return win32.MA_ACTIVATE
	case win32.WM_ACTIVATE:
		if win32.LOWORD(wParam) == win32.WA_INACTIVE && !e.inModalDialog {
			e.Hide()
		}
		return 0
	case win32.WM_MOUSEMOVE:
		var pt win32.POINT
		win32.GetCursorPos(&pt)
		if e.draggingThumb && e.maxScroll > 0 && e.trackH > e.thumbH {
			dy := float32(pt.Y - e.dragStartY)
			newScroll := e.dragStartScroll + dy*(e.maxScroll/(e.trackH-e.thumbH))
			if newScroll < 0 {
				newScroll = 0
			} else if newScroll > e.maxScroll {
				newScroll = e.maxScroll
			}
			if newScroll != e.scrollY {
				e.scrollY = newScroll
				e.render()
				e.motion.ApplyFrame(e.motion.Alpha(), 0)
			}
			return 0
		}
		e.updateHover(pt)
		return 0
	case win32.WM_SETCURSOR:
		return 1
	case win32.WM_MOUSEWHEEL:
		if e.maxScroll > 0 {
			delta := win32.GET_WHEEL_DELTA_WPARAM(wParam)
			step := float32(-delta) / 120.0 * 44.0 * e.scale
			e.scrollY += step
			if e.scrollY < 0 {
				e.scrollY = 0
			} else if e.scrollY > e.maxScroll {
				e.scrollY = e.maxScroll
			}
			e.render()
			e.motion.ApplyFrame(e.motion.Alpha(), 0)
		}
		return 0
	case win32.WM_LBUTTONDOWN:
		var pt win32.POINT
		win32.GetCursorPos(&pt)
		switch e.hitTest(pt) {
		case eventTargetThumb:
			e.draggingThumb = true
			e.dragStartY = pt.Y
			e.dragStartScroll = e.scrollY
			win32.SetCapture(hwnd)
		case eventTargetClose:
			e.Hide()
		case eventTargetBack:
			cb := e.onBack
			e.Hide()
			if cb != nil {
				cb()
			}
		case eventTargetRefresh, eventTargetRetry:
			if !e.refreshing && e.url != "" {
				e.startFetch(true)
				e.render()
				e.motion.ApplyFrame(e.motion.Alpha(), 0)
			}
		case eventTargetCopyText:
			if win32.CopyUnicodeToClipboard(hwnd, e.fullArticleText()) {
				e.copiedTextUntil = win32.GetTickCount64() + 1600
				win32.SetTimer(hwnd, eventDetailCopyTimer, 100)
				e.render()
				e.motion.ApplyFrame(e.motion.Alpha(), 0)
			}
		case eventTargetCopyImage:
			if win32.CopyImageBytesToClipboard(hwnd, e.detail.ImageData) {
				e.copiedImageUntil = win32.GetTickCount64() + 1600
				win32.SetTimer(hwnd, eventDetailCopyTimer, 100)
				e.render()
				e.motion.ApplyFrame(e.motion.Alpha(), 0)
			}
		case eventTargetSaveImage:
			if len(e.detail.ImageData) > 0 {
				e.inModalDialog = true
				defName := "sezji-event.jpg"
				ext := "jpg"
				if strings.HasSuffix(strings.ToLower(e.detail.ImageURL), ".png") {
					defName = "sezji-event.png"
					ext = "png"
				}
				path, ok := win32.SaveFileDialog(hwnd, defName, ext)
				e.inModalDialog = false
				if ok && path != "" {
					if os.WriteFile(path, e.detail.ImageData, 0o644) == nil {
						e.savedImageUntil = win32.GetTickCount64() + 1600
						win32.SetTimer(hwnd, eventDetailCopyTimer, 100)
						e.render()
						e.motion.ApplyFrame(e.motion.Alpha(), 0)
					}
				}
			}
		case eventTargetBrowser:
			if e.allowOpenInBrowser && e.url != "" {
				win32.ShellExecuteOpen(calendar.WithUTM(e.url), "", win32.SW_SHOWNORMAL)
			}
		}
		return 0
	case win32.WM_LBUTTONUP, win32.WM_CAPTURECHANGED:
		if e.draggingThumb {
			e.draggingThumb = false
			win32.ReleaseCapture()
			e.render()
			e.motion.ApplyFrame(e.motion.Alpha(), 0)
		}
		return 0
	case win32.WM_KEYDOWN:
		if wParam == win32.VK_ESCAPE {
			e.Hide()
		}
		return 0
	case wmEventDetailLoaded:
		seq := uint64(wParam)
		if seq != e.seq {
			return 0
		}
		win32.KillTimer(hwnd, eventDetailLoadTimer)
		e.loading = false
		e.refreshing = false
		e.mu.Lock()
		res := e.pendingResult
		failed := e.pendingFailed
		e.mu.Unlock()
		if res != nil {
			e.detail = *res
			e.failed = false
		} else if len(e.detail.Blocks) == 0 && len(e.detail.ImageData) == 0 {
			e.failed = failed
		}
		e.render()
		e.motion.ApplyFrame(e.motion.Alpha(), 0)
		return 0
	case win32.WM_TIMER:
		if wParam == eventDetailAnimTimer {
			e.animate()
			return 0
		}
		if wParam == eventDetailLoadTimer {
			if (e.loading || e.refreshing) && e.motion.IsVisible() {
				e.render()
				e.motion.ApplyFrame(e.motion.Alpha(), 0)
			} else {
				win32.KillTimer(hwnd, eventDetailLoadTimer)
			}
			return 0
		}
		if wParam == eventDetailCopyTimer {
			now := win32.GetTickCount64()
			if now >= e.copiedTextUntil && now >= e.copiedImageUntil && now >= e.savedImageUntil {
				win32.KillTimer(hwnd, eventDetailCopyTimer)
				e.render()
				e.motion.ApplyFrame(e.motion.Alpha(), 0)
			}
			return 0
		}
	case win32.WM_NCHITTEST, win32.WM_ERASEBKGND:
		return win32.HTCLIENT
	case win32.WM_PAINT:
		win32.ValidateRect(hwnd)
		return 0
	case win32.WM_DESTROY:
		win32.KillTimer(hwnd, eventDetailAnimTimer)
		win32.KillTimer(hwnd, eventDetailLoadTimer)
		win32.KillTimer(hwnd, eventDetailCopyTimer)
		return 0
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}

func (e *EventDetailWindow) animate() {
	if e.motion.Phase() != graphics.PhaseShowing {
		e.stopAnimationTimer()
		return
	}
	if e.motion.Tick() {
		e.stopAnimationTimer()
	}
}

func (e *EventDetailWindow) startAnimationTimer() {
	if e.hwnd == 0 {
		return
	}
	win32.KillTimer(e.hwnd, eventDetailAnimTimer)
	win32.SetTimer(e.hwnd, eventDetailAnimTimer, 15)
}

func (e *EventDetailWindow) stopAnimationTimer() {
	if e.hwnd != 0 {
		win32.KillTimer(e.hwnd, eventDetailAnimTimer)
	}
}
