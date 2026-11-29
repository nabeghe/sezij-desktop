package ui

import (
	"runtime"
	"testing"
	"time"

	"sezij/internal/calendar"
	"sezij/internal/graphics"
	"sezij/internal/win32"
)

func TestTooltipAndAboutRenderPipeline(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	comHr := win32.CoInitializeEx(win32.COINIT_APARTMENTTHREADED)
	if win32.FAILED(comHr) && comHr != win32.RPC_E_CHANGED_MODE {
		t.Fatalf("CoInitializeEx failed: 0x%x", uint32(comHr))
	}
	if win32.SUCCEEDED(comHr) {
		defer win32.CoUninitialize()
	}

	instance := win32.GetModuleHandle()
	var dev graphics.Device
	if !dev.Initialize(instance, 200) {
		t.Fatalf("graphics.Device.Initialize failed")
	}
	defer dev.Shutdown()

	tooltip := NewTooltipWindow()
	if !tooltip.Create(&dev, instance) {
		t.Fatalf("TooltipWindow.Create failed")
	}
	defer tooltip.Destroy()

	monitor := win32.RECT{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	clock := win32.RECT{Left: 1820, Top: 1032, Right: 1900, Bottom: 1080}

	// Render loading state first (immediate open while time.ir is fetching in background)
	localContent := calendar.MakeLocalPopoverContent()
	localContent.Loading = true
	if !tooltip.Show(localContent, clock, monitor, 96) {
		t.Fatalf("TooltipWindow.Show (loading) failed")
	}
	if !tooltip.IsVisible() {
		t.Fatalf("TooltipWindow expected visible after Show")
	}

	// Drive animation ticks (exercises IDCompositionEffectGroup::SetOpacity and IDCompositionVisual::SetOffsetY)
	for i := 0; i < 10; i++ {
		tooltip.animate()
		time.Sleep(15 * time.Millisecond)
	}

	// Transition to offline fallback when Loading finishes without API data
	offlineContent := localContent
	offlineContent.Loading = false
	if !tooltip.Update(offlineContent, clock, monitor, 96) {
		t.Fatalf("TooltipWindow.Update (offline fallback) failed")
	}

	// Update with API holiday content + occasions
	apiContent := localContent
	apiContent.FromAPI = true
	apiContent.Holiday = true
	apiContent.HolidayKnown = true
	apiContent.Occasions = []calendar.Occasion{
		{Text: "مناسبت تعطیل آزمایشی", URL: "https://www.time.ir/event/test", Holiday: true},
		{Text: "مناسبت عادی بدون لینک", URL: "", Holiday: false},
	}
	if !tooltip.Update(apiContent, clock, monitor, 144) {
		t.Fatalf("TooltipWindow.Update (holiday + occasions @144dpi) failed")
	}
	if len(tooltip.links) != 2 {
		t.Fatalf("expected 2 link hit rects, got %d", len(tooltip.links))
	}

	tooltip.HideNow()
	if tooltip.IsVisible() {
		t.Fatalf("TooltipWindow expected hidden after HideNow")
	}

	// Test AboutWindow full render pipeline (SetDrawingEffect, HitTestTextRange, DrawHeart, copy checkmark)
	about := NewAboutWindow()
	if !about.Create(&dev, instance) {
		t.Fatalf("AboutWindow.Create failed")
	}
	defer about.Destroy()

	if !about.Show(0, clock, monitor, 96) {
		t.Fatalf("AboutWindow.Show failed")
	}
	if about.authorRect.Right <= about.authorRect.Left {
		t.Errorf("expected non-empty authorRect, got %+v", about.authorRect)
	}
	about.copied = true
	if !about.render() {
		t.Fatalf("AboutWindow.render (copied checkmark state) failed")
	}
	about.Hide()

	// Test CalendarOverlayWindow click-through render pipeline
	overlay := NewCalendarOverlayWindow()
	if !overlay.Create(&dev, instance) {
		t.Fatalf("CalendarOverlayWindow.Create failed")
	}
	defer overlay.Destroy()

	_, _, hTitle, hSub, cells := calendar.BuildMonthlyCalendarCells(calendar.CalendarSystemGregorian, 2026, 11)
	flyout := &calendar.ResolvedCalendarFlyout{
		FlyoutRect:   win32.RECT{Left: 1500, Top: 520, Right: 1908, Bottom: 1020},
		CalendarRect: win32.RECT{Left: 1510, Top: 620, Right: 1898, Bottom: 1010},
		MonitorRect:  win32.RECT{Left: 0, Top: 0, Right: 1920, Bottom: 1032},
		HeaderTitle:  hTitle,
		HeaderSub:    hSub,
		Year:         1405,
		Month:        9,
		DPI:          96,
		Cells:        cells,
	}
	if !overlay.Sync(flyout) {
		t.Fatalf("CalendarOverlayWindow.Sync failed")
	}
	overlay.Hide()

	// Test EventDetailWindow render pipeline (loading + loaded article blocks)
	evWin := NewEventDetailWindow()
	if !evWin.Create(&dev, instance) {
		t.Fatalf("EventDetailWindow.Create failed")
	}
	defer evWin.Destroy()

	evWin.anchor = clock
	evWin.monitor = monitor
	evWin.dpi = 96
	evWin.loading = false
	evWin.url = "https://www.time.ir/event/detail/97"
	evWin.detail = calendar.EventDetail{
		Title:     "سالروز عملیات مروارید",
		DateLabel: "۷ دی ۱۳۵۹",
		URL:       "https://www.time.ir/event/detail/97",
		Blocks: []calendar.EventBlock{
			{Kind: calendar.BlockHeading, Text: "پیش‌زمینه"},
			{Kind: calendar.BlockParagraph, Text: "متن آزمایشی جزئیات مناسبت برای بررسی رندرینگ کارت."},
			{Kind: calendar.BlockBullet, Text: "نکته اول فهرست"},
		},
	}
	if !evWin.render() {
		t.Fatalf("EventDetailWindow.render failed")
	}
	evWin.Hide()
}
