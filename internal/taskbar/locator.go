package taskbar

import (
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"sezji/internal/win32"
)

const (
	taskbarClass          = "Shell_TrayWnd"
	secondaryTaskbarClass = "Shell_SecondaryTrayWnd"
	trayNotifyClass       = "TrayNotifyWnd"
	clockAutomationClass  = "SystemTray.OmniButton"
	dateTimeContentClass  = "SystemTray.DateTimeIconContent"
)

type ClockPlacement struct {
	Clock          win32.RECT
	ClockText      win32.RECT
	HasClockText   bool
	TrayNotify     win32.RECT
	HasTrayNotify  bool
	Monitor        win32.RECT
	TaskbarWindow  uintptr
	DPI            uint32
	Valid          bool
	TaskbarVisible bool
}

type cachedTaskbar struct {
	hwnd  uintptr
	root  uintptr
	clock uintptr
}

var (
	enumTaskbarsMu   sync.Mutex
	enumTaskbarsList []uintptr
	enumTaskbarsCB   = syscall.NewCallback(func(hwnd, lParam uintptr) uintptr {
		cls := win32.GetClassName(hwnd)
		if cls == taskbarClass || cls == secondaryTaskbarClass {
			enumTaskbarsList = append(enumTaskbarsList, hwnd)
		}
		return 1
	})
)

func collectTaskbarWindows() []uintptr {
	enumTaskbarsMu.Lock()
	defer enumTaskbarsMu.Unlock()
	enumTaskbarsList = enumTaskbarsList[:0]
	win32.EnumWindows(enumTaskbarsCB, 0)
	out := make([]uintptr, len(enumTaskbarsList))
	copy(out, enumTaskbarsList)
	return out
}

func isPlausibleClockRect(candidate, taskbar win32.RECT) bool {
	width := candidate.Right - candidate.Left
	height := candidate.Bottom - candidate.Top
	if width < 20 || height < 20 || width > 500 || height > 160 {
		return false
	}
	var inter win32.RECT
	if !win32.IntersectRect(&inter, candidate, taskbar) {
		return false
	}
	candidateArea := int64(width) * int64(height)
	visibleArea := int64(inter.Right-inter.Left) * int64(inter.Bottom-inter.Top)
	return candidateArea > 0 && visibleArea*2 >= candidateArea
}

func isTaskbarMostlyVisible(taskbar, monitor win32.RECT) bool {
	var inter win32.RECT
	if !win32.IntersectRect(&inter, taskbar, monitor) {
		return false
	}
	taskbarArea := int64(taskbar.Right-taskbar.Left) * int64(taskbar.Bottom-taskbar.Top)
	visibleArea := int64(inter.Right-inter.Left) * int64(inter.Bottom-inter.Top)
	return taskbarArea > 0 && visibleArea*2 >= taskbarArea
}

func dpiForWindowSafe(hwnd uintptr) uint32 {
	dpi := win32.GetDpiForWindow(hwnd)
	if dpi == 0 {
		return 96
	}
	return dpi
}

func getClockRectFromNotifyWindow(taskbar uintptr, taskbarRect win32.RECT) (win32.RECT, bool) {
	notify := win32.FindWindowEx(taskbar, 0, trayNotifyClass)
	if notify == 0 {
		return win32.RECT{}, false
	}
	var notifyRect win32.RECT
	if !win32.GetWindowRect(notify, &notifyRect) {
		return win32.RECT{}, false
	}

	dpi := int32(dpiForWindowSafe(taskbar))
	showDesktopStrip := win32.MulDiv(12, dpi, 96)
	if showDesktopStrip < 8 {
		showDesktopStrip = 8
	}
	clockWidth := win32.MulDiv(70, dpi, 96)
	if clockWidth < 50 {
		clockWidth = 50
	}

	var result win32.RECT
	if taskbarRect.Right-taskbarRect.Left >= taskbarRect.Bottom-taskbarRect.Top {
		result.Left = notifyRect.Right - showDesktopStrip - clockWidth
		result.Top = notifyRect.Top
		result.Right = notifyRect.Right - showDesktopStrip
		result.Bottom = notifyRect.Bottom
	} else {
		clockHeight := win32.MulDiv(70, dpi, 96)
		if clockHeight < 50 {
			clockHeight = 50
		}
		result.Left = notifyRect.Left
		result.Top = notifyRect.Bottom - showDesktopStrip - clockHeight
		result.Right = notifyRect.Right
		result.Bottom = notifyRect.Bottom - showDesktopStrip
	}
	return result, isPlausibleClockRect(result, taskbarRect)
}

