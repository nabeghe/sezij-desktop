package app

import (
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"sezij/internal/calendar"
	"sezij/internal/graphics"
	"sezij/internal/taskbar"
	"sezij/internal/ui"
	"sezij/internal/win32"
)

const (
	messageWindowClass = "SezijMessageWindow"
	runKeyPath         = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName       = "Sezij"
	settingsKeyPath    = `Software\Herminal\Sezij`
	startAtLogonValue  = "StartAtLogon"
)

func quotedExecutablePath() string {
	exe := win32.GetModuleFileName()
	if exe == "" {
		return ""
	}
	return `"` + exe + `"`
}

func startupEntryEnabled() bool {
	val, ok := win32.RegQueryHKCUString(runKeyPath, runValueName)
	if !ok {
		return false
	}
	cmd := quotedExecutablePath()
	return cmd != "" && cmd == val
}

func setStartupEntry(enabled bool) bool {
	if !enabled {
		return win32.RegDeleteHKCUValue(runKeyPath, runValueName)
	}
	cmd := quotedExecutablePath()
	if cmd == "" {
		return false
	}
	return win32.RegSetHKCUString(runKeyPath, runValueName, cmd)
}

func startAtLogonPreferred() bool {
	val, ok := win32.RegQueryHKCUDword(settingsKeyPath, startAtLogonValue)
	if !ok {
		return true
	}
	return val != 0
}

func rememberStartAtLogon(enabled bool) {
	v := uint32(0)
	if enabled {
		v = 1
	}
	win32.RegSetHKCUDword(settingsKeyPath, startAtLogonValue, v)
}

func isNativeTooltipClass(className string) bool {
	switch className {
	case "tooltips_class32",
		"XamlExplorerHostIslandWindow",
		"Xaml_WindowedPopupClass",
		"Windows.UI.Core.CoreWindow",
		"Microsoft.UI.Content.DesktopChildSiteBridge",
		"Microsoft.UI.Content.PopupWindowSiteBridge",
		"DirectUIHWND":
		return true
	}
	return false
}

type tooltipEnumContext struct {
	zone  win32.RECT
	clock win32.RECT
	pid   uint32
}

var (
	hideTooltipMu  sync.Mutex
	hideTooltipCtx tooltipEnumContext
	hideTooltipCB  = syscall.NewCallback(func(hwnd, lParam uintptr) uintptr {
		if !win32.IsWindowVisible(hwnd) {
			return 1
		}
		if win32.GetWindowThreadProcessId(hwnd) == hideTooltipCtx.pid {
			return 1
		}
		className := win32.GetClassName(hwnd)
		if className == "" || !isNativeTooltipClass(className) {
			return 1
		}
		var rect win32.RECT
		if !win32.GetWindowRect(hwnd, &rect) {
			return 1
		}
		width := rect.Right - rect.Left
		height := rect.Bottom - rect.Top
		if width <= 0 || height <= 0 || width > 520 || height > 280 {
			return 1
		}
		var overlap win32.RECT
		if win32.IntersectRect(&overlap, rect, hideTooltipCtx.clock) {
			overlapArea := int64(overlap.Right-overlap.Left) * int64(overlap.Bottom-overlap.Top)
			clockArea := int64(hideTooltipCtx.clock.Right-hideTooltipCtx.clock.Left) * int64(hideTooltipCtx.clock.Bottom-hideTooltipCtx.clock.Top)
			if clockArea > 0 && overlapArea*4 >= clockArea {
				return 1
			}
		}
		var inter win32.RECT
		if win32.IntersectRect(&inter, rect, hideTooltipCtx.zone) {
			win32.ShowWindow(hwnd, win32.SW_HIDE)
		}
		return 1
	})

	appMu          sync.RWMutex
	appInstances   = map[uintptr]*ClockApp{}
	appNextID      uintptr
	mouseHookOwner *ClockApp
	appWndProcCB   = syscall.NewCallback(appWndProc)
	mouseHookCB    = syscall.NewCallback(mouseHookProc)
	kbdHookCB      = syscall.NewCallback(keyboardHookProc)
)

func appWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	id := win32.GetWindowLongPtr(hwnd, win32.GWLP_USERDATA)
	if msg == win32.WM_NCCREATE {
		cs := (*win32.CREATESTRUCTW)(unsafe.Pointer(lParam))
		if cs != nil {
			id = cs.LpCreateParams
			win32.SetWindowLongPtr(hwnd, win32.GWLP_USERDATA, id)
		}
	}
	if id != 0 {
		appMu.RLock()
		self := appInstances[id]
		appMu.RUnlock()
		if self != nil {
			return self.handleMessage(hwnd, msg, wParam, lParam)
		}
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}

func mouseHookProc(code int32, wParam, lParam uintptr) uintptr {
	self := mouseHookOwner
	if code == win32.HC_ACTION && self != nil {
		info := (*win32.MSLLHOOKSTRUCT)(unsafe.Pointer(lParam))
		if info != nil {
			if self.triggerMode == "middle_click" && self.placement.Valid && cursorOverClock(self.placement, info.Pt) {
				if wParam == win32.WM_MBUTTONDOWN {
					if self.hwnd != 0 {
						win32.PostMessage(self.hwnd, win32.WM_HOTKEY, uintptr(GlobalHotkeyID), 0)
					}
					return 1
				}
				if wParam == win32.WM_MBUTTONUP {
					return 1
				}
			}
			if self.taskbarDateMode == "jalali" && self.taskbarDateClickAction == "popover" && self.flyoutWatcher.Current() == nil {
				var badgeRect win32.RECT
				if self.taskbarBadge.ScreenRect(&badgeRect) && win32.PtInRect(badgeRect, info.Pt) {
					if wParam == win32.WM_LBUTTONDOWN {
						if self.hwnd != 0 {
							win32.PostMessage(self.hwnd, win32.WM_HOTKEY, uintptr(GlobalHotkeyID), 0)
						}
						return 1
					}
					if wParam == win32.WM_LBUTTONUP {
						return 1
					}
				}
			}
			if wParam == win32.WM_LBUTTONDOWN || wParam == win32.WM_RBUTTONDOWN ||
				wParam == win32.WM_MBUTTONDOWN || wParam == win32.WM_XBUTTONDOWN {
				self.dismissForOutsideClick(info.Pt)
			}
			if (self.taskbarDateMode == "jalali" || self.taskbarDateMode == "over_clock") && self.hwnd != 0 &&
				(wParam == win32.WM_LBUTTONDOWN || wParam == win32.WM_LBUTTONUP ||
					wParam == win32.WM_RBUTTONDOWN || wParam == win32.WM_RBUTTONUP) {
				win32.PostMessage(self.hwnd, BadgeTopMostMessage, 0, 0)
			}
		}
	}
	return win32.CallNextHookEx(0, code, wParam, lParam)
}

