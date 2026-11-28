package win32

import (
	"syscall"
	"unsafe"
)

var (
	modAdvapi32 = syscall.NewLazyDLL("advapi32.dll")

	procRegOpenKeyExW    = modAdvapi32.NewProc("RegOpenKeyExW")
	procRegCreateKeyExW  = modAdvapi32.NewProc("RegCreateKeyExW")
	procRegQueryValueExW = modAdvapi32.NewProc("RegQueryValueExW")
	procRegSetValueExW   = modAdvapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW  = modAdvapi32.NewProc("RegDeleteValueW")
	procRegDeleteKeyW    = modAdvapi32.NewProc("RegDeleteKeyW")
	procRegCloseKey      = modAdvapi32.NewProc("RegCloseKey")
)

const (
	HKEY_CURRENT_USER = uintptr(0x80000001)

	KEY_QUERY_VALUE = 0x0001
	KEY_SET_VALUE   = 0x0002

	REG_SZ    = 1
	REG_DWORD = 4

	ERROR_SUCCESS        = 0
	ERROR_FILE_NOT_FOUND = 2
)

func RegQueryHKCUString(subKey, valueName string) (string, bool) {
	var key uintptr
	r, _, _ := procRegOpenKeyExW.Call(HKEY_CURRENT_USER, uintptr(unsafe.Pointer(UTF16Ptr(subKey))), 0, KEY_QUERY_VALUE, uintptr(unsafe.Pointer(&key)))
	if r != ERROR_SUCCESS {
		return "", false
	}
	defer procRegCloseKey.Call(key)

	var buf [1024]uint16
	bytes := uint32(len(buf) * 2)
	var typ uint32
	r, _, _ = procRegQueryValueExW.Call(key, uintptr(unsafe.Pointer(UTF16Ptr(valueName))), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bytes)))
	if r != ERROR_SUCCESS || typ != REG_SZ {
		return "", false
	}
	return syscall.UTF16ToString(buf[:bytes/2]), true
}

func RegSetHKCUString(subKey, valueName, value string) bool {
	var key uintptr
	r, _, _ := procRegCreateKeyExW.Call(HKEY_CURRENT_USER, uintptr(unsafe.Pointer(UTF16Ptr(subKey))), 0, 0, 0, KEY_SET_VALUE, 0, uintptr(unsafe.Pointer(&key)), 0)
	if r != ERROR_SUCCESS {
		return false
	}
	defer procRegCloseKey.Call(key)

	u16, err := syscall.UTF16FromString(value)
	if err != nil {
		return false
	}
	r, _, _ = procRegSetValueExW.Call(key, uintptr(unsafe.Pointer(UTF16Ptr(valueName))), 0, REG_SZ, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)*2))
	return r == ERROR_SUCCESS
}

func RegQueryHKCUDword(subKey, valueName string) (uint32, bool) {
	var key uintptr
	r, _, _ := procRegOpenKeyExW.Call(HKEY_CURRENT_USER, uintptr(unsafe.Pointer(UTF16Ptr(subKey))), 0, KEY_QUERY_VALUE, uintptr(unsafe.Pointer(&key)))
	if r != ERROR_SUCCESS {
		return 0, false
	}
	defer procRegCloseKey.Call(key)

	var val uint32
	bytes := uint32(4)
	var typ uint32
	r, _, _ = procRegQueryValueExW.Call(key, uintptr(unsafe.Pointer(UTF16Ptr(valueName))), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&val)), uintptr(unsafe.Pointer(&bytes)))
	if r != ERROR_SUCCESS || typ != REG_DWORD || bytes != 4 {
		return 0, false
	}
	return val, true
}

func RegSetHKCUDword(subKey, valueName string, value uint32) bool {
	var key uintptr
	r, _, _ := procRegCreateKeyExW.Call(HKEY_CURRENT_USER, uintptr(unsafe.Pointer(UTF16Ptr(subKey))), 0, 0, 0, KEY_SET_VALUE, 0, uintptr(unsafe.Pointer(&key)), 0)
	if r != ERROR_SUCCESS {
		return false
	}
	defer procRegCloseKey.Call(key)

	r, _, _ = procRegSetValueExW.Call(key, uintptr(unsafe.Pointer(UTF16Ptr(valueName))), 0, REG_DWORD, uintptr(unsafe.Pointer(&value)), 4)
	return r == ERROR_SUCCESS
}

func RegDeleteHKCUValue(subKey, valueName string) bool {
	var key uintptr
	r, _, _ := procRegOpenKeyExW.Call(HKEY_CURRENT_USER, uintptr(unsafe.Pointer(UTF16Ptr(subKey))), 0, KEY_SET_VALUE, uintptr(unsafe.Pointer(&key)))
	if r != ERROR_SUCCESS {
		return true
	}
	defer procRegCloseKey.Call(key)

	r, _, _ = procRegDeleteValueW.Call(key, uintptr(unsafe.Pointer(UTF16Ptr(valueName))))
	return r == ERROR_SUCCESS || r == ERROR_FILE_NOT_FOUND
}

func RegDeleteHKCUKey(subKey string) bool {
	r, _, _ := procRegDeleteKeyW.Call(HKEY_CURRENT_USER, uintptr(unsafe.Pointer(UTF16Ptr(subKey))))
	return r == ERROR_SUCCESS || r == ERROR_FILE_NOT_FOUND
}