// Locator polls every Explorer taskbar's UI Automation tree for its clock button
// on a dedicated OS-locked goroutine so UIA calls never stall the UI thread.
type Locator struct {
	mu         sync.Mutex
	placements []ClockPlacement
	stop       atomic.Bool
	started    atomic.Bool
	wg         sync.WaitGroup
}

func NewLocator() *Locator {
	return &Locator{}
}

func (l *Locator) Start() {
	if l.started.Swap(true) {
		return
	}
	l.stop.Store(false)
	l.wg.Add(1)
	go l.run()
}

func (l *Locator) Stop() {
	l.stop.Store(true)
	l.wg.Wait()
	l.started.Store(false)
}

func (l *Locator) Placements() []ClockPlacement {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.placements) == 0 {
		return nil
	}
	out := make([]ClockPlacement, len(l.placements))
	copy(out, l.placements)
	return out
}

func (l *Locator) publish(value []ClockPlacement) {
	l.mu.Lock()
	l.placements = value
	l.mu.Unlock()
}

func hasClockTextToken(name string) bool {
	digits := 0
	hasSep := false
	for _, r := range name {
		if (r >= '0' && r <= '9') || (r >= '۰' && r <= '۹') || (r >= '٠' && r <= '٩') {
			digits++
		} else if r == ':' || r == '/' || r == '-' || r == '.' {
			hasSep = true
		}
	}
	return (hasSep && digits >= 2) || digits >= 3
}

