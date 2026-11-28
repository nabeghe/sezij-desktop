package setup

import (
	"math"
	"syscall"
	"unsafe"

	"sezji/internal/win32"
)

const (
	splashClassName   = "SezjiSetupSplashWindow"
	splashAnimTimerID = 1
	wmSplashProgress  = win32.WM_APP + 1
	wmSplashFinish    = win32.WM_APP + 2

	splashTimerMs   = 15
	fadeInSeconds   = float32(0.24)
	fadeOutSeconds  = float32(0.20)

	cardWidthDip       = float32(370.0)
	cardHeightDip      = float32(176.0)
	cardRadiusDip      = float32(18.0)
	paddingDip         = float32(26.0)
	iconSizeDip        = float32(68.0)
	iconTextGapDip     = float32(16.0)
	titleFontDip       = float32(28.0)
	subtitleFontDip    = float32(12.5)
	titleSubtitleGap   = float32(3.0)
	barHeightDip       = float32(5.0)
	barBottomMarginDip = float32(22.0)
	barTopGapDip       = float32(14.0)

	splashTitleText    = "سه‌زیج"
	splashSubtitleText = "تاریخ خورشیدی، قمری، میلادی به همراه مناسبت‌ها و تعطیلات"
	splashVersionText  = "نسخه ۱.۰.۰"
)

type splashState int

const (
	splashFadeIn splashState = iota
	splashRunning
	splashFadeOut
)

var (
	activeSplash  *SplashWindow
	splashWndProc = syscall.NewCallback(func(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
		self := activeSplash
		if self != nil && self.hwnd == hwnd {
			return self.handleMessage(hwnd, msg, wParam, lParam)
		}
		return win32.DefWindowProc(hwnd, msg, wParam, lParam)
	})
)

func withAlpha(r, g, b byte, alpha float32) uint32 {
	a := alpha
	if a < 0 {
		a = 0
	} else if a > 1 {
		a = 1
	}
	return win32.ARGB(
		byte(a*255.0),
		byte(float32(r)*a),
		byte(float32(g)*a),
		byte(float32(b)*a),
	)
}

func makeRoundRect(path uintptr, x, y, w, h, radius float32) {
	d := radius * 2.0
	win32.GdipAddPathArc(path, x, y, d, d, 180.0, 90.0)
	win32.GdipAddPathArc(path, x+w-d, y, d, d, 270.0, 90.0)
	win32.GdipAddPathArc(path, x+w-d, y+h-d, d, d, 0.0, 90.0)
	win32.GdipAddPathArc(path, x, y+h-d, d, d, 90.0, 90.0)
	win32.GdipClosePathFigure(path)
}

type SplashWindow struct {
	instance        uintptr
	hwnd            uintptr
	state           splashState
	finishRequested bool
	alpha           float32
	targetProgress  float32
	displayProgress float32
	scale           float32
	lastTick        uint64

	gdiplusToken   uintptr
	memdc          uintptr
	dib            uintptr
	oldBitmap      uintptr
	dibBits        unsafe.Pointer
	pixelWidth     int32
	pixelHeight    int32
	splashIcon     uintptr
	titleHFont     uintptr
	subtitleHFont  uintptr
	gdiFontHandle  uintptr
	fontData       []byte
	fontCollection uintptr
	fontFamily     uintptr
	titleFont      uintptr
	subtitleFont   uintptr
}

func NewSplashWindow() *SplashWindow {
	return &SplashWindow{
		state: splashFadeIn,
		scale: 1.0,
	}
}

