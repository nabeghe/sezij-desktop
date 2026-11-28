package win32

import (
	"syscall"
	"unsafe"
)

var (
	CLSID_WICImagingFactory        = GUID{0xCACAF262, 0x9370, 0x4615, [8]byte{0xA1, 0x3B, 0x9F, 0x55, 0x39, 0xDA, 0x4C, 0x0A}}
	IID_IWICImagingFactory         = GUID{0xEC5EC8A9, 0xC395, 0x4314, [8]byte{0x9C, 0x77, 0x54, 0xD7, 0xA9, 0x35, 0xFF, 0x70}}
	GUID_WICPixelFormat32bppPBGRA  = GUID{0x6FDDC324, 0x4E03, 0x4BFE, [8]byte{0xB1, 0x85, 0x3D, 0x77, 0x76, 0x8D, 0xC9, 0x10}}
)

const (
	WICDecodeMetadataCacheOnLoad = 1
	WICBitmapDitherTypeNone      = 0
	WICBitmapPaletteTypeCustom   = 0
)

// DecodeImageBytesToD2DBitmap decodes JPEG/PNG/WebP/BMP bytes in memory using
// Windows Imaging Component (WIC) and uploads the result to a Direct2D bitmap.
func DecodeImageBytesToD2DBitmap(d2dContext uintptr, data []byte) (bitmap uintptr, width, height uint32, ok bool) {
	if d2dContext == 0 || len(data) == 0 {
		return 0, 0, 0, false
	}
	var factory uintptr
	if FAILED(CoCreateInstance(&CLSID_WICImagingFactory, CLSCTX_INPROC_SERVER, &IID_IWICImagingFactory, &factory)) || factory == 0 {
		return 0, 0, 0, false
	}
	defer ComRelease(&factory)

	// IWICImagingFactory::CreateStream = slot 14
	var stream uintptr
	hr, _, _ := syscall.SyscallN(vtableFn(factory, 14), factory, uintptr(unsafe.Pointer(&stream)))
	if FAILED(int32(hr)) || stream == 0 {
		return 0, 0, 0, false
	}
	defer ComRelease(&stream)

	// IWICStream::InitializeFromMemory = slot 16
	hr, _, _ = syscall.SyscallN(vtableFn(stream, 16), stream, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	if FAILED(int32(hr)) {
		return 0, 0, 0, false
	}

	// IWICImagingFactory::CreateDecoderFromStream = slot 4
	var decoder uintptr
	hr, _, _ = syscall.SyscallN(vtableFn(factory, 4), factory, stream, 0, WICDecodeMetadataCacheOnLoad, uintptr(unsafe.Pointer(&decoder)))
	if FAILED(int32(hr)) || decoder == 0 {
		return 0, 0, 0, false
	}
	defer ComRelease(&decoder)

	// IWICBitmapDecoder::GetFrame = slot 13
	var frame uintptr
	hr, _, _ = syscall.SyscallN(vtableFn(decoder, 13), decoder, 0, uintptr(unsafe.Pointer(&frame)))
	if FAILED(int32(hr)) || frame == 0 {
		return 0, 0, 0, false
	}
	defer ComRelease(&frame)

	// IWICBitmapFrameDecode::GetSize = slot 3
	hr, _, _ = syscall.SyscallN(vtableFn(frame, 3), frame, uintptr(unsafe.Pointer(&width)), uintptr(unsafe.Pointer(&height)))
	if FAILED(int32(hr)) || width == 0 || height == 0 {
		return 0, 0, 0, false
	}

	// IWICImagingFactory::CreateFormatConverter = slot 10
	var converter uintptr
	hr, _, _ = syscall.SyscallN(vtableFn(factory, 10), factory, uintptr(unsafe.Pointer(&converter)))
	if FAILED(int32(hr)) || converter == 0 {
		return 0, 0, 0, false
	}
	defer ComRelease(&converter)

	// IWICFormatConverter::Initialize = slot 8
	hr, _, _ = syscall.SyscallN(
		vtableFn(converter, 8),
		converter,
		frame,
		uintptr(unsafe.Pointer(&GUID_WICPixelFormat32bppPBGRA)),
		WICBitmapDitherTypeNone,
		0,
		0, // double 0.0f alphaThresholdPercent
		WICBitmapPaletteTypeCustom,
	)
	if FAILED(int32(hr)) {
		return 0, 0, 0, false
	}

	if FAILED(ID2D1DeviceContextCreateBitmapFromWicBitmap(d2dContext, converter, &bitmap)) || bitmap == 0 {
		return 0, 0, 0, false
	}
	return bitmap, width, height, true
}

// CopyImageBytesToClipboard decodes JPEG/PNG/WebP bytes via WIC and copies
// them to the Windows clipboard as CF_DIB (32bpp bottom-up BGRA).
func CopyImageBytesToClipboard(hwnd uintptr, data []byte) bool {
	if hwnd == 0 || len(data) == 0 {
		return false
	}
	var factory uintptr
	if FAILED(CoCreateInstance(&CLSID_WICImagingFactory, CLSCTX_INPROC_SERVER, &IID_IWICImagingFactory, &factory)) || factory == 0 {
		return false
	}
	defer ComRelease(&factory)

	var stream uintptr
	hr, _, _ := syscall.SyscallN(vtableFn(factory, 14), factory, uintptr(unsafe.Pointer(&stream)))
	if FAILED(int32(hr)) || stream == 0 {
		return false
	}
	defer ComRelease(&stream)

	hr, _, _ = syscall.SyscallN(vtableFn(stream, 16), stream, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	if FAILED(int32(hr)) {
		return false
	}

	var decoder uintptr
	hr, _, _ = syscall.SyscallN(vtableFn(factory, 4), factory, stream, 0, WICDecodeMetadataCacheOnLoad, uintptr(unsafe.Pointer(&decoder)))
	if FAILED(int32(hr)) || decoder == 0 {
		return false
	}
	defer ComRelease(&decoder)

	var frame uintptr
	hr, _, _ = syscall.SyscallN(vtableFn(decoder, 13), decoder, 0, uintptr(unsafe.Pointer(&frame)))
	if FAILED(int32(hr)) || frame == 0 {
		return false
	}
	defer ComRelease(&frame)

	var width, height uint32
	hr, _, _ = syscall.SyscallN(vtableFn(frame, 3), frame, uintptr(unsafe.Pointer(&width)), uintptr(unsafe.Pointer(&height)))
	if FAILED(int32(hr)) || width == 0 || height == 0 || width > 16384 || height > 16384 {
		return false
	}

	var converter uintptr
	hr, _, _ = syscall.SyscallN(vtableFn(factory, 10), factory, uintptr(unsafe.Pointer(&converter)))
	if FAILED(int32(hr)) || converter == 0 {
		return false
	}
	defer ComRelease(&converter)

	hr, _, _ = syscall.SyscallN(
		vtableFn(converter, 8),
		converter,
		frame,
		uintptr(unsafe.Pointer(&GUID_WICPixelFormat32bppPBGRA)),
		WICBitmapDitherTypeNone,
		0, 0,
		WICBitmapPaletteTypeCustom,
	)
	if FAILED(int32(hr)) {
		return false
	}

	stride := width * 4
	imgSize := stride * height
	hdrSize := uint32(unsafe.Sizeof(BITMAPINFOHEADER{}))
	totalSize := uintptr(hdrSize + imgSize)

	mem := GlobalAlloc(GMEM_MOVEABLE, totalSize)
	if mem == 0 {
		return false
	}
	dst := GlobalLock(mem)
	if dst == 0 {
		GlobalFree(mem)
		return false
	}

	hdr := (*BITMAPINFOHEADER)(unsafe.Pointer(dst))
	*hdr = BITMAPINFOHEADER{
		BiSize:        hdrSize,
		BiWidth:       int32(width),
		BiHeight:      int32(height), // positive = bottom-up DIB
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: BI_RGB,
		BiSizeImage:   imgSize,
	}

	// CopyPixels (IWICBitmapSource slot 7) into temp top-down buffer, then flip vertically.
	topDown := make([]byte, imgSize)
	hr, _, _ = syscall.SyscallN(vtableFn(converter, 7), converter, 0, uintptr(stride), uintptr(imgSize), uintptr(unsafe.Pointer(&topDown[0])))
	if FAILED(int32(hr)) {
		GlobalUnlock(mem)
		GlobalFree(mem)
		return false
	}
	pixDst := unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(dst), uintptr(hdrSize))), imgSize)
	for y := uint32(0); y < height; y++ {
		srcRow := topDown[(height-1-y)*stride : (height-y)*stride]
		dstRow := pixDst[y*stride : (y+1)*stride]
		copy(dstRow, srcRow)
	}
	GlobalUnlock(mem)

	opened, _, _ := procOpenClipboard.Call(hwnd)
	if opened == 0 {
		GlobalFree(mem)
		return false
	}
	procEmptyClipboard.Call()
	set, _, _ := procSetClipboardData.Call(CF_DIB, mem)
	if set == 0 {
		GlobalFree(mem)
	}
	procCloseClipboard.Call()
	return set != 0
}