func keyboardHookProc(code int32, wParam, lParam uintptr) uintptr {
	self := mouseHookOwner
	if code == win32.HC_ACTION && self != nil &&
		(wParam == win32.WM_KEYDOWN || wParam == win32.WM_SYSKEYDOWN) {
		kbd := (*win32.KBDLLHOOKSTRUCT)(unsafe.Pointer(lParam))
		if kbd != nil && self.hwnd != 0 {
			hk := self.hotkey
			if hk == "" {
				hk = calendar.DefaultHotkey
			}
			if mods, vk, ok := calendar.ParseHotkey(hk); ok && kbd.VkCode == vk {
				ctrlDown := win32.GetAsyncKeyState(win32.VK_CONTROL) < 0
				altDown := win32.GetAsyncKeyState(win32.VK_MENU) < 0
				shiftDown := win32.GetAsyncKeyState(win32.VK_SHIFT) < 0
				winDown := win32.GetAsyncKeyState(win32.VK_LWIN) < 0 || win32.GetAsyncKeyState(win32.VK_RWIN) < 0
				wantCtrl := mods&win32.MOD_CONTROL != 0
				wantAlt := mods&win32.MOD_ALT != 0
				wantShift := mods&win32.MOD_SHIFT != 0
				wantWin := mods&win32.MOD_WIN != 0
				if ctrlDown == wantCtrl && altDown == wantAlt && shiftDown == wantShift && winDown == wantWin {
					now := win32.GetTickCount64()
					if now-self.lastHotkeyTick >= 250 {
						self.lastHotkeyTick = now
						win32.PostMessage(self.hwnd, win32.WM_HOTKEY, uintptr(GlobalHotkeyID), 0)
					}
				}
			}
		}
	}
	return win32.CallNextHookEx(0, code, wParam, lParam)
}

type ClockApp struct {
	id                    uintptr
	instance              uintptr
	hwnd                  uintptr
	icon                  uintptr
	mouseHook             uintptr
	kbdHook               uintptr
	lastHotkeyTick        uint64
	taskbarCreatedMessage uint32
	pollTimerID           uintptr
	badgeBurstUntil       uint64

	graphics        graphics.Device
	tray            taskbar.TrayIcon
	locator         *taskbar.Locator
	flyoutWatcher   *taskbar.FlyoutWatcher
	calendar        *calendar.Service
	yearEvents      *calendar.YearEventsService
	tooltip         *ui.TooltipWindow
	about           *ui.AboutWindow
	settings        *ui.SettingsWindow
	badgeSettings   *ui.BadgeSettingsWindow
	eventDetail     *ui.EventDetailWindow
	calendarOverlay *ui.CalendarOverlayWindow
	taskbarBadge    *ui.TaskbarDateBadge

	placements []taskbar.ClockPlacement
	placement  taskbar.ClockPlacement

	popoverContent  calendar.PopoverContent
	shownContent    calendar.PopoverContent
	contentSnapshot   calendar.Snapshot
	contentDay        calendar.Date
	contentDayValid   bool
	contentPending    bool
	contentYearLoaded bool

	shuttingDown        bool
	hovering            bool
	pinnedByAction      bool
	hoverPopoverEnabled bool
	hoverDelayMs        uint64
	triggerMode         string
	taskbarDateMode        string
	taskbarDateStyle       string
	taskbarDatePos         string
	taskbarDateOffsetX     int
	taskbarDateOffsetY     int
	taskbarDateFontScale   int
	taskbarDatePadding     int
	taskbarDateTransparent bool
	taskbarDateColor       string
	taskbarDateClickAction string
	settingsFromPopover    bool
	hotkey                 string
	clickSuppressed     bool
	hasShownContent   bool
	menuOpen          bool
	revealOnStart     bool
	lastTrayRetryTick uint64
	lastTopMostTick   uint64
	hoverSinceTick    uint64
}

func NewClockApp(instance uintptr) *ClockApp {
	return &ClockApp{
		instance:        instance,
		locator:         taskbar.NewLocator(),
		flyoutWatcher:   taskbar.NewFlyoutWatcher(),
		calendar:        calendar.NewService(),
		yearEvents:      calendar.NewYearEventsService(),
		tooltip:         ui.NewTooltipWindow(),
		about:           ui.NewAboutWindow(),
		settings:        ui.NewSettingsWindow(),
		badgeSettings:   ui.NewBadgeSettingsWindow(),
		eventDetail:     ui.NewEventDetailWindow(),
		calendarOverlay: ui.NewCalendarOverlayWindow(),
		taskbarBadge:    ui.NewTaskbarDateBadge(),
	}
}

func (a *ClockApp) SetRevealOnStart() {
	a.revealOnStart = true
}