func (s *SplashWindow) Create(instance uintptr) bool {
	if s.hwnd != 0 {
		return true
	}
	s.instance = instance
	activeSplash = s

	if win32.GdiplusStartup(&s.gdiplusToken) != win32.GdipOk {
		return false
	}

	wc := win32.WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(win32.WNDCLASSEXW{})),
		Style:         win32.CS_HREDRAW | win32.CS_VREDRAW,
		LpfnWndProc:   splashWndProc,
		HInstance:     instance,
		HCursor:       win32.LoadCursor(0, win32.IDC_ARROW),
		LpszClassName: win32.UTF16Ptr(splashClassName),
	}
	if atom, _ := win32.RegisterClassEx(&wc); atom == 0 {
		s.Destroy()
		return false
	}

	s.hwnd = win32.CreateWindowEx(
		win32.WS_EX_LAYERED|win32.WS_EX_TOPMOST|win32.WS_EX_TOOLWINDOW|win32.WS_EX_NOACTIVATE,
		splashClassName, "", win32.WS_POPUP,
		0, 0, 1, 1, 0, 0, instance, 0,
	)
	if s.hwnd == 0 {
		s.Destroy()
		return false
	}

	dpi := win32.GetDpiForWindow(s.hwnd)
	if dpi > 0 {
		s.scale = float32(dpi) / 96.0
	} else {
		s.scale = 1.0
	}
	s.pixelWidth = int32(math.Round(float64(cardWidthDip * s.scale)))
	s.pixelHeight = int32(math.Round(float64(cardHeightDip * s.scale)))

	var cursor win32.POINT
	win32.GetCursorPos(&cursor)
	monitor := win32.MonitorFromPoint(cursor, win32.MONITOR_DEFAULTTONEAREST)
	var monInfo win32.MONITORINFO
	win32.GetMonitorInfo(monitor, &monInfo)
	x := monInfo.RcWork.Left + (monInfo.RcWork.Right-monInfo.RcWork.Left-s.pixelWidth)/2
	y := monInfo.RcWork.Top + (monInfo.RcWork.Bottom-monInfo.RcWork.Top-s.pixelHeight)/2
	win32.SetWindowPos(s.hwnd, win32.HWND_TOPMOST, x, y, s.pixelWidth, s.pixelHeight, win32.SWP_NOACTIVATE)

	s.initializeResources()
	win32.ShowWindow(s.hwnd, win32.SW_SHOW)
	s.updateWindowImage()
	s.lastTick = win32.GetTickCount64()
	win32.SetTimer(s.hwnd, splashAnimTimerID, splashTimerMs)
	return true
}

func (s *SplashWindow) Destroy() {
	if s.hwnd != 0 && win32.IsWindow(s.hwnd) {
		win32.KillTimer(s.hwnd, splashAnimTimerID)
		win32.DestroyWindow(s.hwnd)
	}
	s.hwnd = 0
	if activeSplash == s {
		activeSplash = nil
	}
	s.shutdownResources()
	if s.instance != 0 {
		win32.UnregisterClass(splashClassName, s.instance)
		s.instance = 0
	}
	if s.gdiplusToken != 0 {
		win32.GdiplusShutdown(s.gdiplusToken)
		s.gdiplusToken = 0
	}
}

func (s *SplashWindow) SetTargetProgress(progress float32) {
	if s.hwnd == 0 {
		return
	}
	v := int(clamp01(progress) * 10000.0)
	win32.PostMessage(s.hwnd, wmSplashProgress, uintptr(v), 0)
}

func (s *SplashWindow) Finish() {
	if s.hwnd == 0 {
		return
	}
	win32.PostMessage(s.hwnd, wmSplashFinish, 0, 0)
}

