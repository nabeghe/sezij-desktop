package win32

import (
	"syscall"
	"unsafe"
)

var (
	modComdlg32          = syscall.NewLazyDLL("comdlg32.dll")
	procGetSaveFileNameW = modComdlg32.NewProc("GetSaveFileNameW")
)

const (
	OFN_OVERWRITEPROMPT = 0x00000002
	OFN_PATHMUSTEXIST   = 0x00000800
	OFN_NOCHANGEDIR     = 0x00000008
)

type OPENFILENAMEW struct {
	LStructSize       uint32
	_                 uint32
	HwndOwner         uintptr
	HInstance         uintptr
	LpstrFilter       *uint16
	LpstrCustomFilter *uint16
	NMaxCustFilter    uint32
	NFilterIndex      uint32
	LpstrFile         *uint16
	NMaxFile          uint32
	LpstrFileTitle    *uint16
	NMaxFileTitle     uint32
	LpstrInitialDir   *uint16
	LpstrTitle        *uint16
	Flags             uint32
	NFileOffset       uint16
	NFileExtension    uint16
	LpstrDefExt       *uint16
	LCustData         uintptr
	LpfnHook          uintptr
	LpTemplateName    *uint16
	PvReserved        uintptr
	DwReserved        uint32
	FlagsEx           uint32
}

// SaveFileDialog opens the native Windows Save File dialog and returns the
// selected path.
func SaveFileDialog(owner uintptr, defaultName, defExt string) (string, bool) {
	var fileBuf [1024]uint16
	if u16, err := syscall.UTF16FromString(defaultName); err == nil && len(u16) < len(fileBuf) {
		copy(fileBuf[:], u16)
	}
	// Double-null-terminated filter string: "Images (*.jpg;*.png)\0*.jpg;*.png\0All Files (*.*)\0*.*\0\0"
	filter := []uint16{'I', 'm', 'a', 'g', 'e', 's', ' ', '(', '*', '.', 'j', 'p', 'g', ';', '*', '.', 'p', 'n', 'g', ')', 0,
		'*', '.', 'j', 'p', 'g', ';', '*', '.', 'p', 'n', 'g', ';', '*', '.', 'w', 'e', 'b', 'p', 0,
		'A', 'l', 'l', ' ', 'F', 'i', 'l', 'e', 's', ' ', '(', '*', '.', '*', ')', 0, '*', '.', '*', 0, 0}

	ofn := OPENFILENAMEW{
		LStructSize: uint32(unsafe.Sizeof(OPENFILENAMEW{})),
		HwndOwner:   owner,
		LpstrFilter: &filter[0],
		LpstrFile:   &fileBuf[0],
		NMaxFile:    uint32(len(fileBuf)),
		LpstrDefExt: UTF16Ptr(defExt),
		Flags:       OFN_OVERWRITEPROMPT | OFN_PATHMUSTEXIST | OFN_NOCHANGEDIR,
	}
	r, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(fileBuf[:]), true
}