func (a *ClockApp) Initialize() bool {
	if a.instance == 0 {
		return false
	}

	a.icon = win32.LoadIcon(a.instance, uintptr(AppIconResourceID))
	if a.icon == 0 {
		a.icon = win32.LoadIcon(0, win32.IDI_APPLICATION)
	}
	if a.icon == 0 {
		return false
	}

	a.applyConfiguredTheme()

	a.taskbarCreatedMessage = win32.RegisterWindowMessage("TaskbarCreated")

	if !a.createMessageWindow() {
		return false
	}
	if !a.graphics.Initialize(a.instance, VazirmatnResourceID) {
		return false
	}
	if !a.tooltip.Create(&a.graphics, a.instance) {
		return false
	}
	a.tooltip.SetAboutHandler(func() { a.showAbout(true) })
	a.tooltip.SetSettingsHandler(func() { a.showSettings(true) })
	a.tooltip.SetRefreshHandler(func() { a.calendar.ForceRefresh() })
	a.tooltip.SetEventHandler(func(title, url string) { a.showEventDetail(title, url, true) })
	if !a.about.Create(&a.graphics, a.instance) {
		return false
	}
	if !a.settings.Create(&a.graphics, a.instance) {
		return false
	}
	if !a.badgeSettings.Create(&a.graphics, a.instance) {
		return false
	}
	a.badgeSettings.SetCallbacks(func(cfg calendar.Config) {
		a.applyRuntimeConfig(cfg)
	})
	a.settings.SetCallbacks(
		func(themeName string) {
			a.selectTheme(themeName)
		},
		func(cfg calendar.Config) {
			a.applyRuntimeConfig(cfg)
		},
		func() {
			a.calendar.ForceRefresh()
			todayG := calendar.LocalGregorian()
			todayJ := calendar.GregorianToJalali(todayG.Year, todayG.Month, todayG.Day)
			a.yearEvents.ForceRefresh(todayJ.Year)
		},
		func() {
			a.showBadgeSettings(a.settingsFromPopover)
		},
	)
	if !a.eventDetail.Create(&a.graphics, a.instance) {
		return false
	}
	a.calendarOverlay.Create(&a.graphics, a.instance)
	a.taskbarBadge.Create(&a.graphics, a.instance)
	a.calendarOverlay.SetServices(a.yearEvents, a.calendar.Snapshot, func(title, url string) {
		a.showEventDetail(title, url, false)
	})
	a.calendarOverlay.SetActionHandlers(
		func() {
			a.calendar.ForceRefresh()
			todayG := calendar.LocalGregorian()
			todayJ := calendar.GregorianToJalali(todayG.Year, todayG.Month, todayG.Day)
			a.yearEvents.ForceRefresh(todayJ.Year)
		},
		func() { a.showSettings(false) },
		func() { a.showAbout(false) },
	)
	a.registerConfiguredHotkey()

	if startAtLogonPreferred() {
		setStartupEntry(true)
	}

	a.locator.Start()
	a.flyoutWatcher.Start()
	a.calendar.Start()
	a.calendar.RequestToday()
	a.addTrayIcon()

	mouseHookOwner = a
	a.mouseHook = win32.SetWindowsHookEx(win32.WH_MOUSE_LL, mouseHookCB, a.instance, 0)
	a.kbdHook = win32.SetWindowsHookEx(win32.WH_KEYBOARD_LL, kbdHookCB, a.instance, 0)

	a.pollTimerID = win32.SetTimer(a.hwnd, PollTimerID, PollIntervalMs)
	return a.pollTimerID != 0
}

func (a *ClockApp) createMessageWindow() bool {
	wc := win32.WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(win32.WNDCLASSEXW{})),
		LpfnWndProc:   appWndProcCB,
		HInstance:     a.instance,
		HCursor:       win32.LoadCursor(0, win32.IDC_ARROW),
		LpszClassName: win32.UTF16Ptr(messageWindowClass),
	}
	atom, errno := win32.RegisterClassEx(&wc)
	if atom == 0 && errno != win32.ERROR_CLASS_ALREADY_EXISTS {
		return false
	}

	appMu.Lock()
	appNextID++
	a.id = appNextID
	appInstances[a.id] = a
	appMu.Unlock()

	a.hwnd = win32.CreateWindowEx(
		win32.WS_EX_TOOLWINDOW|win32.WS_EX_LAYERED,
		messageWindowClass, "Sezij", win32.WS_POPUP,
		-32000, -32000, 1, 1, 0, 0, a.instance, a.id,
	)
	if a.hwnd == 0 {
		return false
	}
	win32.ShowWindow(a.hwnd, win32.SW_SHOWNOACTIVATE)
	return true
}

func (a *ClockApp) Run() int {
	var msg win32.MSG
	for win32.GetMessage(&msg) > 0 {
		win32.TranslateMessage(&msg)
		win32.DispatchMessage(&msg)
	}
	a.Shutdown()
	return int(msg.WParam)
}

func (a *ClockApp) Shutdown() {
	if a.shuttingDown {
		return
	}
	a.shuttingDown = true

	if a.mouseHook != 0 {
		win32.UnhookWindowsHookEx(a.mouseHook)
		a.mouseHook = 0
	}
	if a.kbdHook != 0 {
		win32.UnhookWindowsHookEx(a.kbdHook)
		a.kbdHook = 0
	}
	if mouseHookOwner == a {
		mouseHookOwner = nil
	}

	if a.pollTimerID != 0 && a.hwnd != 0 {
		win32.KillTimer(a.hwnd, PollTimerID)
		a.pollTimerID = 0
	}

	a.tooltip.Destroy()
	a.about.Destroy()
	a.settings.Destroy()
	a.badgeSettings.Destroy()
	a.eventDetail.Destroy()
	a.calendarOverlay.Destroy()
	a.taskbarBadge.Destroy()
	a.graphics.Shutdown()
	a.calendar.Stop()
	a.flyoutWatcher.Stop()
	a.locator.Stop()
	a.tray.Remove()

	if a.hwnd != 0 {
		win32.UnregisterHotKey(a.hwnd, GlobalHotkeyID)
		win32.DestroyWindow(a.hwnd)
		a.hwnd = 0
	}
	if a.id != 0 {
		appMu.Lock()
		delete(appInstances, a.id)
		appMu.Unlock()
		a.id = 0
	}
	win32.UnregisterClass(messageWindowClass, a.instance)
}

func (a *ClockApp) handleMessage(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case win32.WM_TIMER:
		if wParam == PollTimerID {
			a.onPoll()
			return 0
		}
		if wParam == BadgeTopMostTimerID {
			a.taskbarBadge.EnsureTopMost()
			if win32.GetTickCount64() >= a.badgeBurstUntil {
				win32.KillTimer(hwnd, BadgeTopMostTimerID)
			}
			return 0
		}
	case TrayCallbackMessage:
		a.onTrayEvent(lParam)
		return 0
	case BadgeTopMostMessage:
		a.taskbarBadge.EnsureTopMost()
		a.badgeBurstUntil = win32.GetTickCount64() + 160
		win32.SetTimer(hwnd, BadgeTopMostTimerID, BadgeTopMostBurstMs)
		return 0
	case win32.WM_COMMAND:
		switch uint32(win32.LOWORD(wParam)) {
		case TrayAboutCommand:
			a.showAbout(false)
		case TrayExitCommand:
			a.Shutdown()
		}
		return 0
	case win32.WM_HOTKEY:
		if int32(wParam) == GlobalHotkeyID {
			a.togglePopoverFromHotkey()
		}
		return 0
	case win32.WM_CLOSE:
		a.Shutdown()
		return 0
	case win32.WM_DESTROY:
		win32.PostQuitMessage(0)
		return 0
	case win32.WM_QUERYENDSESSION:
		return 1
	case win32.WM_ENDSESSION:
		if wParam != 0 {
			a.Shutdown()
		}
		return 0
	case win32.WM_TIMECHANGE, win32.WM_DISPLAYCHANGE, win32.WM_SETTINGCHANGE, win32.WM_DPICHANGED, win32.WM_DWMCOLORIZATIONCOLORCHANGED:
		if cfg := calendar.LoadConfig(); cfg.Theme == "" || cfg.Theme == "auto" {
			a.applyConfiguredTheme()
		}
		a.resetHover()
		return 0
	case win32.WM_POWERBROADCAST:
		if wParam == win32.PBT_APMSUSPEND {
			a.resetHover()
		}
		return 1
	}

	if a.taskbarCreatedMessage != 0 && msg == a.taskbarCreatedMessage {
		a.addTrayIcon()
		a.resetHover()
		return 0
	}
	return win32.DefWindowProc(hwnd, msg, wParam, lParam)
}

