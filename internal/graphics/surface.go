package graphics

import "sezji/internal/win32"

// CompositionSurface owns a window's Direct2D device context, DXGI composition
// swap chain, DirectComposition visual, effect group, and HWND target.
type CompositionSurface struct {
	device        *Device
	context       uintptr
	swapChain     uintptr
	targetBitmap  uintptr
	visual        uintptr
	effectGroup   uintptr
	target        uintptr
	surfaceWidth  int
	surfaceHeight int
}

func (s *CompositionSurface) Initialize(device *Device) bool {
	if device == nil || device.D2DDevice() == 0 || device.DxgiDevice() == 0 ||
		device.D3DDevice() == 0 || device.CompositionDevice() == 0 {
		return false
	}
	s.device = device
	win32.ComRelease(&s.context)
	if win32.FAILED(win32.ID2D1DeviceCreateDeviceContext(device.D2DDevice(), win32.D2D1_DEVICE_CONTEXT_OPTIONS_NONE, &s.context)) || s.context == 0 {
		return false
	}
	win32.ID2D1DeviceContextSetTextAntialiasMode(s.context, win32.D2D1_TEXT_ANTIALIAS_MODE_GRAYSCALE)
	win32.ID2D1DeviceContextSetAntialiasMode(s.context, win32.D2D1_ANTIALIAS_MODE_PER_PRIMITIVE)
	win32.ID2D1DeviceContextSetUnitMode(s.context, win32.D2D1_UNIT_MODE_PIXELS)

	var adapter uintptr
	if win32.FAILED(win32.IDXGIDeviceGetAdapter(device.DxgiDevice(), &adapter)) || adapter == 0 {
		return false
	}
	defer win32.ComRelease(&adapter)

	var dxgiFactory uintptr
	if win32.FAILED(win32.IDXGIAdapterGetParent(adapter, &win32.IID_IDXGIFactory2, &dxgiFactory)) || dxgiFactory == 0 {
		return false
	}
	defer win32.ComRelease(&dxgiFactory)

	desc := win32.DXGISwapChainDesc1{
		Width:         1,
		Height:        1,
		Format:        win32.DXGI_FORMAT_B8G8R8A8_UNORM,
		Stereo:        0,
		SampleCount:   1,
		SampleQuality: 0,
		BufferUsage:   win32.DXGI_USAGE_RENDER_TARGET_OUTPUT,
		BufferCount:   2,
		Scaling:       win32.DXGI_SCALING_STRETCH,
		SwapEffect:    win32.DXGI_SWAP_EFFECT_FLIP_SEQUENTIAL,
		AlphaMode:     win32.DXGI_ALPHA_MODE_PREMULTIPLIED,
		Flags:         0,
	}
	if win32.FAILED(win32.IDXGIFactory2CreateSwapChainForComposition(dxgiFactory, device.D3DDevice(), &desc, &s.swapChain)) || s.swapChain == 0 {
		return false
	}
	if win32.FAILED(win32.IDCompositionDeviceCreateVisual(device.CompositionDevice(), &s.visual)) || s.visual == 0 {
		return false
	}
	if win32.FAILED(win32.IDCompositionDeviceCreateEffectGroup(device.CompositionDevice(), &s.effectGroup)) || s.effectGroup == 0 {
		return false
	}
	if win32.FAILED(win32.IDCompositionVisualSetContent(s.visual, s.swapChain)) {
		return false
	}
	return win32.SUCCEEDED(win32.IDCompositionVisualSetEffect(s.visual, s.effectGroup))
}

func (s *CompositionSurface) Shutdown() {
	s.UnbindWindow()
	win32.ComRelease(&s.target)
	win32.ComRelease(&s.effectGroup)
	win32.ComRelease(&s.visual)
	win32.ComRelease(&s.targetBitmap)
	win32.ComRelease(&s.context)
	win32.ComRelease(&s.swapChain)
	s.surfaceWidth = 0
	s.surfaceHeight = 0
	s.device = nil
}

func (s *CompositionSurface) BindWindow(hwnd uintptr) bool {
	if hwnd == 0 || s.device == nil || s.device.CompositionDevice() == 0 || s.visual == 0 {
		return false
	}
	win32.ComRelease(&s.target)
	if win32.FAILED(win32.IDCompositionDeviceCreateTargetForHwnd(s.device.CompositionDevice(), hwnd, true, &s.target)) || s.target == 0 {
		return false
	}
	if win32.FAILED(win32.IDCompositionTargetSetRoot(s.target, s.visual)) {
		return false
	}
	return win32.SUCCEEDED(win32.IDCompositionDeviceCommit(s.device.CompositionDevice()))
}

func (s *CompositionSurface) UnbindWindow() {
	win32.ComRelease(&s.target)
}

func (s *CompositionSurface) EnsureSurface(width, height int) bool {
	if s.context == 0 || s.swapChain == 0 || width <= 0 || height <= 0 {
		return false
	}
	if s.targetBitmap != 0 && width == s.surfaceWidth && height == s.surfaceHeight {
		return true
	}
	win32.ID2D1DeviceContextSetTarget(s.context, 0)
	win32.ComRelease(&s.targetBitmap)
	if win32.FAILED(win32.IDXGISwapChain1ResizeBuffers(s.swapChain, 0, uint32(width), uint32(height), win32.DXGI_FORMAT_UNKNOWN, 0)) {
		return false
	}
	var surface uintptr
	if win32.FAILED(win32.IDXGISwapChain1GetBuffer(s.swapChain, 0, &win32.IID_IDXGISurface, &surface)) || surface == 0 {
		return false
	}
	defer win32.ComRelease(&surface)

	props := win32.D2D1BitmapProperties1{
		PixelFormat: win32.D2D1PixelFormat{
			Format:    win32.DXGI_FORMAT_B8G8R8A8_UNORM,
			AlphaMode: win32.D2D1_ALPHA_MODE_PREMULTIPLIED,
		},
		DpiX:          96.0,
		DpiY:          96.0,
		BitmapOptions: win32.D2D1_BITMAP_OPTIONS_TARGET | win32.D2D1_BITMAP_OPTIONS_CANNOT_DRAW,
	}
	if win32.FAILED(win32.ID2D1DeviceContextCreateBitmapFromDxgiSurface(s.context, surface, &props, &s.targetBitmap)) || s.targetBitmap == 0 {
		return false
	}
	win32.ID2D1DeviceContextSetTarget(s.context, s.targetBitmap)
	s.surfaceWidth = width
	s.surfaceHeight = height
	return true
}

func (s *CompositionSurface) Context() uintptr { return s.context }
func (s *CompositionSurface) Visual() uintptr  { return s.visual }
func (s *CompositionSurface) Effects() uintptr { return s.effectGroup }

func (s *CompositionSurface) Present() bool {
	if s.swapChain == 0 || s.device == nil || s.device.CompositionDevice() == 0 {
		return false
	}
	if win32.FAILED(win32.IDXGISwapChain1Present(s.swapChain, 0, 0)) {
		return false
	}
	return win32.SUCCEEDED(win32.IDCompositionDeviceCommit(s.device.CompositionDevice()))
}
