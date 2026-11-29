package taskbar

import (
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"sezij/internal/calendar"
	"sezij/internal/win32"
)

func isCandidateFlyoutClass(cls string) bool {
	switch cls {
	case "Windows.UI.Core.CoreWindow",
		"XamlExplorerHostIslandWindow",
		"ControlCenterWindow",
		"ClockFlyoutWindow",
		"ApplicationFrameWindow":
		return true
	}
	return false
}

var (
	enumFlyoutMu   sync.Mutex
	enumFlyoutList []uintptr
	enumFlyoutCB   = syscall.NewCallback(func(hwnd, lParam uintptr) uintptr {
		if !win32.IsWindowVisible(hwnd) || win32.DwmIsWindowCloaked(hwnd) {
			return 1
		}
		if isCandidateFlyoutClass(win32.GetClassName(hwnd)) {
			var r win32.RECT
			if win32.GetWindowRect(hwnd, &r) && (r.Right-r.Left) >= 200 && (r.Bottom-r.Top) >= 200 {
				enumFlyoutList = append(enumFlyoutList, hwnd)
			}
		}
		return 1
	})
)

func collectFlyoutCandidates() []uintptr {
	enumFlyoutMu.Lock()
	defer enumFlyoutMu.Unlock()
	enumFlyoutList = enumFlyoutList[:0]

	// Check the foreground window first since clicking the clock focuses the flyout.
	fg := win32.GetForegroundWindow()
	if fg != 0 && win32.IsWindowVisible(fg) && !win32.DwmIsWindowCloaked(fg) &&
		isCandidateFlyoutClass(win32.GetClassName(fg)) {
		var r win32.RECT
		if win32.GetWindowRect(fg, &r) && (r.Right-r.Left) >= 200 && (r.Bottom-r.Top) >= 200 {
			enumFlyoutList = append(enumFlyoutList, fg)
		}
	}

	win32.EnumWindows(enumFlyoutCB, 0)
	if len(enumFlyoutList) == 0 {
		return nil
	}
	// Deduplicate while preserving foreground-first order.
	out := make([]uintptr, 0, len(enumFlyoutList))
	for _, h := range enumFlyoutList {
		dup := false
		for _, prev := range out {
			if prev == h {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, h)
		}
	}
	return out
}

func makeStringCondition(uia uintptr, propID int32, value string) uintptr {
	var v win32.VARIANT
	win32.VariantInit(&v)
	v.VT = win32.VT_BSTR
	v.Val = win32.SysAllocString(value)
	if v.Val == 0 {
		win32.VariantClear(&v)
		return 0
	}
	var cond uintptr
	hr := win32.IUIAutomationCreatePropertyCondition(uia, propID, &v, &cond)
	win32.VariantClear(&v)
	if win32.FAILED(hr) {
		win32.ComRelease(&cond)
		return 0
	}
	return cond
}

func makeIntCondition(uia uintptr, propID int32, value int32) uintptr {
	var v win32.VARIANT
	win32.VariantInit(&v)
	v.VT = win32.VT_I4
	v.Val = uintptr(uint32(value))
	var cond uintptr
	hr := win32.IUIAutomationCreatePropertyCondition(uia, propID, &v, &cond)
	win32.VariantClear(&v)
	if win32.FAILED(hr) {
		win32.ComRelease(&cond)
		return 0
	}
	return cond
}

// FlyoutWatcher monitors Windows 11's Notification Center / Calendar Flyout via
// UI Automation and resolves the displayed month/year so CalendarOverlayWindow
// can dock a synchronized dual Jalali/Gregorian calendar card right beside it.
type FlyoutWatcher struct {
	mu      sync.Mutex
	current *calendar.ResolvedCalendarFlyout
	stop    atomic.Bool
	started atomic.Bool
	wg      sync.WaitGroup
}

func NewFlyoutWatcher() *FlyoutWatcher {
	return &FlyoutWatcher{}
}

func (w *FlyoutWatcher) Start() {
	if w.started.Swap(true) {
		return
	}
	w.stop.Store(false)
	w.wg.Add(1)
	go w.run()
}

func (w *FlyoutWatcher) Stop() {
	w.stop.Store(true)
	w.wg.Wait()
	w.started.Store(false)
}

func (w *FlyoutWatcher) Current() *calendar.ResolvedCalendarFlyout {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.current == nil {
		return nil
	}
	cp := *w.current
	if len(w.current.Cells) > 0 {
		cp.Cells = make([]calendar.ResolvedFlyoutCell, len(w.current.Cells))
		copy(cp.Cells, w.current.Cells)
	}
	return &cp
}

func (w *FlyoutWatcher) publish(v *calendar.ResolvedCalendarFlyout) {
	w.mu.Lock()
	w.current = v
	w.mu.Unlock()
}