func resolveClockTextRect(clockElem, dateTimeCond, textCond uintptr, clockRect win32.RECT, dpi uint32) win32.RECT {
	if dpi == 0 {
		dpi = 96
	}
	if clockElem != 0 && dateTimeCond != 0 {
		var dtElem uintptr
		if win32.SUCCEEDED(win32.IUIAutomationElementFindFirst(clockElem, win32.TreeScope_Descendants, dateTimeCond, &dtElem)) && dtElem != 0 {
			var r win32.RECT
			ok := win32.SUCCEEDED(win32.IUIAutomationElementGetCurrentBoundingRectangle(dtElem, &r))
			win32.ComRelease(&dtElem)
			if ok && r.Right > r.Left+16 && r.Bottom > r.Top+12 {
				var inter win32.RECT
				if win32.IntersectRect(&inter, r, clockRect) {
					inter.Top = clockRect.Top
					inter.Bottom = clockRect.Bottom
					return inter
				}
			}
		}
	}

	if clockElem != 0 && textCond != 0 {
		var texts uintptr
		if win32.SUCCEEDED(win32.IUIAutomationElementFindAll(clockElem, win32.TreeScope_Descendants, textCond, &texts)) && texts != 0 {
			var count int32
			win32.IUIAutomationElementArrayGetLength(texts, &count)
			var union win32.RECT
			haveUnion := false
			for i := int32(0); i < count; i++ {
				var el uintptr
				if win32.FAILED(win32.IUIAutomationElementArrayGetElement(texts, i, &el)) || el == 0 {
					continue
				}
				name, _ := win32.IUIAutomationElementGetCurrentName(el)
				var r win32.RECT
				ok := win32.SUCCEEDED(win32.IUIAutomationElementGetCurrentBoundingRectangle(el, &r))
				win32.ComRelease(&el)
				if !ok || !hasClockTextToken(name) || r.Right <= r.Left+12 || r.Bottom <= r.Top+6 {
					continue
				}
				var inter win32.RECT
				if !win32.IntersectRect(&inter, r, clockRect) {
					continue
				}
				if !haveUnion {
					union = inter
					haveUnion = true
				} else {
					if inter.Left < union.Left {
						union.Left = inter.Left
					}
					if inter.Right > union.Right {
						union.Right = inter.Right
					}
					if inter.Top < union.Top {
						union.Top = inter.Top
					}
					if inter.Bottom > union.Bottom {
						union.Bottom = inter.Bottom
					}
				}
			}
			win32.ComRelease(&texts)
			if haveUnion && union.Right-union.Left >= 24 {
				pad := win32.MulDiv(4, int32(dpi), 96)
				union.Left -= pad
				if union.Left < clockRect.Left {
					union.Left = clockRect.Left
				}
				union.Right += pad
				if union.Right > clockRect.Right {
					union.Right = clockRect.Right
				}
				union.Top = clockRect.Top
				union.Bottom = clockRect.Bottom
				return union
			}
		}
	}

	// Geometric fallback when OmniButton exposes no child UIA text nodes:
	// on Windows 11 with the notification bell enabled, the bell occupies ~28-30 DIPs
	// on the right side of the OmniButton.
	clockW := clockRect.Right - clockRect.Left
	wideWithBell := win32.MulDiv(92, int32(dpi), 96)
	bellW := win32.MulDiv(28, int32(dpi), 96)
	if clockW > wideWithBell && clockW-bellW >= win32.MulDiv(56, int32(dpi), 96) {
		trimmed := clockRect
		trimmed.Right -= bellW
		return trimmed
	}
	return clockRect
}