func (a *ClockApp) preferredPlacement() taskbar.ClockPlacement {
	if a.placement.Valid {
		return a.placement
	}
	for _, candidate := range a.placements {
		if candidate.Valid {
			return candidate
		}
	}
	return a.placement
}

func (a *ClockApp) onPoll() {
	if a.shuttingDown {
		return
	}
	now := win32.GetTickCount64()
	if !a.tray.IsAdded() && now-a.lastTrayRetryTick >= TrayRetryIntervalMs {
		a.addTrayIcon()
	}
	a.calendar.RequestToday()

	a.taskbarBadge.EnsureTopMost()
	if now-a.lastTopMostTick >= TopMostReassertIntervalMs {
		a.lastTopMostTick = now
		a.calendarOverlay.EnsureTopMost()
		a.tooltip.EnsureTopMost()
		a.about.EnsureTopMost()
		a.settings.EnsureTopMost()
		a.badgeSettings.EnsureTopMost()
		a.eventDetail.EnsureTopMost()
	}

	if !a.eventDetail.IsVisible() && !a.settings.IsVisible() && !a.badgeSettings.IsVisible() && !a.about.IsVisible() {
		a.calendarOverlay.Sync(a.flyoutWatcher.Current())
	}

	a.placements = a.locator.Placements()

	var cursor win32.POINT
	haveCursor := win32.GetCursorPos(&cursor)

	foundUnderCursor := false
	if haveCursor {
		for _, candidate := range a.placements {
			if !candidate.Valid {
				continue
			}
			hit := candidate.Clock
			win32.InflateRect(&hit, 1, 1)
			if win32.PtInRect(hit, cursor) {
				a.placement = candidate
				foundUnderCursor = true
				break
			}
		}
	}
	if !foundUnderCursor {
		stillThere := false
		for _, candidate := range a.placements {
			if candidate.TaskbarWindow == a.placement.TaskbarWindow && candidate.Valid {
				a.placement = candidate
				stillThere = true
				break
			}
		}
		if !stillThere {
			a.placement = taskbar.ClockPlacement{}
			for _, candidate := range a.placements {
				if candidate.Valid {
					a.placement = candidate
					break
				}
			}
		}
	}

	a.refreshPopoverContent(a.calendar.Snapshot(), a.calendar.IsPending())
	a.syncTaskbarBadge()

	var aboutRect win32.RECT
	var settingsRect win32.RECT
	var bsRect win32.RECT
	var detailRect win32.RECT
	if a.about.ScreenRect(&aboutRect) || a.settings.ScreenRect(&settingsRect) || a.badgeSettings.ScreenRect(&bsRect) || a.eventDetail.ScreenRect(&detailRect) {
		if a.hovering || a.tooltip.IsVisible() {
			a.hovering = false
			a.hasShownContent = false
			a.tooltip.HideNow()
		}
		return
	}

	if !a.pinnedByAction && a.revealOnStart && haveCursor && a.placement.Valid &&
		(cursorOverClock(a.placement, cursor) || (a.tooltip.IsVisible() && a.tooltip.ContainsPoint(cursor, 0))) {
		a.revealOnStart = false
	}
	if a.revealOnStart || a.pinnedByAction {
		p := a.placement
		if !p.Valid {
			p = a.fallbackPlacement()
		}
		if p.Valid {
			if !a.tooltip.IsVisible() {
				if a.tooltip.Show(a.popoverContent, p.Clock, p.Monitor, p.DPI) {
					a.shownContent = a.popoverContent
					a.hasShownContent = true
					a.hovering = true
				}
			} else if a.hasShownContent && !calendar.SameContent(a.shownContent, a.popoverContent) &&
				a.tooltip.Update(a.popoverContent, p.Clock, p.Monitor, p.DPI) {
				a.shownContent = a.popoverContent
			}
			return
		}
	}

	if !a.hoverPopoverEnabled || a.triggerMode == "middle_click" || a.triggerMode == "shortcut_only" {
		a.resetHover()
		return
	}
	if a.triggerMode == "ctrl_hover" && !a.hovering && win32.GetAsyncKeyState(win32.VK_CONTROL) >= 0 {
		a.resetHover()
		return
	}

	if a.flyoutWatcher.Current() != nil {
		a.resetHover()
		return
	}

	if !haveCursor || !a.placement.Valid || !a.placement.TaskbarVisible {
		a.resetHover()
		return
	}

	content := a.popoverContent
	overClock := cursorOverClock(a.placement, cursor)
	dpi := int32(a.placement.DPI)
	if dpi == 0 {
		dpi = 96
	}
	proximity := ((34 * dpi) + 48) / 96
	if proximity < 10 {
		proximity = 10
	}
	overPopover := a.tooltip.IsVisible() && a.tooltip.ContainsPoint(cursor, proximity)
	nearAbout := false
	if a.about.ScreenRect(&aboutRect) {
		r := aboutRect
		win32.InflateRect(&r, proximity, proximity)
		nearAbout = win32.PtInRect(r, cursor)
	}
	if !overClock && !overPopover && !nearAbout {
		a.clickSuppressed = false
		a.resetHover()
		return
	}

	if overClock {
		if win32.GetAsyncKeyState(win32.VK_LBUTTON) < 0 ||
			win32.GetAsyncKeyState(win32.VK_RBUTTON) < 0 ||
			win32.GetAsyncKeyState(win32.VK_MBUTTON) < 0 {
			a.clickSuppressed = true
			a.resetHover()
			return
		}
		if a.clickSuppressed {
			a.clickSuppressed = false
		}
	}

	suppressNativeClockTooltip(a.placement)
	if !taskbarIsUnderClock(a.placement, cursor, overClock) {
		a.resetHover()
		return
	}

	if a.hoverSinceTick == 0 {
		a.hoverSinceTick = now
	}

	if !a.tooltip.IsVisible() && now-a.hoverSinceTick < a.hoverDelayMs {
		return
	}

	if !a.hovering {
		a.hovering = true
		if (!a.tooltip.IsVisible() || a.tooltip.IsHiding()) && a.tooltip.Show(content, a.placement.Clock, a.placement.Monitor, a.placement.DPI) {
			a.shownContent = content
			a.hasShownContent = true
		}
		return
	}

	if !a.tooltip.IsVisible() || a.tooltip.IsHiding() {
		if a.tooltip.Show(content, a.placement.Clock, a.placement.Monitor, a.placement.DPI) {
			a.shownContent = content
			a.hasShownContent = true
		}
		return
	}

	if a.hasShownContent && !calendar.SameContent(a.shownContent, content) &&
		a.tooltip.Update(content, a.placement.Clock, a.placement.Monitor, a.placement.DPI) {
		a.shownContent = content
	}
}

