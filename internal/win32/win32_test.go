package win32

import (
	"testing"
	"unsafe"
)

func TestStructSizes(t *testing.T) {
	checks := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"NOTIFYICONDATAW", unsafe.Sizeof(NOTIFYICONDATAW{}), 976},
		{"WNDCLASSEXW", unsafe.Sizeof(WNDCLASSEXW{}), 80},
		{"DXGISwapChainDesc1", unsafe.Sizeof(DXGISwapChainDesc1{}), 48},
		{"D2D1BitmapProperties1", unsafe.Sizeof(D2D1BitmapProperties1{}), 32},
		{"D2D1GradientStop", unsafe.Sizeof(D2D1GradientStop{}), 20},
		{"D2D1LinearGradientBrushProperties", unsafe.Sizeof(D2D1LinearGradientBrushProperties{}), 16},
		{"DWriteTextMetrics", unsafe.Sizeof(DWriteTextMetrics{}), 36},
		{"DWriteLineMetrics", unsafe.Sizeof(DWriteLineMetrics{}), 24},
		{"DWriteHitTestMetrics", unsafe.Sizeof(DWriteHitTestMetrics{}), 36},
		{"VARIANT", unsafe.Sizeof(VARIANT{}), 24},
		{"RECT", unsafe.Sizeof(RECT{}), 16},
		{"POINT", unsafe.Sizeof(POINT{}), 8},
		{"MSG", unsafe.Sizeof(MSG{}), 48},
		{"MONITORINFO", unsafe.Sizeof(MONITORINFO{}), 40},
		{"TRACKMOUSEEVENT", unsafe.Sizeof(TRACKMOUSEEVENT{}), 24},
		{"MSLLHOOKSTRUCT", unsafe.Sizeof(MSLLHOOKSTRUCT{}), 32},
	}
	for _, tc := range checks {
		if tc.got != tc.want {
			t.Errorf("%s size = %d, want %d", tc.name, tc.got, tc.want)
		}
	}
}

func TestRegisterHotKey(t *testing.T) {
	if !RegisterHotKey(0, 99, MOD_CONTROL|MOD_ALT|MOD_SHIFT|MOD_NOREPEAT, 'Z') {
		t.Log("RegisterHotKey(Ctrl+Alt+Shift+Z) returned false (already registered or headless)")
		return
	}
	if !UnregisterHotKey(0, 99) {
		t.Fatal("UnregisterHotKey failed")
	}
}