func (l *Locator) run() {
	defer l.wg.Done()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	comInit := win32.SUCCEEDED(win32.CoInitializeEx(win32.COINIT_MULTITHREADED))
	if comInit {
		defer win32.CoUninitialize()
	}

	var automation uintptr
	var clockCondition uintptr
	var buttonCondition uintptr
	var dateTimeCondition uintptr
	var textCondition uintptr
	var cachedList []cachedTaskbar

	defer func() {
		for i := range cachedList {
			win32.ComRelease(&cachedList[i].clock)
			win32.ComRelease(&cachedList[i].root)
		}
		cachedList = nil
		win32.ComRelease(&textCondition)
		win32.ComRelease(&dateTimeCondition)
		win32.ComRelease(&buttonCondition)
		win32.ComRelease(&clockCondition)
		win32.ComRelease(&automation)
	}()

	ensureAutomation := func() bool {
		if automation != 0 {
			return true
		}
		var uia uintptr
		if win32.FAILED(win32.CoCreateInstance(&win32.CLSID_CUIAutomation, win32.CLSCTX_INPROC_SERVER, &win32.IID_IUIAutomation, &uia)) || uia == 0 {
			return false
		}
		var propVal win32.VARIANT
		win32.VariantInit(&propVal)
		propVal.VT = win32.VT_BSTR
		propVal.Val = win32.SysAllocString(clockAutomationClass)
		if propVal.Val == 0 {
			win32.VariantClear(&propVal)
			win32.ComRelease(&uia)
			return false
		}
		var cond uintptr
		hr := win32.IUIAutomationCreatePropertyCondition(uia, win32.UIA_ClassNamePropertyId, &propVal, &cond)
		win32.VariantClear(&propVal)
		if win32.FAILED(hr) || cond == 0 {
			win32.ComRelease(&cond)
			win32.ComRelease(&uia)
			return false
		}

		// Optional child conditions to isolate the clock/date text from the notification bell.
		var dtVal win32.VARIANT
		win32.VariantInit(&dtVal)
		dtVal.VT = win32.VT_BSTR
		dtVal.Val = win32.SysAllocString(dateTimeContentClass)
		if dtVal.Val != 0 {
			var dtCond uintptr
			if win32.SUCCEEDED(win32.IUIAutomationCreatePropertyCondition(uia, win32.UIA_ClassNamePropertyId, &dtVal, &dtCond)) && dtCond != 0 {
				dateTimeCondition = dtCond
			}
			win32.VariantClear(&dtVal)
		}
		var txtVal win32.VARIANT
		win32.VariantInit(&txtVal)
		txtVal.VT = win32.VT_I4
		txtVal.Val = win32.UIA_TextControlTypeId
		var tCond uintptr
		if win32.SUCCEEDED(win32.IUIAutomationCreatePropertyCondition(uia, win32.UIA_ControlTypePropertyId, &txtVal, &tCond)) && tCond != 0 {
			textCondition = tCond
		}

		var btnVal win32.VARIANT
		win32.VariantInit(&btnVal)
		btnVal.VT = win32.VT_I4
		btnVal.Val = win32.UIA_ButtonControlTypeId
		var bCond uintptr
		if win32.SUCCEEDED(win32.IUIAutomationCreatePropertyCondition(uia, win32.UIA_ControlTypePropertyId, &btnVal, &bCond)) && bCond != 0 {
			buttonCondition = bCond
		}

		automation = uia
		clockCondition = cond
		return true
	}

	findBestClockIn := func(cond uintptr, requireClockName bool, taskbarRect win32.RECT, dpi uint32, cached *cachedTaskbar) (win32.RECT, bool) {
		var elements uintptr
		if cond == 0 || win32.FAILED(win32.IUIAutomationElementFindAll(cached.root, win32.TreeScope_Descendants, cond, &elements)) || elements == 0 {
			return win32.RECT{}, false
		}
		defer win32.ComRelease(&elements)
		var count int32
		win32.IUIAutomationElementArrayGetLength(elements, &count)
		var best uintptr
		var bestRect win32.RECT
		bestHasClockName := false
		minClockW := win32.MulDiv(42, int32(dpi), 96)
		if minClockW < 36 {
			minClockW = 36
		}
		for i := int32(0); i < count; i++ {
			var candidate uintptr
			if win32.FAILED(win32.IUIAutomationElementArrayGetElement(elements, i, &candidate)) || candidate == 0 {
				continue
			}
			var candidateRect win32.RECT
			if win32.FAILED(win32.IUIAutomationElementGetCurrentBoundingRectangle(candidate, &candidateRect)) ||
				!isPlausibleClockRect(candidateRect, taskbarRect) ||
				candidateRect.Right-candidateRect.Left < minClockW {
				win32.ComRelease(&candidate)
				continue
			}
			candName, _ := win32.IUIAutomationElementGetCurrentName(candidate)
			candHasClockName := hasClockTextToken(candName)
			if requireClockName && !candHasClockName {
				win32.ComRelease(&candidate)
				continue
			}
			better := false
			if best == 0 {
				better = true
			} else if candHasClockName && !bestHasClockName {
				better = true
			} else if candHasClockName == bestHasClockName && candidateRect.Right > bestRect.Right {
				better = true
			}
			if better {
				win32.ComRelease(&best)
				best = candidate
				bestRect = candidateRect
				bestHasClockName = candHasClockName
			} else {
				win32.ComRelease(&candidate)
			}
		}
		if best != 0 {
			cached.clock = best
			return bestRect, true
		}
		return win32.RECT{}, false
	}

	locateClock := func(cached *cachedTaskbar, taskbarRect win32.RECT, placement *ClockPlacement) bool {
		if !comInit || !ensureAutomation() {
			return false
		}
		if cached.hwnd != placement.TaskbarWindow {
			cached.hwnd = placement.TaskbarWindow
			win32.ComRelease(&cached.root)
			win32.ComRelease(&cached.clock)
		}
		if cached.root == 0 {
			win32.IUIAutomationElementFromHandle(automation, cached.hwnd, &cached.root)
		}
		if cached.root == 0 {
			return false
		}

		var clockRect win32.RECT
		clockValid := false
		if cached.clock != 0 &&
			win32.SUCCEEDED(win32.IUIAutomationElementGetCurrentBoundingRectangle(cached.clock, &clockRect)) &&
			isPlausibleClockRect(clockRect, taskbarRect) {
			clockValid = true
		} else {
			win32.ComRelease(&cached.clock)
		}

		if !clockValid {
			if rect, ok := findBestClockIn(clockCondition, false, taskbarRect, placement.DPI, cached); ok {
				clockRect = rect
				clockValid = true
			} else if rect, ok := findBestClockIn(buttonCondition, true, taskbarRect, placement.DPI, cached); ok {
				clockRect = rect
				clockValid = true
			}
		}

		if !clockValid {
			return false
		}
		placement.Clock = clockRect
		placement.ClockText = resolveClockTextRect(cached.clock, dateTimeCondition, textCondition, clockRect, placement.DPI)
		placement.HasClockText = true
		return true
	}

	firstPass := true
	for !l.stop.Load() {
		taskbarWindows := collectTaskbarWindows()
		var found []ClockPlacement

		for _, tb := range taskbarWindows {
			var placement ClockPlacement
			placement.TaskbarWindow = tb

			var taskbarRect win32.RECT
			var monitorInfo win32.MONITORINFO
			if !win32.GetWindowRect(tb, &taskbarRect) ||
				!win32.GetMonitorInfo(win32.MonitorFromWindow(tb, win32.MONITOR_DEFAULTTONEAREST), &monitorInfo) {
				continue
			}

			dpi := dpiForWindowSafe(tb)
			placement.DPI = dpi
			idx := -1
			for i := range cachedList {
				if cachedList[i].hwnd == tb {
					idx = i
					break
				}
			}
			if idx < 0 {
				cachedList = append(cachedList, cachedTaskbar{hwnd: tb})
				idx = len(cachedList) - 1
			}

			located := false
			if !firstPass {
				located = locateClock(&cachedList[idx], taskbarRect, &placement)
			}
			if !located {
				if rect, ok := getClockRectFromNotifyWindow(tb, taskbarRect); ok {
					placement.Clock = rect
					located = true
				}
			}
			if !located {
				continue
			}

			if notify := win32.FindWindowEx(tb, 0, trayNotifyClass); notify != 0 {
				var notifyRect win32.RECT
				if win32.GetWindowRect(notify, &notifyRect) &&
					notifyRect.Right > notifyRect.Left &&
					notifyRect.Bottom > notifyRect.Top {
					placement.TrayNotify = notifyRect
					placement.HasTrayNotify = true
				}
			}

			placement.Monitor = monitorInfo.RcMonitor
			placement.DPI = dpi
			placement.Valid = true
			placement.TaskbarVisible = isTaskbarMostlyVisible(taskbarRect, monitorInfo.RcMonitor)
			found = append(found, placement)
		}

		// Drop cache entries for taskbars that no longer exist.
		alive := cachedList[:0]
		for i := range cachedList {
			keep := false
			for _, tb := range taskbarWindows {
				if tb == cachedList[i].hwnd {
					keep = true
					break
				}
			}
			if keep {
				alive = append(alive, cachedList[i])
			} else {
				win32.ComRelease(&cachedList[i].clock)
				win32.ComRelease(&cachedList[i].root)
			}
		}
		cachedList = alive

		l.publish(found)
		firstPass = false

		for i := 0; i < 8 && !l.stop.Load(); i++ {
			time.Sleep(80 * time.Millisecond)
		}
	}
}