func (a *ClockApp) refreshPopoverContent(snapshot calendar.Snapshot, pending bool) {
	today := calendar.LocalGregorian()
	jal := snapshot.Jalali
	if jal.Year <= 0 {
		jal = calendar.GregorianToJalali(today.Year, today.Month, today.Day)
	}
	var yearOccs []calendar.Occasion
	var yearLoaded bool
	if a.yearEvents != nil {
		yearOccs, _, yearLoaded, _, _ = a.yearEvents.GetDay(jal)
	}
	if a.contentDayValid && calendar.SameDate(a.contentDay, today) &&
		calendar.SameSnapshot(a.contentSnapshot, snapshot) &&
		a.contentPending == pending &&
		a.contentYearLoaded == yearLoaded {
		return
	}
	content := calendar.MakePopoverContent(snapshot)
	if yearLoaded && len(yearOccs) > 0 && len(content.Occasions) > 0 {
		enriched := make([]calendar.Occasion, len(content.Occasions))
		copy(enriched, content.Occasions)
		for i := range enriched {
			if enriched[i].URL != "" {
				continue
			}
			want := strings.TrimSpace(enriched[i].Text)
			for _, yo := range yearOccs {
				if yo.URL != "" && strings.TrimSpace(yo.Text) == want {
					enriched[i].URL = yo.URL
					break
				}
			}
		}
		content.Occasions = enriched
	}
	content.Loading = !content.FromAPI && pending
	a.popoverContent = content
	a.contentSnapshot = snapshot
	a.contentDay = today
	a.contentDayValid = true
	a.contentPending = pending
	a.contentYearLoaded = yearLoaded
}

func suppressNativeClockTooltip(placement taskbar.ClockPlacement) {
	hideTooltipMu.Lock()
	defer hideTooltipMu.Unlock()
	zone := placement.Clock
	zone.Left -= 36
	zone.Right += 36
	zone.Top -= 240
	zone.Bottom += 12
	hideTooltipCtx = tooltipEnumContext{
		zone:  zone,
		clock: placement.Clock,
		pid:   win32.GetCurrentProcessId(),
	}
	win32.EnumWindows(hideTooltipCB, 0)
}

func (a *ClockApp) resetHover() {
	a.hoverSinceTick = 0
	a.hovering = false
	a.hasShownContent = false
	a.tooltip.Hide()
}

func (a *ClockApp) dismissForOutsideClick(screenPoint win32.POINT) {
	if a.shuttingDown {
		return
	}
	popoverOpen := a.tooltip.IsVisible()
	var aboutRect win32.RECT
	aboutOpen := a.about.ScreenRect(&aboutRect)
	var settingsRect win32.RECT
	settingsOpen := a.settings.ScreenRect(&settingsRect)
	var bsRect win32.RECT
	bsOpen := a.badgeSettings.ScreenRect(&bsRect)
	var detailRect win32.RECT
	detailOpen := a.eventDetail.ScreenRect(&detailRect)
	if !popoverOpen && !aboutOpen && !settingsOpen && !bsOpen && !detailOpen {
		return
	}
	if popoverOpen && a.tooltip.ContainsPoint(screenPoint, 0) {
		return
	}
	if aboutOpen && win32.PtInRect(aboutRect, screenPoint) {
		return
	}
	if settingsOpen && win32.PtInRect(settingsRect, screenPoint) {
		return
	}
	if bsOpen && win32.PtInRect(bsRect, screenPoint) {
		return
	}
	if detailOpen && win32.PtInRect(detailRect, screenPoint) {
		return
	}
	a.tooltip.HideNow()
	a.about.Hide()
	a.settings.Hide()
	a.badgeSettings.Hide()
	a.eventDetail.Hide()
	a.revealOnStart = false
	a.pinnedByAction = false
	a.resetHover()
}

func cursorOverClock(placement taskbar.ClockPlacement, cursor win32.POINT) bool {
	hit := placement.Clock
	padX := int32(8)
	padY := int32(6)
	if placement.DPI > 96 {
		padX = int32((8*placement.DPI + 48) / 96)
		padY = int32((6*placement.DPI + 48) / 96)
	}
	win32.InflateRect(&hit, padX, padY)
	return win32.PtInRect(hit, cursor)
}

func taskbarIsUnderClock(placement taskbar.ClockPlacement, cursor win32.POINT, useCursor bool) bool {
	if placement.TaskbarWindow == 0 {
		return false
	}
	pt := win32.POINT{
		X: (placement.Clock.Left + placement.Clock.Right) / 2,
		Y: (placement.Clock.Top + placement.Clock.Bottom) / 2,
	}
	if useCursor {
		pt = cursor
	}
	hit := win32.WindowFromPoint(pt)
	if hit == 0 {
		return false
	}
	className := win32.GetClassName(hit)
	if className != "" && (isNativeTooltipClass(className) || className == ui.TooltipClassName) {
		return true
	}
	if win32.GetAncestor(hit, win32.GA_ROOT) == placement.TaskbarWindow {
		return true
	}
	// Explorer's own XAML/tooltip host windows share its process ID, and Sezij's own windows are safe.
	taskbarPID := win32.GetWindowThreadProcessId(placement.TaskbarWindow)
	hitPID := win32.GetWindowThreadProcessId(hit)
	return hitPID == win32.GetCurrentProcessId() || (taskbarPID != 0 && hitPID == taskbarPID)
}

// taskbarBadgeAllowed returns true unless the taskbar is hidden or covered by a fullscreen window.
// Small popups (such as Show hidden icons / flyouts) must not hide the taskbar badge.
func taskbarBadgeAllowed(placement taskbar.ClockPlacement) bool {
	if !placement.Valid || !placement.TaskbarVisible || placement.TaskbarWindow == 0 {
		return false
	}
	if taskbarIsUnderClock(placement, win32.POINT{}, false) {
		return true
	}
	pt := win32.POINT{
		X: (placement.Clock.Left + placement.Clock.Right) / 2,
		Y: (placement.Clock.Top + placement.Clock.Bottom) / 2,
	}
	hit := win32.WindowFromPoint(pt)
	if hit == 0 {
		return true
	}
	root := win32.GetAncestor(hit, win32.GA_ROOT)
	if root == 0 {
		root = hit
	}
	var rect win32.RECT
	if !win32.GetWindowRect(root, &rect) {
		return true
	}
	monW := placement.Monitor.Right - placement.Monitor.Left
	monH := placement.Monitor.Bottom - placement.Monitor.Top
	winW := rect.Right - rect.Left
	winH := rect.Bottom - rect.Top
	if monW > 0 && monH > 0 && winW >= monW-4 && winH >= monH-4 {
		return false
	}
	return true
}

