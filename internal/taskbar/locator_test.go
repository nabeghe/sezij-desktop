package taskbar

import (
	"runtime"
	"testing"
	"time"

	"sezij/internal/win32"
)

func TestLocatorStartStopAndUIA(t *testing.T) {
	loc := NewLocator()
	loc.Start()
	defer loc.Stop()

	// Wait long enough for pass 1 (geometric) and pass 2 (UI Automation) to run.
	time.Sleep(1200 * time.Millisecond)

	placements := loc.Placements()
	t.Logf("found %d taskbar clock placement(s): %+v", len(placements), placements)
	for _, p := range placements {
		if !p.Valid {
			t.Errorf("placement marked invalid: %+v", p)
		}
		if p.Clock.Right <= p.Clock.Left || p.Clock.Bottom <= p.Clock.Top {
			t.Errorf("invalid clock rect: %+v", p.Clock)
		}
	}
}

func TestUIACOMCalls(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	comHr := win32.CoInitializeEx(win32.COINIT_MULTITHREADED)
	if win32.FAILED(comHr) && comHr != win32.RPC_E_CHANGED_MODE {
		t.Fatalf("CoInitializeEx failed: 0x%x", uint32(comHr))
	}
	if win32.SUCCEEDED(comHr) {
		defer win32.CoUninitialize()
	}

	var uia uintptr
	if hr := win32.CoCreateInstance(&win32.CLSID_CUIAutomation, win32.CLSCTX_INPROC_SERVER, &win32.IID_IUIAutomation, &uia); win32.FAILED(hr) || uia == 0 {
		t.Fatalf("CoCreateInstance(CUIAutomation) failed: 0x%x", uint32(hr))
	}
	defer win32.ComRelease(&uia)

	var propVal win32.VARIANT
	win32.VariantInit(&propVal)
	propVal.VT = win32.VT_BSTR
	propVal.Val = win32.SysAllocString(clockAutomationClass)
	if propVal.Val == 0 {
		t.Fatalf("SysAllocString failed")
	}
	var cond uintptr
	hr := win32.IUIAutomationCreatePropertyCondition(uia, win32.UIA_ClassNamePropertyId, &propVal, &cond)
	win32.VariantClear(&propVal)
	if win32.FAILED(hr) || cond == 0 {
		t.Fatalf("IUIAutomation::CreatePropertyCondition failed: 0x%x", uint32(hr))
	}
	defer win32.ComRelease(&cond)
}