func (s *SplashWindow) initializeResources() {
	s.memdc = win32.CreateCompatibleDC(0)
	bmi := win32.BITMAPINFO{
		BmiHeader: win32.BITMAPINFOHEADER{
			BiSize:        uint32(unsafe.Sizeof(win32.BITMAPINFOHEADER{})),
			BiWidth:       s.pixelWidth,
			BiHeight:      -s.pixelHeight,
			BiPlanes:      1,
			BiBitCount:    32,
			BiCompression: win32.BI_RGB,
		},
	}
	s.dib = win32.CreateDIBSection(s.memdc, &bmi, &s.dibBits)
	if s.dib != 0 {
		s.oldBitmap = win32.SelectObject(s.memdc, s.dib)
	}

	if iconBytes := win32.LoadRCDATA(s.instance, SplashIconResourceID); len(iconBytes) > 0 {
		mem := win32.GlobalAlloc(win32.GMEM_MOVEABLE, uintptr(len(iconBytes)))
		if mem != 0 {
			dst := win32.GlobalLock(mem)
			if dst != 0 {
				copy(unsafe.Slice((*byte)(unsafe.Pointer(dst)), len(iconBytes)), iconBytes)
				win32.GlobalUnlock(mem)
				var stream uintptr
				if win32.SUCCEEDED(win32.CreateStreamOnHGlobal(mem, true, &stream)) && stream != 0 {
					s.splashIcon = win32.GdipCreateBitmapFromStream(stream)
					win32.ComRelease(&stream)
				} else {
					win32.GlobalFree(mem)
				}
			} else {
				win32.GlobalFree(mem)
			}
		}
	}

	familyName := ""
	if fontBytes := win32.LoadRCDATA(s.instance, FontResourceID); len(fontBytes) > 0 {
		s.fontData = fontBytes
		s.gdiFontHandle = win32.AddFontMemResourceEx(s.fontData)
		fc := win32.GdipNewPrivateFontCollection()
		if fc != 0 {
			if win32.GdipPrivateAddMemoryFont(fc, s.fontData) && win32.GdipGetFontCollectionFamilyCount(fc) > 0 {
				s.fontCollection = fc
				_, familyName = win32.GdipGetFirstFontFamily(fc)
			} else {
				win32.GdipDeletePrivateFontCollection(&fc)
			}
		}
	}

	hasCustomFont := familyName != ""
	if !hasCustomFont {
		familyName = "Tahoma"
	}
	if hasCustomFont {
		s.fontFamily = win32.GdipCreateFontFamilyFromName(familyName, s.fontCollection)
	} else {
		s.fontFamily = win32.GdipCreateFontFamilyFromName(familyName, 0)
	}
	if s.fontFamily != 0 {
		s.titleFont = win32.GdipCreateFont(s.fontFamily, titleFontDip*s.scale)
		s.subtitleFont = win32.GdipCreateFont(s.fontFamily, subtitleFontDip*s.scale)
	}

	s.titleHFont = win32.CreateFont(-int32(math.Round(float64(titleFontDip*s.scale))), familyName)
	s.subtitleHFont = win32.CreateFont(-int32(math.Round(float64(subtitleFontDip*s.scale))), familyName)
}

func (s *SplashWindow) shutdownResources() {
	win32.GdipDeleteFont(s.titleFont)
	win32.GdipDeleteFont(s.subtitleFont)
	win32.GdipDeleteFontFamily(s.fontFamily)
	win32.GdipDeletePrivateFontCollection(&s.fontCollection)
	s.titleFont = 0
	s.subtitleFont = 0
	s.fontFamily = 0
	s.fontData = nil
	if s.gdiFontHandle != 0 {
		win32.RemoveFontMemResourceEx(s.gdiFontHandle)
		s.gdiFontHandle = 0
	}
	if s.titleHFont != 0 {
		win32.DeleteObject(s.titleHFont)
		s.titleHFont = 0
	}
	if s.subtitleHFont != 0 {
		win32.DeleteObject(s.subtitleHFont)
		s.subtitleHFont = 0
	}
	if s.splashIcon != 0 {
		win32.GdipDisposeImage(s.splashIcon)
		s.splashIcon = 0
	}
	if s.memdc != 0 && s.dib != 0 {
		win32.SelectObject(s.memdc, s.oldBitmap)
		win32.DeleteObject(s.dib)
		win32.DeleteDC(s.memdc)
		s.memdc = 0
		s.dib = 0
		s.oldBitmap = 0
		s.dibBits = nil
	}
}

