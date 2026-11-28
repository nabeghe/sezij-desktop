package win32

import (
	"math"
	"syscall"
	"unsafe"
)

var (
	modD3D11  = syscall.NewLazyDLL("d3d11.dll")
	modD2D1   = syscall.NewLazyDLL("d2d1.dll")
	modDComp  = syscall.NewLazyDLL("dcomp.dll")
	modDWrite = syscall.NewLazyDLL("dwrite.dll")

	procD3D11CreateDevice        = modD3D11.NewProc("D3D11CreateDevice")
	procD2D1CreateFactory        = modD2D1.NewProc("D2D1CreateFactory")
	procDCompositionCreateDevice = modDComp.NewProc("DCompositionCreateDevice")
	procDWriteCreateFactory      = modDWrite.NewProc("DWriteCreateFactory")
)

const (
	D3D_DRIVER_TYPE_HARDWARE = 1
	D3D_DRIVER_TYPE_WARP     = 5

	D3D11_CREATE_DEVICE_BGRA_SUPPORT = 0x20
	D3D_FEATURE_LEVEL_11_0           = 0xB000
	D3D11_SDK_VERSION                = 7

	DXGI_FORMAT_UNKNOWN         = 0
	DXGI_FORMAT_B8G8R8A8_UNORM  = 87
	DXGI_USAGE_RENDER_TARGET_OUTPUT = 0x20
	DXGI_SCALING_STRETCH        = 0
	DXGI_SWAP_EFFECT_FLIP_SEQUENTIAL = 3
	DXGI_ALPHA_MODE_PREMULTIPLIED = 1

	D2D1_FACTORY_TYPE_SINGLE_THREADED = 0
	D2D1_DEVICE_CONTEXT_OPTIONS_NONE  = 0
	D2D1_ALPHA_MODE_PREMULTIPLIED     = 1
	D2D1_BITMAP_OPTIONS_TARGET        = 0x00000001
	D2D1_BITMAP_OPTIONS_CANNOT_DRAW   = 0x00000002
	D2D1_ANTIALIAS_MODE_PER_PRIMITIVE = 0
	D2D1_TEXT_ANTIALIAS_MODE_GRAYSCALE = 2
	D2D1_UNIT_MODE_PIXELS             = 1
	D2D1_GAMMA_2_2                    = 0
	D2D1_EXTEND_MODE_CLAMP            = 0
	D2D1_FIGURE_BEGIN_FILLED          = 0
	D2D1_FIGURE_END_CLOSED            = 1
	D2D1_DRAW_TEXT_OPTIONS_NONE       = 0

	DWRITE_FACTORY_TYPE_SHARED = 0
	DWRITE_FONT_WEIGHT_NORMAL  = 400
	DWRITE_FONT_STYLE_NORMAL   = 0
	DWRITE_FONT_STRETCH_NORMAL = 5
	DWRITE_FONT_SIMULATIONS_NONE = 0

	DWRITE_TEXT_ALIGNMENT_LEADING  = 0
	DWRITE_TEXT_ALIGNMENT_TRAILING = 1
	DWRITE_TEXT_ALIGNMENT_CENTER   = 2

	DWRITE_PARAGRAPH_ALIGNMENT_NEAR   = 0
	DWRITE_PARAGRAPH_ALIGNMENT_CENTER = 2

	DWRITE_READING_DIRECTION_LEFT_TO_RIGHT = 0
	DWRITE_READING_DIRECTION_RIGHT_TO_LEFT = 1

	DWRITE_WORD_WRAPPING_WRAP    = 0
	DWRITE_WORD_WRAPPING_NO_WRAP = 1

	DWRITE_LINE_SPACING_METHOD_PROPORTIONAL = 2
	DWRITE_MEASURING_MODE_NATURAL           = 0
)

type D2D1FactoryOptions struct {
	DebugLevel uint32
}

type D2D1ColorF struct {
	R, G, B, A float32
}

type D2D1Point2F struct {
	X, Y float32
}

type D2D1RectF struct {
	Left, Top, Right, Bottom float32
}

type D2D1RoundedRect struct {
	Rect    D2D1RectF
	RadiusX float32
	RadiusY float32
}

type D2D1Ellipse struct {
	Point   D2D1Point2F
	RadiusX float32
	RadiusY float32
}

