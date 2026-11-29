package win32

import (
	"syscall"
	"unsafe"
)

var (
	modWinHTTP = syscall.NewLazyDLL("winhttp.dll")

	procWinHttpOpen               = modWinHTTP.NewProc("WinHttpOpen")
	procWinHttpSetTimeouts        = modWinHTTP.NewProc("WinHttpSetTimeouts")
	procWinHttpConnect            = modWinHTTP.NewProc("WinHttpConnect")
	procWinHttpOpenRequest        = modWinHTTP.NewProc("WinHttpOpenRequest")
	procWinHttpSendRequest        = modWinHTTP.NewProc("WinHttpSendRequest")
	procWinHttpReceiveResponse    = modWinHTTP.NewProc("WinHttpReceiveResponse")
	procWinHttpQueryHeaders       = modWinHTTP.NewProc("WinHttpQueryHeaders")
	procWinHttpQueryDataAvailable = modWinHTTP.NewProc("WinHttpQueryDataAvailable")
	procWinHttpReadData           = modWinHTTP.NewProc("WinHttpReadData")
	procWinHttpCloseHandle        = modWinHTTP.NewProc("WinHttpCloseHandle")
)

const (
	WINHTTP_ACCESS_TYPE_DEFAULT_PROXY = 0
	INTERNET_DEFAULT_HTTPS_PORT       = 443
	WINHTTP_FLAG_SECURE               = 0x00800000
	WINHTTP_QUERY_STATUS_CODE         = 19
	WINHTTP_QUERY_FLAG_NUMBER         = 0x20000000
)

// WinHTTPGetHTTPS fetches a URL over HTTPS via WinHTTP (inheriting the Windows
// system proxy settings), matching the exact timeouts, headers, and 4 MiB body
// cap used by Sezij.
func WinHTTPGetHTTPS(host, path, userAgent, headers string, maxBytes int) ([]byte, bool) {
	session, _, _ := procWinHttpOpen.Call(
		uintptr(unsafe.Pointer(UTF16Ptr(userAgent))),
		WINHTTP_ACCESS_TYPE_DEFAULT_PROXY,
		0, 0, 0,
	)
	if session == 0 {
		return nil, false
	}
	defer procWinHttpCloseHandle.Call(session)

	procWinHttpSetTimeouts.Call(session, 4000, 4000, 6000, 10000)

	conn, _, _ := procWinHttpConnect.Call(
		session,
		uintptr(unsafe.Pointer(UTF16Ptr(host))),
		INTERNET_DEFAULT_HTTPS_PORT,
		0,
	)
	if conn == 0 {
		return nil, false
	}
	defer procWinHttpCloseHandle.Call(conn)

	req, _, _ := procWinHttpOpenRequest.Call(
		conn,
		uintptr(unsafe.Pointer(UTF16Ptr("GET"))),
		uintptr(unsafe.Pointer(UTF16Ptr(path))),
		0, 0, 0,
		WINHTTP_FLAG_SECURE,
	)
	if req == 0 {
		return nil, false
	}
	defer procWinHttpCloseHandle.Call(req)

	r, _, _ := procWinHttpSendRequest.Call(
		req,
		uintptr(unsafe.Pointer(UTF16Ptr(headers))),
		^uintptr(0),
		0, 0, 0, 0,
	)
	if r == 0 {
		return nil, false
	}
	r, _, _ = procWinHttpReceiveResponse.Call(req, 0)
	if r == 0 {
		return nil, false
	}

	var status uint32
	statusSize := uint32(unsafe.Sizeof(status))
	r, _, _ = procWinHttpQueryHeaders.Call(
		req,
		WINHTTP_QUERY_STATUS_CODE|WINHTTP_QUERY_FLAG_NUMBER,
		0,
		uintptr(unsafe.Pointer(&status)),
		uintptr(unsafe.Pointer(&statusSize)),
		0,
	)
	if r == 0 || status != 200 {
		return nil, false
	}

	var body []byte
	for {
		var avail uint32
		r, _, _ = procWinHttpQueryDataAvailable.Call(req, uintptr(unsafe.Pointer(&avail)))
		if r == 0 || avail == 0 {
			break
		}
		if len(body)+int(avail) > maxBytes {
			return nil, false
		}
		chunk := make([]byte, avail)
		var read uint32
		r, _, _ = procWinHttpReadData.Call(req, uintptr(unsafe.Pointer(&chunk[0])), uintptr(avail), uintptr(unsafe.Pointer(&read)))
		if r == 0 {
			return nil, false
		}
		body = append(body, chunk[:read]...)
		if read == 0 {
			break
		}
	}
	if len(body) == 0 {
		return nil, false
	}
	return body, true
}