func (s *SplashWindow) paint() {
	if s.dibBits == nil || s.titleFont == 0 || s.subtitleFont == 0 {
		return
	}
	a := s.alpha / 255.0
	sc := s.scale

	totalBytes := int(s.pixelWidth) * int(s.pixelHeight) * 4
	clear(unsafe.Slice((*byte)(s.dibBits), totalBytes))

	g := win32.GdipCreateFromHDC(s.memdc)
	if g == 0 {
		return
	}
	defer win32.GdipDeleteGraphics(g)

	win32.GdipSetSmoothingMode(g, win32.SmoothingModeAntiAlias)
	win32.GdipSetPixelOffsetMode(g, win32.PixelOffsetModeHalf)
	win32.GdipSetTextRenderingHint(g, win32.TextRenderingHintAntiAlias)
	win32.GdipSetCompositingMode(g, win32.CompositingModeSourceOver)

	pad := paddingDip * sc
	cardW := float32(s.pixelWidth)
	cardH := float32(s.pixelHeight)
	radius := cardRadiusDip * sc

	cardPath := win32.GdipCreatePath()
	defer win32.GdipDeletePath(cardPath)
	makeRoundRect(cardPath, 0, 0, cardW, cardH, radius)

	cardBrush := win32.GdipCreateLineBrush(
		win32.GdipPointF{X: 0, Y: 0},
		win32.GdipPointF{X: 0, Y: cardH},
		withAlpha(255, 253, 248, a),
		withAlpha(246, 240, 229, a),
	)
	defer win32.GdipDeleteBrush(cardBrush)
	win32.GdipFillPath(g, cardBrush, cardPath)

	borderPen := win32.GdipCreatePen1(withAlpha(221, 211, 196, a), 1.0*sc)
	defer win32.GdipDeletePen(borderPen)
	win32.GdipDrawPath(g, borderPen, cardPath)

	barH := barHeightDip * sc
	barLeft := pad
	barRight := cardW - pad
	barTop := cardH - (barBottomMarginDip * sc) - barH
	barW := barRight - barLeft

	iconSize := iconSizeDip * sc
	iconGap := iconTextGapDip * sc
	textRight := cardW - pad - iconSize - iconGap
	textLeft := pad
	textWidth := textRight - textLeft

	textFormat := win32.GdipCreateStringFormat()
	defer win32.GdipDeleteStringFormat(textFormat)
	win32.GdipSetStringFormatFlags(textFormat, win32.StringFormatFlagsDirectionRightToLeft)
	win32.GdipSetStringFormatAlign(textFormat, win32.StringAlignmentNear)
	win32.GdipSetStringFormatLineAlign(textFormat, win32.StringAlignmentNear)

	measureRect := win32.GdipRectF{X: textLeft, Y: 0, Width: textWidth, Height: 8192.0}
	titleBounds := win32.GdipMeasureString(g, splashTitleText, s.titleFont, measureRect, textFormat)
	subtitleBounds := win32.GdipMeasureString(g, splashSubtitleText, s.subtitleFont, measureRect, textFormat)
	versionBounds := win32.GdipMeasureString(g, splashVersionText, s.subtitleFont, measureRect, textFormat)

	titleH := titleBounds.Height
	subtitleH := subtitleBounds.Height
	versionH := versionBounds.Height

	tightHeight := func(text string, hfont uintptr) float32 {
		if hfont == 0 || s.memdc == 0 {
			return 0
		}
		prev := win32.SelectObject(s.memdc, hfont)
		extent := win32.RECT{Left: 0, Top: 0, Right: int32(textWidth), Bottom: 0}
		win32.DrawTextCalcRect(s.memdc, text, &extent, win32.DT_CALCRECT|win32.DT_WORDBREAK|win32.DT_NOPREFIX|win32.DT_LEFT)
		win32.SelectObject(s.memdc, prev)
		return float32(extent.Bottom - extent.Top)
	}
	stepOrFallback := func(tight, measured float32) float32 {
		if tight > 0 {
			return tight
		}
		return measured
	}

	titleStep := stepOrFallback(tightHeight(splashTitleText, s.titleHFont), titleH)
	subtitleStep := stepOrFallback(tightHeight(splashSubtitleText, s.subtitleHFont), subtitleH)
	versionStep := stepOrFallback(tightHeight(splashVersionText, s.subtitleHFont), versionH)

	gap := titleSubtitleGap * sc
	blockH := titleStep + gap + subtitleStep + gap + versionStep

	contentTop := pad
	contentBottom := barTop - (barTopGapDip * sc)
	extraBlock := (contentBottom - contentTop - blockH) / 2.0
	if extraBlock < 0 {
		extraBlock = 0
	}
	blockTop := contentTop + extraBlock
	subtitleTop := blockTop + titleStep + gap
	versionTop := subtitleTop + subtitleStep + gap

	if s.splashIcon != 0 {
		extraIcon := (contentBottom - contentTop - iconSize) / 2.0
		if extraIcon < 0 {
			extraIcon = 0
		}
		iconTop := contentTop + extraIcon
		win32.GdipDrawImageRect(g, s.splashIcon, cardW-pad-iconSize, iconTop, iconSize, iconSize)
	}

	textBrush := win32.GdipCreateSolidFill(withAlpha(37, 33, 28, a))
	defer win32.GdipDeleteBrush(textBrush)
	mutedBrush := win32.GdipCreateSolidFill(withAlpha(122, 110, 93, a))
	defer win32.GdipDeleteBrush(mutedBrush)

	win32.GdipDrawString(g, splashTitleText, s.titleFont, win32.GdipRectF{X: textLeft, Y: blockTop, Width: textWidth, Height: titleH + (4.0 * sc)}, textFormat, textBrush)
	win32.GdipDrawString(g, splashSubtitleText, s.subtitleFont, win32.GdipRectF{X: textLeft, Y: subtitleTop, Width: textWidth, Height: subtitleH + (4.0 * sc)}, textFormat, mutedBrush)
	win32.GdipDrawString(g, splashVersionText, s.subtitleFont, win32.GdipRectF{X: textLeft, Y: versionTop, Width: textWidth, Height: versionH + (4.0 * sc)}, textFormat, mutedBrush)

	trackPath := win32.GdipCreatePath()
	defer win32.GdipDeletePath(trackPath)
	makeRoundRect(trackPath, barLeft, barTop, barW, barH, barH/2.0)
	trackBrush := win32.GdipCreateSolidFill(withAlpha(233, 225, 212, a))
	defer win32.GdipDeleteBrush(trackBrush)
	win32.GdipFillPath(g, trackBrush, trackPath)

	fillW := barW * clamp01(s.displayProgress)
	if fillW > 0.5*sc {
		fillWidth := fillW
		if fillWidth < barH {
			fillWidth = barH
		}
		fillLeft := barRight - fillWidth
		fillPath := win32.GdipCreatePath()
		defer win32.GdipDeletePath(fillPath)
		makeRoundRect(fillPath, fillLeft, barTop, fillWidth, barH, barH/2.0)
		fillBrush := win32.GdipCreateLineBrush(
			win32.GdipPointF{X: fillLeft, Y: barTop},
			win32.GdipPointF{X: barRight, Y: barTop},
			withAlpha(74, 157, 92, a),
			withAlpha(45, 120, 78, a),
		)
		defer win32.GdipDeleteBrush(fillBrush)
		win32.GdipFillPath(g, fillBrush, fillPath)
	}
}

