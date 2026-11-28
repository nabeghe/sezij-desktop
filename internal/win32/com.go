package win32

import (
	"syscall"
	"unsafe"
)

var (
	modOle32    = syscall.NewLazyDLL("ole32.dll")
	modOleAut32 = syscall.NewLazyDLL("oleaut32.dll")

	procCoInitializeEx        = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize        = modOle32.NewProc("CoUninitialize")
	procCoCreateInstance      = modOle32.NewProc("CoCreateInstance")
	procCoTaskMemFree         = modOle32.NewProc("CoTaskMemFree")
	procCreateStreamOnHGlobal = modOle32.NewProc("CreateStreamOnHGlobal")

	procSysAllocString = modOleAut32.NewProc("SysAllocString")
	procSysFreeString  = modOleAut32.NewProc("SysFreeString")
	procVariantInit    = modOleAut32.NewProc("VariantInit")
	procVariantClear   = modOleAut32.NewProc("VariantClear")
)

const (
	COINIT_MULTITHREADED     = 0x0
	COINIT_APARTMENTTHREADED = 0x2

	CLSCTX_INPROC_SERVER = 0x1

	RPC_E_CHANGED_MODE = int32(-2147417850) // 0x80010106

	VT_I4   = 3
	VT_BSTR = 8
)

type GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type VARIANT struct {
	VT  uint16
	R1  uint16
	R2  uint16
	R3  uint16
	Val uintptr
	Pad uintptr
}

var (
	IID_IDXGIDevice = GUID{0x54EC77FA, 0x1377, 0x44E6, [8]byte{0x8C, 0x32, 0x88, 0xFD, 0x5F, 0x44, 0xC8, 0x4C}}
	IID_IDXGIFactory2 = GUID{0x50C83A1C, 0xE072, 0x4C48, [8]byte{0x87, 0xB0, 0x36, 0x30, 0xFA, 0x36, 0xA6, 0xD0}}
	IID_IDXGISurface = GUID{0xCAFCB56C, 0x6AC3, 0x4889, [8]byte{0xBF, 0x47, 0x9E, 0x23, 0xBB, 0xD2, 0x60, 0xEC}}
	IID_ID2D1Factory1 = GUID{0xBB12D362, 0xDAEE, 0x4B9A, [8]byte{0xAA, 0x1D, 0x14, 0xBA, 0x40, 0x1C, 0xFA, 0x1F}}
	IID_IDCompositionDevice = GUID{0xC37EA93A, 0xE7AA, 0x450D, [8]byte{0xB1, 0x6F, 0x97, 0x46, 0xCB, 0x04, 0x07, 0xF3}}
	IID_IDWriteFactory5 = GUID{0x958DB99A, 0xBE2A, 0x4F09, [8]byte{0xAF, 0x7D, 0x65, 0x18, 0x98, 0x03, 0xD1, 0xD3}}
	IID_IDWriteFontSetBuilder1 = GUID{0x3FF7715F, 0x3CDC, 0x4DC6, [8]byte{0x9B, 0x72, 0xEC, 0x56, 0x21, 0xDC, 0xCA, 0xFD}}
	CLSID_CUIAutomation = GUID{0xFF48DBA4, 0x60EF, 0x4201, [8]byte{0xAA, 0x87, 0x54, 0x10, 0x3E, 0xEF, 0x59, 0x4E}}
	IID_IUIAutomation = GUID{0x30CBE57D, 0xD9D0, 0x452A, [8]byte{0xAB, 0x13, 0x7A, 0xC5, 0xAC, 0x48, 0x25, 0xEE}}
	CLSID_ShellLink = GUID{0x00021401, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	IID_IShellLinkW = GUID{0x000214F9, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	IID_IPersistFile = GUID{0x0000010B, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	FOLDERID_LocalAppData = GUID{0xF1B32785, 0x6FBA, 0x4FCF, [8]byte{0x9D, 0x55, 0x7B, 0x8E, 0x7F, 0x15, 0x70, 0x91}}
	FOLDERID_StartMenu = GUID{0x625B53C3, 0xAB48, 0x4EC1, [8]byte{0xBA, 0x1F, 0xA1, 0xEF, 0x41, 0x46, 0xFC, 0x19}}
	FOLDERID_Desktop = GUID{0xB4BFCC3A, 0xDB2C, 0x424C, [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}}
)

func SUCCEEDED(hr int32) bool {
	return hr >= 0
}

func FAILED(hr int32) bool {
	return hr < 0
}

func CoInitializeEx(flags uint32) int32 {
	r, _, _ := procCoInitializeEx.Call(0, uintptr(flags))
	return int32(r)
}

func CoUninitialize() {
	procCoUninitialize.Call()
}

func CoCreateInstance(clsid *GUID, clsCtx uint32, iid *GUID, out *uintptr) int32 {
	r, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(clsid)),
		0,
		uintptr(clsCtx),
		uintptr(unsafe.Pointer(iid)),
		uintptr(unsafe.Pointer(out)),
	)
	return int32(r)
}

func CoTaskMemFree(ptr uintptr) {
	if ptr != 0 {
		procCoTaskMemFree.Call(ptr)
	}
}

func CreateStreamOnHGlobal(hGlobal uintptr, deleteOnRelease bool, out *uintptr) int32 {
	del := uintptr(0)
	if deleteOnRelease {
		del = 1
	}
	r, _, _ := procCreateStreamOnHGlobal.Call(hGlobal, del, uintptr(unsafe.Pointer(out)))
	return int32(r)
}

func SysAllocString(s string) uintptr {
	r, _, _ := procSysAllocString.Call(uintptr(unsafe.Pointer(UTF16Ptr(s))))
	return r
}

func SysFreeString(bstr uintptr) {
	if bstr != 0 {
		procSysFreeString.Call(bstr)
	}
}

func BSTRToString(bstr uintptr) string {
	if bstr == 0 {
		return ""
	}
	return utf16PtrToString(bstr)
}

func VariantInit(v *VARIANT) {
	procVariantInit.Call(uintptr(unsafe.Pointer(v)))
}

func VariantClear(v *VARIANT) {
	procVariantClear.Call(uintptr(unsafe.Pointer(v)))
}

// vtableFn returns the function pointer at slot index of a COM object's vtable.
func vtableFn(obj uintptr, slot uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	return *(*uintptr)(unsafe.Pointer(vtbl + slot*unsafe.Sizeof(uintptr(0))))
}

func ComRelease(obj *uintptr) {
	if obj == nil || *obj == 0 {
		return
	}
	p := *obj
	*obj = 0
	syscall.SyscallN(vtableFn(p, 2), p)
}

func ComQueryInterface(obj uintptr, iid *GUID, out *uintptr) int32 {
	if obj == 0 {
		return -2147467261 // E_POINTER
	}
	r, _, _ := syscall.SyscallN(vtableFn(obj, 0), obj, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(out)))
	return int32(r)
}
