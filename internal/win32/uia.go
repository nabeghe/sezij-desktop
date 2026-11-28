package win32

import (
	"syscall"
	"unsafe"
)

const (
	UIA_ControlTypePropertyId  = 30003
	UIA_AutomationIdPropertyId = 30011
	UIA_ClassNamePropertyId    = 30012
	UIA_ButtonControlTypeId    = 50000
	UIA_CalendarControlTypeId  = 50001
	UIA_TextControlTypeId      = 50020
	TreeScope_Descendants      = 4
)

func IUIAutomationElementFromHandle(uia, hwnd uintptr, elemOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(uia, 6), uia, hwnd, uintptr(unsafe.Pointer(elemOut)))
	return int32(r)
}

// CreatePropertyCondition(PROPERTYID propertyId, VARIANT value, IUIAutomationCondition** newCondition)
// On Windows x64, 24-byte VARIANT passed by value is passed via hidden pointer.
func IUIAutomationCreatePropertyCondition(uia uintptr, propertyID int32, value *VARIANT, condOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(uia, 23), uia, uintptr(int64(propertyID)), uintptr(unsafe.Pointer(value)), uintptr(unsafe.Pointer(condOut)))
	return int32(r)
}

func IUIAutomationElementFindFirst(elem uintptr, scope int32, cond uintptr, foundOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(elem, 5), elem, uintptr(scope), cond, uintptr(unsafe.Pointer(foundOut)))
	return int32(r)
}

func IUIAutomationElementFindAll(elem uintptr, scope int32, cond uintptr, arrayOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(elem, 6), elem, uintptr(scope), cond, uintptr(unsafe.Pointer(arrayOut)))
	return int32(r)
}

func IUIAutomationElementGetCurrentName(elem uintptr) (string, bool) {
	var bstr uintptr
	r, _, _ := syscall.SyscallN(vtableFn(elem, 23), elem, uintptr(unsafe.Pointer(&bstr)))
	if FAILED(int32(r)) {
		return "", false
	}
	defer SysFreeString(bstr)
	return BSTRToString(bstr), true
}

func IUIAutomationElementGetCurrentIsOffscreen(elem uintptr) (bool, bool) {
	var off int32
	r, _, _ := syscall.SyscallN(vtableFn(elem, 38), elem, uintptr(unsafe.Pointer(&off)))
	if FAILED(int32(r)) {
		return false, false
	}
	return off != 0, true
}

func IUIAutomationElementGetCurrentBoundingRectangle(elem uintptr, rect *RECT) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(elem, 43), elem, uintptr(unsafe.Pointer(rect)))
	return int32(r)
}

func IUIAutomationElementArrayGetLength(arr uintptr, length *int32) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(arr, 3), arr, uintptr(unsafe.Pointer(length)))
	return int32(r)
}

func IUIAutomationElementArrayGetElement(arr uintptr, index int32, elemOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(arr, 4), arr, uintptr(index), uintptr(unsafe.Pointer(elemOut)))
	return int32(r)
}