type D2D1Matrix3x2F struct {
	M11, M12 float32
	M21, M22 float32
	M31, M32 float32
}

func Matrix3x2Identity() D2D1Matrix3x2F {
	return D2D1Matrix3x2F{M11: 1, M22: 1}
}

type D2D1PixelFormat struct {
	Format    uint32
	AlphaMode uint32
}

type D2D1BitmapProperties1 struct {
	PixelFormat   D2D1PixelFormat
	DpiX          float32
	DpiY          float32
	BitmapOptions uint32
	_             uint32
	ColorContext  uintptr
}

type D2D1GradientStop struct {
	Position float32
	Color    D2D1ColorF
}

type D2D1LinearGradientBrushProperties struct {
	StartPoint D2D1Point2F
	EndPoint   D2D1Point2F
}

type DXGISwapChainDesc1 struct {
	Width         uint32
	Height        uint32
	Format        uint32
	Stereo        int32
	SampleCount   uint32
	SampleQuality uint32
	BufferUsage   uint32
	BufferCount   uint32
	Scaling       uint32
	SwapEffect    uint32
	AlphaMode     uint32
	Flags         uint32
}

type DWriteTextMetrics struct {
	Left                             float32
	Top                              float32
	Width                            float32
	WidthIncludingTrailingWhitespace float32
	Height                           float32
	LayoutWidth                      float32
	LayoutHeight                     float32
	MaxBidiReorderingDepth           uint32
	LineCount                        uint32
}

type DWriteLineMetrics struct {
	Length                   uint32
	TrailingWhitespaceLength uint32
	NewlineLength            uint32
	Height                   float32
	Baseline                 float32
	IsTrimmed                int32
}

type DWriteHitTestMetrics struct {
	TextPosition uint32
	Length       uint32
	Left         float32
	Top          float32
	Width        float32
	Height       float32
	BidiLevel    uint32
	IsText       int32
	IsTrimmed    int32
}

func Float32Arg(v float32) uintptr {
	return uintptr(math.Float32bits(v))
}

func PackPoint2F(pt D2D1Point2F) uintptr {
	return uintptr(math.Float32bits(pt.X)) | (uintptr(math.Float32bits(pt.Y)) << 32)
}

func PackTextRange(start, length uint32) uintptr {
	return uintptr(start) | (uintptr(length) << 32)
}

// --- Creation entry points ---

func D3D11CreateDevice(driverType uint32, deviceOut, immediateOut *uintptr) int32 {
	level := uint32(D3D_FEATURE_LEVEL_11_0)
	r, _, _ := procD3D11CreateDevice.Call(
		0,
		uintptr(driverType),
		0,
		D3D11_CREATE_DEVICE_BGRA_SUPPORT,
		uintptr(unsafe.Pointer(&level)),
		1,
		D3D11_SDK_VERSION,
		uintptr(unsafe.Pointer(deviceOut)),
		0,
		uintptr(unsafe.Pointer(immediateOut)),
	)
	return int32(r)
}

func D2D1CreateFactory(factoryOut *uintptr) int32 {
	var opts D2D1FactoryOptions
	r, _, _ := procD2D1CreateFactory.Call(
		D2D1_FACTORY_TYPE_SINGLE_THREADED,
		uintptr(unsafe.Pointer(&IID_ID2D1Factory1)),
		uintptr(unsafe.Pointer(&opts)),
		uintptr(unsafe.Pointer(factoryOut)),
	)
	return int32(r)
}

func DCompositionCreateDevice(dxgiDevice uintptr, compDeviceOut *uintptr) int32 {
	r, _, _ := procDCompositionCreateDevice.Call(
		dxgiDevice,
		uintptr(unsafe.Pointer(&IID_IDCompositionDevice)),
		uintptr(unsafe.Pointer(compDeviceOut)),
	)
	return int32(r)
}

func DWriteCreateFactory(factoryOut *uintptr) int32 {
	r, _, _ := procDWriteCreateFactory.Call(
		DWRITE_FACTORY_TYPE_SHARED,
		uintptr(unsafe.Pointer(&IID_IDWriteFactory5)),
		uintptr(unsafe.Pointer(factoryOut)),
	)
	return int32(r)
}