func (s *SplashWindow) updateWindowImage() {
	if s.hwnd == 0 || s.dibBits == nil {
		return
	}
	s.paint()
	screenDC := win32.GetDC(0)
	size := win32.SIZE{CX: s.pixelWidth, CY: s.pixelHeight}
	source := win32.POINT{X: 0, Y: 0}
	blend := win32.BLENDFUNCTION{
		BlendOp:             win32.AC_SRC_OVER,
		SourceConstantAlpha: 255,
		AlphaFormat:         win32.AC_SRC_ALPHA,
	}
	win32.UpdateLayeredWindow(s.hwnd, screenDC, &size, s.memdc, &source, &blend, win32.ULW_ALPHA)
	win32.ReleaseDC(0, screenDC)
}

func (s *SplashWindow) handleMessage(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmSplashProgress:
		s.targetProgress = float32(int(wParam)) / 10000.0
		return 0
	case wmSplashFinish:
		if s.state == splashRunning {
			s.state = splashFadeOut
		} else if s.state == splashFadeIn {
			s.finishRequested = true
		}
		return 0
	case win32.WM_TIMER:
		if wParam == splashAnimTimerID {
			now := win32.GetTickCount64()
			var dt float32
			if s.lastTick != 0 {
				dt = float32(now-s.lastTick) / 1000.0
			}
			s.lastTick = now

			dur := fadeInSeconds
			if s.state == splashFadeOut {
				dur = fadeOutSeconds
			}
			fadeSpeed := 1.0 / dur
			switch s.state {
			case splashFadeIn:
				s.alpha += dt * 255.0 * fadeSpeed
				if s.alpha >= 255.0 {
					s.alpha = 255.0
					if s.finishRequested {
						s.state = splashFadeOut
					} else {
						s.state = splashRunning
					}
				}
			case splashFadeOut:
				s.alpha -= dt * 255.0 * fadeSpeed
				if s.alpha <= 0.0 {
					s.alpha = 0.0
					win32.DestroyWindow(hwnd)
					return 0
				}
			}

			lerp := dt * 9.0
			if lerp > 1.0 {
				lerp = 1.0
			}
			s.displayProgress += (s.targetProgress - s.displayProgress) * lerp
			s.updateWindowImage()
		}
		return 0
	case win32.WM_ERASEBKGND:
		return 1
	case win32.WM_DESTROY:
		win32.KillTimer(s.hwnd, splashAnimTimerID)
		win32.PostQuitMessage(0)
		return 0
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}