func (a *ClockApp) onTrayEvent(lParam uintptr) {
	if a.shuttingDown {
		return
	}
	event := uint32(win32.LOWORD(lParam))
	if event == win32.WM_CONTEXTMENU || event == win32.NIN_SELECT || event == win32.NIN_KEYSELECT {
		a.showTrayMenu()
	}
}

func (a *ClockApp) addTrayIcon() {
	a.lastTrayRetryTick = win32.GetTickCount64()
	if a.tray.IsAdded() || a.hwnd == 0 || a.icon == 0 {
		return
	}
	a.tray.Add(a.hwnd, a.icon, TrayCallbackMessage, "سه‌زیج")
}

func (a *ClockApp) showTrayMenu() {
	if a.menuOpen || a.shuttingDown || a.hwnd == 0 {
		return
	}
	a.menuOpen = true
	a.resetHover()

	menu := win32.CreatePopupMenu()
	if menu == 0 {
		a.menuOpen = false
		return
	}
	checkFlag := uint32(win32.MF_UNCHECKED)
	if startupEntryEnabled() {
		checkFlag = win32.MF_CHECKED
	}
	win32.AppendMenu(menu, win32.MF_STRING|checkFlag, uintptr(TrayStartupCommand), "\u200EStart with Windows")

	activeTheme := calendar.LoadConfig().Theme
	if activeTheme == "" {
		activeTheme = "auto"
	}
	themeMenu := win32.CreatePopupMenu()
	if themeMenu != 0 {
		appendThemeItem := func(cmd uint32, id, label string) {
			flag := uint32(win32.MF_UNCHECKED)
			if activeTheme == id {
				flag = win32.MF_CHECKED
			}
			win32.AppendMenu(themeMenu, win32.MF_STRING|flag, uintptr(cmd), "\u200E"+label)
		}
		appendThemeItem(TrayThemeAutoCommand, "auto", "Windows Auto (هماهنگ با ویندوز)")
		appendThemeItem(TrayThemeCreamCommand, "cream", "Warm Cream (کرمی گرم)")
		appendThemeItem(TrayThemeDarkCommand, "dark", "Midnight Dark (تیره شبانه)")
		appendThemeItem(TrayThemeOceanCommand, "ocean", "Ocean Blue (آبی اقیانوسی)")
		appendThemeItem(TrayThemeEmeraldCommand, "emerald", "Emerald (سبز زمردی)")
		appendThemeItem(TrayThemeCustomCommand, "custom", "Custom (theme.json)")
		win32.AppendMenu(themeMenu, win32.MF_SEPARATOR, 0, "")
		win32.AppendMenu(themeMenu, win32.MF_STRING, uintptr(TrayEditThemeFileCommand), "\u200EEdit theme.json...")
		win32.AppendMenu(menu, win32.MF_POPUP, themeMenu, "\u200ETheme (تم رنگی)")
	}

	win32.AppendMenu(menu, win32.MF_STRING, uintptr(TraySettingsCommand), "\u200ESettings (تنظیمات)")
	win32.AppendMenu(menu, win32.MF_STRING, uintptr(TrayAboutCommand), "\u200EAbout")
	win32.AppendMenu(menu, win32.MF_SEPARATOR, 0, "")
	win32.AppendMenu(menu, win32.MF_STRING, uintptr(TrayExitCommand), "\u200EExit")

	var cursor win32.POINT
	win32.GetCursorPos(&cursor)
	previous := win32.GetForegroundWindow()
	win32.SetForegroundWindow(a.hwnd)
	command := win32.TrackPopupMenu(menu, win32.TPM_RIGHTBUTTON|win32.TPM_RETURNCMD|win32.TPM_NONOTIFY, cursor.X, cursor.Y, a.hwnd)
	win32.DestroyMenu(menu)
	win32.PostMessage(a.hwnd, win32.WM_NULL, 0, 0)
	if previous != 0 && previous != a.hwnd && win32.IsWindow(previous) {
		win32.SetForegroundWindow(previous)
	}

	a.menuOpen = false
	switch command {
	case TrayStartupCommand:
		enabled := !startupEntryEnabled()
		setStartupEntry(enabled)
		rememberStartAtLogon(enabled)
	case TrayThemeAutoCommand:
		a.selectTheme("auto")
	case TrayThemeCreamCommand:
		a.selectTheme("cream")
	case TrayThemeDarkCommand:
		a.selectTheme("dark")
	case TrayThemeOceanCommand:
		a.selectTheme("ocean")
	case TrayThemeEmeraldCommand:
		a.selectTheme("emerald")
	case TrayThemeCustomCommand:
		calendar.EnsureThemeFile(graphics.DefaultThemeJSON())
		a.selectTheme("custom")
	case TrayEditThemeFileCommand:
		themePath := calendar.EnsureThemeFile(graphics.DefaultThemeJSON())
		if themePath != "" {
			win32.ShellExecuteOpen(themePath, "", win32.SW_SHOW)
		}
	case TraySettingsCommand:
		a.showSettings(false)
	case TrayAboutCommand:
		a.showAbout(false)
	case TrayExitCommand:
		a.Shutdown()
	}
}

func (a *ClockApp) applyConfiguredTheme() {
	calendar.EnsureThemeFile(graphics.DefaultThemeJSON())
	cfg := calendar.LoadConfig()
	a.applyRuntimeConfig(cfg)
	if cfg.Theme == "custom" {
		base, overrides := calendar.LoadThemeOverrides()
		graphics.SetCustomTheme(base, overrides)
		return
	}
	graphics.SetTheme(cfg.Theme)
}