// --- DXGI ---

func IDXGIDeviceGetAdapter(dev uintptr, adapterOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(dev, 7), dev, uintptr(unsafe.Pointer(adapterOut)))
	return int32(r)
}

func IDXGIAdapterGetParent(adapter uintptr, iid *GUID, parentOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(adapter, 6), adapter, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(parentOut)))
	return int32(r)
}

func IDXGIFactory2CreateSwapChainForComposition(factory, device uintptr, desc *DXGISwapChainDesc1, swapChainOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(factory, 24), factory, device, uintptr(unsafe.Pointer(desc)), 0, uintptr(unsafe.Pointer(swapChainOut)))
	return int32(r)
}

func IDXGISwapChain1Present(sc uintptr, syncInterval, flags uint32) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(sc, 8), sc, uintptr(syncInterval), uintptr(flags))
	return int32(r)
}

func IDXGISwapChain1GetBuffer(sc uintptr, buffer uint32, iid *GUID, surfaceOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(sc, 9), sc, uintptr(buffer), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(surfaceOut)))
	return int32(r)
}

func IDXGISwapChain1ResizeBuffers(sc uintptr, bufferCount, width, height, format, flags uint32) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(sc, 13), sc, uintptr(bufferCount), uintptr(width), uintptr(height), uintptr(format), uintptr(flags))
	return int32(r)
}

// --- Direct2D ---

func ID2D1Factory1CreatePathGeometry(factory uintptr, geoOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(factory, 10), factory, uintptr(unsafe.Pointer(geoOut)))
	return int32(r)
}

func ID2D1Factory1CreateDevice(factory, dxgiDevice uintptr, devOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(factory, 17), factory, dxgiDevice, uintptr(unsafe.Pointer(devOut)))
	return int32(r)
}

func ID2D1DeviceCreateDeviceContext(dev uintptr, options uint32, ctxOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(dev, 4), dev, uintptr(options), uintptr(unsafe.Pointer(ctxOut)))
	return int32(r)
}

func ID2D1PathGeometryOpen(geo uintptr, sinkOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(geo, 17), geo, uintptr(unsafe.Pointer(sinkOut)))
	return int32(r)
}

func ID2D1GeometrySinkBeginFigure(sink uintptr, start D2D1Point2F, figureBegin uint32) {
	syscall.SyscallN(vtableFn(sink, 5), sink, PackPoint2F(start), uintptr(figureBegin))
}

func ID2D1GeometrySinkEndFigure(sink uintptr, figureEnd uint32) {
	syscall.SyscallN(vtableFn(sink, 8), sink, uintptr(figureEnd))
}

func ID2D1GeometrySinkClose(sink uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(sink, 9), sink)
	return int32(r)
}

func ID2D1GeometrySinkAddLine(sink uintptr, pt D2D1Point2F) {
	syscall.SyscallN(vtableFn(sink, 10), sink, PackPoint2F(pt))
}

func ID2D1DeviceContextCreateSolidColorBrush(ctx uintptr, color D2D1ColorF, brushOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(ctx, 8), ctx, uintptr(unsafe.Pointer(&color)), 0, uintptr(unsafe.Pointer(brushOut)))
	return int32(r)
}

func ID2D1DeviceContextCreateGradientStopCollection(ctx uintptr, stops []D2D1GradientStop, gamma, extendMode uint32, out *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(ctx, 9), ctx, uintptr(unsafe.Pointer(&stops[0])), uintptr(len(stops)), uintptr(gamma), uintptr(extendMode), uintptr(unsafe.Pointer(out)))
	return int32(r)
}

func ID2D1DeviceContextCreateLinearGradientBrush(ctx uintptr, props D2D1LinearGradientBrushProperties, stops uintptr, out *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(ctx, 10), ctx, uintptr(unsafe.Pointer(&props)), 0, stops, uintptr(unsafe.Pointer(out)))
	return int32(r)
}

func ID2D1DeviceContextDrawLine(ctx uintptr, p0, p1 D2D1Point2F, brush uintptr, strokeWidth float32) {
	syscall.SyscallN(vtableFn(ctx, 15), ctx, PackPoint2F(p0), PackPoint2F(p1), brush, Float32Arg(strokeWidth), 0)
}