func (w *FlyoutWatcher) run() {
	defer w.wg.Done()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	comInit := win32.SUCCEEDED(win32.CoInitializeEx(win32.COINIT_MULTITHREADED))
	if !comInit {
		return
	}
	defer win32.CoUninitialize()

	var uia uintptr
	var condCalClass uintptr
	var condCalType uintptr
	var condHeader uintptr

	defer func() {
		win32.ComRelease(&condHeader)
		win32.ComRelease(&condCalType)
		win32.ComRelease(&condCalClass)
		win32.ComRelease(&uia)
	}()

	ensureUIA := func() bool {
		if uia != 0 {
			return true
		}
		if win32.FAILED(win32.CoCreateInstance(&win32.CLSID_CUIAutomation, win32.CLSCTX_INPROC_SERVER, &win32.IID_IUIAutomation, &uia)) || uia == 0 {
			return false
		}
		condCalClass = makeStringCondition(uia, win32.UIA_ClassNamePropertyId, "CalendarView")
		condCalType = makeIntCondition(uia, win32.UIA_ControlTypePropertyId, win32.UIA_CalendarControlTypeId)
		condHeader = makeStringCondition(uia, win32.UIA_AutomationIdPropertyId, "HeaderButton")
		if condCalClass == 0 || condCalType == 0 || condHeader == 0 {
			win32.ComRelease(&condHeader)
			win32.ComRelease(&condCalType)
			win32.ComRelease(&condCalClass)
			win32.ComRelease(&uia)
			return false
		}
		return true
	}

	inspectFlyout := func(hwnd uintptr) *calendar.ResolvedCalendarFlyout {
		if !ensureUIA() {
			return nil
		}
		var flyoutRect win32.RECT
		if !win32.GetWindowRect(hwnd, &flyoutRect) {
			return nil
		}
		var monInfo win32.MONITORINFO
		hMon := win32.MonitorFromWindow(hwnd, win32.MONITOR_DEFAULTTONEAREST)
		if hMon == 0 || !win32.GetMonitorInfo(hMon, &monInfo) {
			return nil
		}

		var root uintptr
		if win32.FAILED(win32.IUIAutomationElementFromHandle(uia, hwnd, &root)) || root == 0 {
			return nil
		}
		defer win32.ComRelease(&root)

		var calView uintptr
		win32.IUIAutomationElementFindFirst(root, win32.TreeScope_Descendants, condCalClass, &calView)
		if calView == 0 {
			win32.IUIAutomationElementFindFirst(root, win32.TreeScope_Descendants, condCalType, &calView)
		}
		if calView == 0 {
			return nil
		}
		defer win32.ComRelease(&calView)

		if off, ok := win32.IUIAutomationElementGetCurrentIsOffscreen(calView); ok && off {
			return nil
		}
		var calRect win32.RECT
		if win32.FAILED(win32.IUIAutomationElementGetCurrentBoundingRectangle(calView, &calRect)) ||
			(calRect.Right-calRect.Left) < 180 || (calRect.Bottom-calRect.Top) < 160 {
			return nil
		}

		sys := calendar.CalendarSystemGregorian
		today := calendar.LocalGregorian()
		year, month := today.Year, today.Month
		var headerRect win32.RECT

		var headerElem uintptr
		if win32.SUCCEEDED(win32.IUIAutomationElementFindFirst(calView, win32.TreeScope_Descendants, condHeader, &headerElem)) && headerElem != 0 {
			if headerText, ok := win32.IUIAutomationElementGetCurrentName(headerElem); ok && headerText != "" {
				if parsedSys, py, pm, pok := calendar.ParseCalendarHeader(headerText); pok {
					sys, year, month = parsedSys, py, pm
				}
			}
			win32.IUIAutomationElementGetCurrentBoundingRectangle(headerElem, &headerRect)
			win32.ComRelease(&headerElem)
		}

		jYear, jMonth, headerTitle, headerSub, cells := calendar.BuildMonthlyCalendarCells(sys, year, month)
		if len(cells) == 0 {
			return nil
		}

		return &calendar.ResolvedCalendarFlyout{
			FlyoutRect:   flyoutRect,
			CalendarRect: calRect,
			MonitorRect:  monInfo.RcWork,
			HeaderRect:   headerRect,
			System:       calendar.CalendarSystemJalali,
			Year:         jYear,
			Month:        jMonth,
			HeaderTitle:  headerTitle,
			HeaderSub:    headerSub,
			DPI:          dpiForWindowSafe(hwnd),
			Cells:        cells,
		}
	}

	for !w.stop.Load() {
		candidates := collectFlyoutCandidates()
		var active *calendar.ResolvedCalendarFlyout
		for _, hwnd := range candidates {
			if res := inspectFlyout(hwnd); res != nil {
				active = res
				break
			}
		}
		w.publish(active)

		sleepMs := 200
		if active != nil {
			sleepMs = 120
		}
		for elapsed := 0; elapsed < sleepMs && !w.stop.Load(); elapsed += 40 {
			time.Sleep(40 * time.Millisecond)
		}
	}
}
