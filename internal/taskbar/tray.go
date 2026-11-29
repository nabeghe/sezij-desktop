package taskbar

import (
	"syscall"
	"unsafe"

	"sezij/internal/win32"
)

type TrayIcon struct {
	data  win32.NOTIFYICONDATAW
	added bool
}

func (t *TrayIcon) Add(owner, icon uintptr, callbackMessage uint32, tooltip string) bool {
	if owner == 0 || icon == 0 {
		return false
	}
	if t.added {
		win32.ShellNotifyIcon(win32.NIM_DELETE, &t.data)
		t.added = false
	}

	t.data = win32.NOTIFYICONDATAW{
		CbSize:           uint32(unsafe.Sizeof(t.data)),
		HWnd:             owner,
		UID:              1,
		UFlags:           win32.NIF_MESSAGE | win32.NIF_ICON | win32.NIF_TIP | win32.NIF_SHOWTIP,
		UCallbackMessage: callbackMessage,
		HIcon:            icon,
	}
	if u16, err := syscall.UTF16FromString(tooltip); err == nil {
		maxCopy := len(t.data.SzTip) - 1
		if len(u16) > maxCopy {
			copy(t.data.SzTip[:maxCopy], u16[:maxCopy])
			t.data.SzTip[maxCopy] = 0
		} else {
			copy(t.data.SzTip[:], u16)
		}
	}

	if !win32.ShellNotifyIcon(win32.NIM_ADD, &t.data) {
		return false
	}
	t.added = true
	t.data.UVersion = win32.NOTIFYICON_VERSION_4
	win32.ShellNotifyIcon(win32.NIM_SETVERSION, &t.data)
	return true
}

func (t *TrayIcon) Remove() {
	if !t.added {
		return
	}
	win32.ShellNotifyIcon(win32.NIM_DELETE, &t.data)
	t.added = false
}

func (t *TrayIcon) IsAdded() bool {
	return t.added
}