func ID2D1DeviceContextDrawRoundedRectangle(ctx uintptr, rr D2D1RoundedRect, brush uintptr, strokeWidth float32) {
	syscall.SyscallN(vtableFn(ctx, 18), ctx, uintptr(unsafe.Pointer(&rr)), brush, Float32Arg(strokeWidth), 0)
}

func ID2D1DeviceContextFillRoundedRectangle(ctx uintptr, rr D2D1RoundedRect, brush uintptr) {
	syscall.SyscallN(vtableFn(ctx, 19), ctx, uintptr(unsafe.Pointer(&rr)), brush)
}

func ID2D1DeviceContextFillEllipse(ctx uintptr, ellipse D2D1Ellipse, brush uintptr) {
	syscall.SyscallN(vtableFn(ctx, 21), ctx, uintptr(unsafe.Pointer(&ellipse)), brush)
}

func ID2D1DeviceContextFillGeometry(ctx, geo, brush uintptr) {
	syscall.SyscallN(vtableFn(ctx, 23), ctx, geo, brush, 0)
}

func ID2D1DeviceContextDrawText(ctx uintptr, text string, format uintptr, rect D2D1RectF, brush uintptr) {
	u16 := UTF16Slice(text)
	if len(u16) == 0 {
		return
	}
	syscall.SyscallN(vtableFn(ctx, 27), ctx, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)), format, uintptr(unsafe.Pointer(&rect)), brush, D2D1_DRAW_TEXT_OPTIONS_NONE, DWRITE_MEASURING_MODE_NATURAL)
}

func ID2D1DeviceContextDrawTextLayout(ctx uintptr, origin D2D1Point2F, layout, brush uintptr) {
	syscall.SyscallN(vtableFn(ctx, 28), ctx, PackPoint2F(origin), layout, brush, D2D1_DRAW_TEXT_OPTIONS_NONE)
}

func ID2D1DeviceContextSetTransform(ctx uintptr, m D2D1Matrix3x2F) {
	syscall.SyscallN(vtableFn(ctx, 30), ctx, uintptr(unsafe.Pointer(&m)))
}

func ID2D1DeviceContextSetAntialiasMode(ctx uintptr, mode uint32) {
	syscall.SyscallN(vtableFn(ctx, 32), ctx, uintptr(mode))
}

func ID2D1DeviceContextSetTextAntialiasMode(ctx uintptr, mode uint32) {
	syscall.SyscallN(vtableFn(ctx, 34), ctx, uintptr(mode))
}

func ID2D1DeviceContextClear(ctx uintptr, color D2D1ColorF) {
	syscall.SyscallN(vtableFn(ctx, 47), ctx, uintptr(unsafe.Pointer(&color)))
}

func ID2D1DeviceContextBeginDraw(ctx uintptr) {
	syscall.SyscallN(vtableFn(ctx, 48), ctx)
}

func ID2D1DeviceContextEndDraw(ctx uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(ctx, 49), ctx, 0, 0)
	return int32(r)
}

func ID2D1DeviceContextCreateBitmapFromDxgiSurface(ctx, surface uintptr, props *D2D1BitmapProperties1, bitmapOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(ctx, 62), ctx, surface, uintptr(unsafe.Pointer(props)), uintptr(unsafe.Pointer(bitmapOut)))
	return int32(r)
}

func ID2D1DeviceContextCreateBitmapFromWicBitmap(ctx, wicBitmapSource uintptr, bitmapOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(ctx, 58), ctx, wicBitmapSource, 0, uintptr(unsafe.Pointer(bitmapOut)))
	return int32(r)
}

func ID2D1DeviceContextDrawBitmap(ctx, bitmap uintptr, dstRect D2D1RectF, opacity float32) {
	// D2D1_BITMAP_INTERPOLATION_MODE_LINEAR = 1
	syscall.SyscallN(vtableFn(ctx, 26), ctx, bitmap, uintptr(unsafe.Pointer(&dstRect)), Float32Arg(opacity), 1, 0)
}

func ID2D1DeviceContextSetTarget(ctx, image uintptr) {
	syscall.SyscallN(vtableFn(ctx, 74), ctx, image)
}

