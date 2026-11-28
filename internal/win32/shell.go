package win32

import (
	"syscall"
	"unsafe"
)

var (
	modShell32 = syscall.NewLazyDLL("shell32.dll")

	procShell_NotifyIconW    = modShell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW        = modShell32.NewProc("ShellExecuteW")
	procSHGetKnownFolderPath = modShell32.NewProc("SHGetKnownFolderPath")
)

const (
	NIM_ADD        = 0x00000000
	NIM_DELETE     = 0x00000002
	NIM_SETVERSION = 0x00000004

	NIF_MESSAGE = 0x00000001
	NIF_ICON    = 0x00000002
	NIF_TIP     = 0x00000004
	NIF_SHOWTIP = 0x00000080

	NOTIFYICON_VERSION_4 = 4

	NIN_SELECT    = 0x0400
	NIN_KEYSELECT = 0x0401

	KF_FLAG_DEFAULT = 0
)

type NOTIFYICONDATAW struct {
	CbSize           uint32
	_                uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	_                uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         GUID
	HBalloonIcon     uintptr
}

func ShellNotifyIcon(message uint32, data *NOTIFYICONDATAW) bool {
	r, _, _ := procShell_NotifyIconW.Call(uintptr(message), uintptr(unsafe.Pointer(data)))
	return r != 0
}

func ShellExecuteOpen(target, params string, showCmd int32) bool {
	var paramPtr uintptr
	if params != "" {
		paramPtr = uintptr(unsafe.Pointer(UTF16Ptr(params)))
	}
	r, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(UTF16Ptr("open"))),
		uintptr(unsafe.Pointer(UTF16Ptr(target))),
		paramPtr,
		0,
		uintptr(showCmd),
	)
	return r > 32
}

func KnownFolderPath(id *GUID) string {
	var pathPtr uintptr
	r, _, _ := procSHGetKnownFolderPath.Call(
		uintptr(unsafe.Pointer(id)),
		KF_FLAG_DEFAULT,
		0,
		uintptr(unsafe.Pointer(&pathPtr)),
	)
	if FAILED(int32(r)) || pathPtr == 0 {
		return ""
	}
	defer CoTaskMemFree(pathPtr)
	return utf16PtrToString(pathPtr)
}

func utf16PtrToString(ptr uintptr) string {
	if ptr == 0 {
		return ""
	}
	p := (*uint16)(unsafe.Pointer(ptr))
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), uintptr(n)*2)) != 0 {
		n++
		if n > 32768 {
			break
		}
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

func CreateShellShortcut(shortcutPath, target, workDir, description string) bool {
	var link uintptr
	if FAILED(CoCreateInstance(&CLSID_ShellLink, CLSCTX_INPROC_SERVER, &IID_IShellLinkW, &link)) || link == 0 {
		return false
	}
	defer ComRelease(&link)

	// IShellLinkW: SetPath=20, SetWorkingDirectory=9, SetDescription=7, SetIconLocation=17
	syscall.SyscallN(vtableFn(link, 20), link, uintptr(unsafe.Pointer(UTF16Ptr(target))))
	syscall.SyscallN(vtableFn(link, 9), link, uintptr(unsafe.Pointer(UTF16Ptr(workDir))))
	syscall.SyscallN(vtableFn(link, 7), link, uintptr(unsafe.Pointer(UTF16Ptr(description))))
	syscall.SyscallN(vtableFn(link, 17), link, uintptr(unsafe.Pointer(UTF16Ptr(target))), 0)

	var persist uintptr
	if FAILED(ComQueryInterface(link, &IID_IPersistFile, &persist)) || persist == 0 {
		return false
	}
	defer ComRelease(&persist)

	// IPersistFile::Save = slot 6
	hr, _, _ := syscall.SyscallN(vtableFn(persist, 6), persist, uintptr(unsafe.Pointer(UTF16Ptr(shortcutPath))), 1)
	return SUCCEEDED(int32(hr))
}