func (a *ClockApp) applyRuntimeConfig(cfg calendar.Config) {
	graphics.SetFontScale(cfg.FontScale)
	a.hoverPopoverEnabled = cfg.HoverPopoverEnabled
	if cfg.HoverDelayMs < 0 {
		a.hoverDelayMs = 0
	} else {
		a.hoverDelayMs = uint64(cfg.HoverDelayMs)
	}
	a.triggerMode = calendar.NormalizeTriggerMode(cfg.TriggerMode)
	a.taskbarDateMode = calendar.NormalizeTaskbarDateMode(cfg.TaskbarDateMode)
	a.taskbarDateStyle = calendar.NormalizeTaskbarDateStyle(cfg.TaskbarDateStyle)
	a.taskbarDatePos = calendar.NormalizeTaskbarDatePos(cfg.TaskbarDatePos)
	a.taskbarDateOffsetX = cfg.TaskbarDateOffsetX
	a.taskbarDateOffsetY = cfg.TaskbarDateOffsetY
	a.taskbarDateFontScale = cfg.TaskbarDateFontScale
	a.taskbarDatePadding = cfg.TaskbarDatePadding
	a.taskbarDateTransparent = cfg.TaskbarDateTransparent
	a.taskbarDateColor = cfg.TaskbarDateColor
	a.taskbarDateClickAction = calendar.NormalizeTaskbarDateClickAction(cfg.TaskbarDateClickAction)
	if cfg.Hotkey != "" && cfg.Hotkey != a.hotkey {
		a.hotkey = cfg.Hotkey
		a.registerConfiguredHotkey()
	} else if a.hotkey == "" {
		a.hotkey = cfg.Hotkey
	}
	if !a.hoverPopoverEnabled {
		a.resetHover()
	}
}

func (a *ClockApp) syncTaskbarBadge() {
	if !taskbarBadgeAllowed(a.placement) {
		a.taskbarBadge.Hide()
		return
	}
	j := a.popoverContent.Jalali
	if j.Year <= 0 {
		a.taskbarBadge.Hide()
		return
	}
	switch a.taskbarDateMode {
	case "over_clock":
		timeText := calendar.CurrentWindowsClockTime()
		dateText := calendar.ToPersianDigits(calendar.FormatDate(j))
		a.taskbarBadge.Sync(a.placement, "over_clock", timeText, dateText, a.taskbarDateStyle, a.taskbarDatePos, a.taskbarDateOffsetX, a.taskbarDateOffsetY, a.taskbarDateFontScale, a.taskbarDatePadding, a.taskbarDateTransparent, a.taskbarDateColor, true)
	case "jalali":
		badgeText := calendar.ToPersianDigits(strconv.Itoa(j.Day) + " " + calendar.JalaliMonthName(j.Month))
		a.taskbarBadge.Sync(a.placement, "jalali", badgeText, "", a.taskbarDateStyle, a.taskbarDatePos, a.taskbarDateOffsetX, a.taskbarDateOffsetY, a.taskbarDateFontScale, a.taskbarDatePadding, a.taskbarDateTransparent, a.taskbarDateColor, true)
	default:
		a.taskbarBadge.Hide()
	}
}

func (a *ClockApp) registerConfiguredHotkey() {
	// Handled globally via WH_KEYBOARD_LL in keyboardHookProc for layout-independent reliability.
}

func (a *ClockApp) fallbackPlacement() taskbar.ClockPlacement {
	var cursor win32.POINT
	win32.GetCursorPos(&cursor)
	hMon := win32.MonitorFromPoint(cursor, win32.MONITOR_DEFAULTTOPRIMARY)
	var info win32.MONITORINFO
	if hMon != 0 && win32.GetMonitorInfo(hMon, &info) {
		return taskbar.ClockPlacement{
			Monitor: info.RcMonitor,
			Clock: win32.RECT{
				Left:   info.RcWork.Right - 140,
				Top:    info.RcWork.Bottom - 40,
				Right:  info.RcWork.Right - 12,
				Bottom: info.RcWork.Bottom,
			},
			DPI:            win32.GetDpiForSystem(),
			Valid:          true,
			TaskbarVisible: true,
		}
	}
	return taskbar.ClockPlacement{}
}

func (a *ClockApp) togglePopoverFromHotkey() {
	if a.shuttingDown || a.hwnd == 0 {
		return
	}
	if a.flyoutWatcher.Current() != nil {
		a.revealOnStart = false
		a.pinnedByAction = false
		a.resetHover()
		return
	}
	if a.tooltip.IsVisible() {
		a.revealOnStart = false
		a.pinnedByAction = false
		a.resetHover()
		return
	}
	a.about.Hide()
	a.settings.Hide()
	a.eventDetail.Hide()
	placement := a.preferredPlacement()
	if !placement.Valid {
		placement = a.fallbackPlacement()
	}
	if !placement.Valid {
		return
	}
	a.refreshPopoverContent(a.calendar.Snapshot(), a.calendar.IsPending())
	a.syncTaskbarBadge()
	a.revealOnStart = true
	a.pinnedByAction = true
	a.hovering = true
	if a.tooltip.Show(a.popoverContent, placement.Clock, placement.Monitor, placement.DPI) {
		a.shownContent = a.popoverContent
		a.hasShownContent = true
	}
}

func (a *ClockApp) selectTheme(name string) {
	cfg := calendar.LoadConfig()
	cfg.Theme = name
	calendar.SaveConfig(cfg)
	a.applyConfiguredTheme()
}

func (a *ClockApp) restorePreviousView(fromPopover bool) {
	if fromPopover {
		if a.placement.Valid && a.placement.TaskbarVisible {
			a.revealOnStart = true
			a.hovering = true
			a.tooltip.Show(a.popoverContent, a.placement.Clock, a.placement.Monitor, a.placement.DPI)
			a.shownContent = a.popoverContent
			a.hasShownContent = true
		}
		return
	}
	a.calendarOverlay.Sync(a.flyoutWatcher.Current())
	a.calendarOverlay.EnsureTopMost()
}

func (a *ClockApp) showSettings(fromPopover bool) {
	if a.shuttingDown || a.hwnd == 0 {
		return
	}
	a.settingsFromPopover = fromPopover
	a.resetHover()
	a.tooltip.HideNow()
	a.about.Hide()
	a.badgeSettings.Hide()
	a.eventDetail.Hide()

	placement := a.preferredPlacement()
	anchor := placement.Clock
	monitor := placement.Monitor
	dpi := placement.DPI
	if !placement.Valid {
		var cursor win32.POINT
		win32.GetCursorPos(&cursor)
		hMon := win32.MonitorFromPoint(cursor, win32.MONITOR_DEFAULTTOPRIMARY)
		var info win32.MONITORINFO
		if hMon != 0 && win32.GetMonitorInfo(hMon, &info) {
			monitor = info.RcMonitor
			anchor = win32.RECT{
				Left:   info.RcWork.Right - 200,
				Top:    info.RcWork.Bottom - 40,
				Right:  info.RcWork.Right,
				Bottom: info.RcWork.Bottom,
			}
		}
		dpi = win32.GetDpiForSystem()
	}
	flyout := a.flyoutWatcher.Current()
	if flyout != nil {
		a.settings.SetAvoidRect(flyout.FlyoutRect, true)
		if flyout.MonitorRect.Right > flyout.MonitorRect.Left {
			monitor = flyout.MonitorRect
		}
		if flyout.DPI != 0 {
			dpi = flyout.DPI
		}
		a.calendarOverlay.Hide()
	} else {
		a.settings.SetAvoidRect(win32.RECT{}, false)
	}
	if fromPopover || flyout != nil {
		a.settings.SetCloseHandler(func() { a.restorePreviousView(fromPopover) })
	} else {
		a.settings.SetCloseHandler(nil)
	}
	a.settings.Show(a.hwnd, anchor, monitor, dpi)
}