func ID2D1DeviceContextSetUnitMode(ctx uintptr, unitMode uint32) {
	syscall.SyscallN(vtableFn(ctx, 80), ctx, uintptr(unitMode))
}

// --- DirectComposition ---

func IDCompositionDeviceCommit(dev uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(dev, 3), dev)
	return int32(r)
}

func IDCompositionDeviceCreateTargetForHwnd(dev, hwnd uintptr, topmost bool, targetOut *uintptr) int32 {
	tm := uintptr(0)
	if topmost {
		tm = 1
	}
	r, _, _ := syscall.SyscallN(vtableFn(dev, 6), dev, hwnd, tm, uintptr(unsafe.Pointer(targetOut)))
	return int32(r)
}

func IDCompositionDeviceCreateVisual(dev uintptr, visualOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(dev, 7), dev, uintptr(unsafe.Pointer(visualOut)))
	return int32(r)
}

func IDCompositionDeviceCreateEffectGroup(dev uintptr, effectOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(dev, 23), dev, uintptr(unsafe.Pointer(effectOut)))
	return int32(r)
}

func IDCompositionTargetSetRoot(target, visual uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(target, 3), target, visual)
	return int32(r)
}

// Note: MSVC reverses overloaded virtual methods in the vtable:
// SetOffsetY(IDCompositionAnimation*) is slot 5; SetOffsetY(float) is slot 6.
func IDCompositionVisualSetOffsetY(visual uintptr, offsetY float32) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(visual, 6), visual, Float32Arg(offsetY))
	return int32(r)
}

func IDCompositionVisualSetEffect(visual, effect uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(visual, 10), visual, effect)
	return int32(r)
}

func IDCompositionVisualSetContent(visual, content uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(visual, 15), visual, content)
	return int32(r)
}

// Note: MSVC reverses overloaded virtual methods:
// SetOpacity(IDCompositionAnimation*) is slot 3; SetOpacity(float) is slot 4.
func IDCompositionEffectGroupSetOpacity(effect uintptr, opacity float32) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(effect, 4), effect, Float32Arg(opacity))
	return int32(r)
}

// --- DirectWrite ---

func IDWriteFactory5CreateFontFileReference(factory uintptr, filePath string, fontFileOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(factory, 7), factory, uintptr(unsafe.Pointer(UTF16Ptr(filePath))), 0, uintptr(unsafe.Pointer(fontFileOut)))
	return int32(r)
}

func IDWriteFactory5CreateTextFormat(factory uintptr, familyName string, fontCollection uintptr, weight, style, stretch uint32, fontSize float32, localeName string, formatOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(
		vtableFn(factory, 15),
		factory,
		uintptr(unsafe.Pointer(UTF16Ptr(familyName))),
		fontCollection,
		uintptr(weight),
		uintptr(style),
		uintptr(stretch),
		Float32Arg(fontSize),
		uintptr(unsafe.Pointer(UTF16Ptr(localeName))),
		uintptr(unsafe.Pointer(formatOut)),
	)
	return int32(r)
}

func IDWriteFactory5CreateTextLayout(factory uintptr, text string, format uintptr, maxWidth, maxHeight float32, layoutOut *uintptr) int32 {
	u16 := UTF16Slice(text)
	var ptr uintptr
	if len(u16) > 0 {
		ptr = uintptr(unsafe.Pointer(&u16[0]))
	} else {
		var zero uint16
		ptr = uintptr(unsafe.Pointer(&zero))
	}
	r, _, _ := syscall.SyscallN(
		vtableFn(factory, 18),
		factory,
		ptr,
		uintptr(len(u16)),
		format,
		Float32Arg(maxWidth),
		Float32Arg(maxHeight),
		uintptr(unsafe.Pointer(layoutOut)),
	)
	return int32(r)
}

// Slot 33 is CreateFontFaceReference(IDWriteFontFile*, UINT32, DWRITE_FONT_SIMULATIONS, IDWriteFontFaceReference**)
func IDWriteFactory5CreateFontFaceReference(factory, fontFile uintptr, faceIndex, simulations uint32, refOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(factory, 33), factory, fontFile, uintptr(faceIndex), uintptr(simulations), uintptr(unsafe.Pointer(refOut)))
	return int32(r)
}

// Slot 36 is IDWriteFactory3::CreateFontSetBuilder(IDWriteFontSetBuilder**)
func IDWriteFactory5CreateFontSetBuilder(factory uintptr, builderOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(factory, 36), factory, uintptr(unsafe.Pointer(builderOut)))
	return int32(r)
}

func IDWriteFactory5CreateFontCollectionFromFontSet(factory, fontSet uintptr, collectionOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(factory, 37), factory, fontSet, uintptr(unsafe.Pointer(collectionOut)))
	return int32(r)
}

// Slot 4 is AddFontFaceReference(IDWriteFontFaceReference*)
func IDWriteFontSetBuilder1AddFontFaceReference(builder, ref uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(builder, 4), builder, ref)
	return int32(r)
}

func IDWriteFontSetBuilder1CreateFontSet(builder uintptr, fontSetOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(builder, 6), builder, uintptr(unsafe.Pointer(fontSetOut)))
	return int32(r)
}

func IDWriteFontSetBuilder1AddFontFile(builder, fontFile uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(builder, 7), builder, fontFile)
	return int32(r)
}

func IDWriteFontCollectionGetFontFamily(collection uintptr, index uint32, familyOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(collection, 4), collection, uintptr(index), uintptr(unsafe.Pointer(familyOut)))
	return int32(r)
}

func IDWriteFontFamilyGetFamilyNames(family uintptr, namesOut *uintptr) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(family, 6), family, uintptr(unsafe.Pointer(namesOut)))
	return int32(r)
}

func IDWriteLocalizedStringsGetString(names uintptr, index uint32) (string, bool) {
	var buf [128]uint16
	r, _, _ := syscall.SyscallN(vtableFn(names, 8), names, uintptr(index), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if FAILED(int32(r)) {
		return "", false
	}
	return syscall.UTF16ToString(buf[:]), true
}

func IDWriteTextFormatSetTextAlignment(format uintptr, alignment uint32) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(format, 3), format, uintptr(alignment))
	return int32(r)
}

func IDWriteTextFormatSetParagraphAlignment(format uintptr, alignment uint32) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(format, 4), format, uintptr(alignment))
	return int32(r)
}

func IDWriteTextFormatSetWordWrapping(format uintptr, wrapping uint32) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(format, 5), format, uintptr(wrapping))
	return int32(r)
}

func IDWriteTextFormatSetReadingDirection(format uintptr, dir uint32) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(format, 6), format, uintptr(dir))
	return int32(r)
}

func IDWriteTextFormatSetLineSpacing(format uintptr, method uint32, lineSpacing, baseline float32) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(format, 10), format, uintptr(method), Float32Arg(lineSpacing), Float32Arg(baseline))
	return int32(r)
}

func IDWriteTextLayoutSetDrawingEffect(layout, effect uintptr, start, length uint32) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(layout, 38), layout, effect, PackTextRange(start, length))
	return int32(r)
}

func IDWriteTextLayoutGetLineMetrics(layout uintptr, metrics []DWriteLineMetrics, actualCount *uint32) int32 {
	var ptr uintptr
	if len(metrics) > 0 {
		ptr = uintptr(unsafe.Pointer(&metrics[0]))
	}
	r, _, _ := syscall.SyscallN(vtableFn(layout, 59), layout, ptr, uintptr(len(metrics)), uintptr(unsafe.Pointer(actualCount)))
	return int32(r)
}

func IDWriteTextLayoutGetMetrics(layout uintptr, metrics *DWriteTextMetrics) int32 {
	r, _, _ := syscall.SyscallN(vtableFn(layout, 60), layout, uintptr(unsafe.Pointer(metrics)))
	return int32(r)
}

func IDWriteTextLayoutHitTestTextRange(layout uintptr, textPos, textLen uint32, originX, originY float32, metrics *DWriteHitTestMetrics, maxMetrics uint32, actual *uint32) int32 {
	r, _, _ := syscall.SyscallN(
		vtableFn(layout, 66),
		layout,
		uintptr(textPos),
		uintptr(textLen),
		Float32Arg(originX),
		Float32Arg(originY),
		uintptr(unsafe.Pointer(metrics)),
		uintptr(maxMetrics),
		uintptr(unsafe.Pointer(actual)),
	)
	return int32(r)
}