func (a *ClockApp) showBadgeSettings(fromPopover bool) {
	if a.shuttingDown || a.hwnd == 0 {
		return
	}
	a.resetHover()
	a.tooltip.HideNow()
	a.about.Hide()
	a.settings.Hide()
	a.eventDetail.Hide()

	placement := a.preferredPlacement()
	anchor := placement.Clock
	monitor := placement.Monitor
	dpi := placement.DPI
	if !placement.Valid {
		fb := a.fallbackPlacement()
		anchor = fb.Clock
		monitor = fb.Monitor
		dpi = fb.DPI
	}
	flyout := a.flyoutWatcher.Current()
	if flyout != nil {
		a.badgeSettings.SetAvoidRect(flyout.FlyoutRect, true)
		if flyout.MonitorRect.Right > flyout.MonitorRect.Left {
			monitor = flyout.MonitorRect
		}
		if flyout.DPI != 0 {
			dpi = flyout.DPI
		}
		a.calendarOverlay.Hide()
	} else {
		a.badgeSettings.SetAvoidRect(win32.RECT{}, false)
	}
	a.badgeSettings.Show(a.hwnd, anchor, monitor, dpi, func() {
		a.showSettings(fromPopover)
	})
}

func (a *ClockApp) showAbout(fromPopover bool) {
	if a.shuttingDown || a.hwnd == 0 {
		return
	}
	a.resetHover()
	a.tooltip.HideNow()
	a.settings.Hide()

	placement := a.preferredPlacement()
	anchor := placement.Clock
	monitor := placement.Monitor
	dpi := placement.DPI
	if !placement.Valid {
		var cursor win32.POINT
		win32.GetCursorPos(&cursor)
		hMon := win32.MonitorFromPoint(cursor, win32.MONITOR_DEFAULTTOPRIMARY)
		var info win32.MONITORINFO
		if hMon != 0 && win32.GetMonitorInfo(hMon, &info) {
			monitor = info.RcMonitor
			anchor = win32.RECT{
				Left:   info.RcWork.Right - 200,
				Top:    info.RcWork.Bottom - 40,
				Right:  info.RcWork.Right,
				Bottom: info.RcWork.Bottom,
			}
		}
		dpi = win32.GetDpiForSystem()
	}
	flyout := a.flyoutWatcher.Current()
	if flyout != nil {
		a.about.SetAvoidRect(flyout.FlyoutRect, true)
		if flyout.MonitorRect.Right > flyout.MonitorRect.Left {
			monitor = flyout.MonitorRect
		}
		if flyout.DPI != 0 {
			dpi = flyout.DPI
		}
		a.calendarOverlay.Hide()
	} else {
		a.about.SetAvoidRect(win32.RECT{}, false)
	}
	if fromPopover || flyout != nil {
		a.about.SetCloseHandler(func() { a.restorePreviousView(fromPopover) })
	} else {
		a.about.SetCloseHandler(nil)
	}
	a.about.Show(a.hwnd, anchor, monitor, dpi)
}

func (a *ClockApp) showEventDetail(title, url string, fromPopover bool) {
	if a.shuttingDown || a.hwnd == 0 {
		return
	}
	if url == "" && fromPopover && a.yearEvents != nil && a.popoverContent.Jalali.Year > 0 {
		if yearOccs, _, loaded, _, _ := a.yearEvents.GetDay(a.popoverContent.Jalali); loaded {
			want := strings.TrimSpace(title)
			for _, yo := range yearOccs {
				if yo.URL != "" && strings.TrimSpace(yo.Text) == want {
					url = yo.URL
					break
				}
			}
		}
	}
	a.resetHover()
	a.tooltip.HideNow()
	a.about.Hide()

	placement := a.preferredPlacement()
	anchor := placement.Clock
	monitor := placement.Monitor
	dpi := placement.DPI
	if !placement.Valid {
		var cursor win32.POINT
		win32.GetCursorPos(&cursor)
		hMon := win32.MonitorFromPoint(cursor, win32.MONITOR_DEFAULTTOPRIMARY)
		var info win32.MONITORINFO
		if hMon != 0 && win32.GetMonitorInfo(hMon, &info) {
			monitor = info.RcMonitor
			anchor = win32.RECT{
				Left:   info.RcWork.Right - 200,
				Top:    info.RcWork.Bottom - 40,
				Right:  info.RcWork.Right,
				Bottom: info.RcWork.Bottom,
			}
		}
		dpi = win32.GetDpiForSystem()
	}
	var onBack func()
	if fromPopover {
		a.eventDetail.SetAvoidRect(win32.RECT{}, false)
		onBack = func() {
			if a.placement.Valid && a.placement.TaskbarVisible {
				a.revealOnStart = true
				a.hovering = true
				a.tooltip.Show(a.popoverContent, a.placement.Clock, a.placement.Monitor, a.placement.DPI)
				a.shownContent = a.popoverContent
				a.hasShownContent = true
			}
		}
	} else {
		flyout := a.flyoutWatcher.Current()
		if flyout != nil {
			a.eventDetail.SetAvoidRect(flyout.FlyoutRect, true)
			if flyout.MonitorRect.Right > flyout.MonitorRect.Left {
				monitor = flyout.MonitorRect
			}
			if flyout.DPI != 0 {
				dpi = flyout.DPI
			}
		} else {
			a.eventDetail.SetAvoidRect(win32.RECT{}, false)
		}
		a.calendarOverlay.Hide()
		onBack = func() {
			a.calendarOverlay.Sync(a.flyoutWatcher.Current())
			a.calendarOverlay.EnsureTopMost()
		}
	}
	a.eventDetail.Show(a.hwnd, title, url, anchor, monitor, dpi, onBack)
}
