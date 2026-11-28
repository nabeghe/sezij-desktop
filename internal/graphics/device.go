package graphics

import (
	"os"

	"sezji/internal/win32"
)

// Device owns the shared GPU and DirectWrite resources used by every card window:
// one D3D11 device, one Direct2D device, one DirectComposition device, and the
// embedded Vazirmatn font collection.
type Device struct {
	d3dDevice      uintptr
	dxgiDevice     uintptr
	d2dFactory     uintptr
	d2dDevice      uintptr
	compDevice     uintptr
	dwriteFactory  uintptr
	fontCollection uintptr
	tempFontPath   string
	familyName     string
}

func (d *Device) Initialize(instance uintptr, fontResourceID uint16) bool {
	return d.initGraphics3D() && d.initDirect2D() && d.initComposition() && d.initText(instance, fontResourceID)
}

func (d *Device) Shutdown() {
	win32.ComRelease(&d.fontCollection)
	win32.ComRelease(&d.dwriteFactory)
	d.familyName = ""
	if d.tempFontPath != "" {
		_ = os.Remove(d.tempFontPath)
		d.tempFontPath = ""
	}
	win32.ComRelease(&d.compDevice)
	win32.ComRelease(&d.d2dDevice)
	win32.ComRelease(&d.d2dFactory)
	win32.ComRelease(&d.dxgiDevice)
	win32.ComRelease(&d.d3dDevice)
}

func (d *Device) D3DDevice() uintptr         { return d.d3dDevice }
func (d *Device) DxgiDevice() uintptr        { return d.dxgiDevice }
func (d *Device) D2DFactory() uintptr        { return d.d2dFactory }
func (d *Device) D2DDevice() uintptr         { return d.d2dDevice }
func (d *Device) CompositionDevice() uintptr { return d.compDevice }
func (d *Device) TextFactory() uintptr       { return d.dwriteFactory }

func (d *Device) initGraphics3D() bool {
	var immediate uintptr
	hr := win32.D3D11CreateDevice(win32.D3D_DRIVER_TYPE_HARDWARE, &d.d3dDevice, &immediate)
	if win32.FAILED(hr) {
		win32.ComRelease(&immediate)
		win32.ComRelease(&d.d3dDevice)
		hr = win32.D3D11CreateDevice(win32.D3D_DRIVER_TYPE_WARP, &d.d3dDevice, &immediate)
	}
	win32.ComRelease(&immediate)
	if win32.FAILED(hr) || d.d3dDevice == 0 {
		return false
	}
	return win32.SUCCEEDED(win32.ComQueryInterface(d.d3dDevice, &win32.IID_IDXGIDevice, &d.dxgiDevice)) && d.dxgiDevice != 0
}

func (d *Device) initDirect2D() bool {
	if win32.FAILED(win32.D2D1CreateFactory(&d.d2dFactory)) || d.d2dFactory == 0 {
		return false
	}
	return win32.SUCCEEDED(win32.ID2D1Factory1CreateDevice(d.d2dFactory, d.dxgiDevice, &d.d2dDevice)) && d.d2dDevice != 0
}

func (d *Device) initComposition() bool {
	return win32.SUCCEEDED(win32.DCompositionCreateDevice(d.dxgiDevice, &d.compDevice)) && d.compDevice != 0
}

func (d *Device) initText(instance uintptr, fontResourceID uint16) bool {
	if win32.FAILED(win32.DWriteCreateFactory(&d.dwriteFactory)) || d.dwriteFactory == 0 {
		return false
	}

	data := win32.LoadRCDATA(instance, fontResourceID)
	if len(data) == 0 {
		return true
	}

	tmp, err := os.CreateTemp("", "seg*.tmp")
	if err != nil {
		return true
	}
	tmpPath := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmpPath)
		return true
	}
	d.tempFontPath = tmpPath

	var fontFile uintptr
	if win32.FAILED(win32.IDWriteFactory5CreateFontFileReference(d.dwriteFactory, d.tempFontPath, &fontFile)) || fontFile == 0 {
		return true
	}
	defer win32.ComRelease(&fontFile)

	var setBuilderBase uintptr
	if win32.FAILED(win32.IDWriteFactory5CreateFontSetBuilder(d.dwriteFactory, &setBuilderBase)) || setBuilderBase == 0 {
		return true
	}
	defer win32.ComRelease(&setBuilderBase)

	var setBuilder uintptr
	if win32.FAILED(win32.ComQueryInterface(setBuilderBase, &win32.IID_IDWriteFontSetBuilder1, &setBuilder)) || setBuilder == 0 {
		return true
	}
	defer win32.ComRelease(&setBuilder)

	if win32.FAILED(win32.IDWriteFontSetBuilder1AddFontFile(setBuilder, fontFile)) {
		var faceRef uintptr
		if win32.FAILED(win32.IDWriteFactory5CreateFontFaceReference(d.dwriteFactory, fontFile, 0, win32.DWRITE_FONT_SIMULATIONS_NONE, &faceRef)) ||
			faceRef == 0 {
			return true
		}
		hr := win32.IDWriteFontSetBuilder1AddFontFaceReference(setBuilder, faceRef)
		win32.ComRelease(&faceRef)
		if win32.FAILED(hr) {
			return true
		}
	}

	var fontSet uintptr
	if win32.FAILED(win32.IDWriteFontSetBuilder1CreateFontSet(setBuilder, &fontSet)) || fontSet == 0 {
		return true
	}
	defer win32.ComRelease(&fontSet)

	win32.IDWriteFactory5CreateFontCollectionFromFontSet(d.dwriteFactory, fontSet, &d.fontCollection)

	if d.fontCollection != 0 {
		var family uintptr
		if win32.SUCCEEDED(win32.IDWriteFontCollectionGetFontFamily(d.fontCollection, 0, &family)) && family != 0 {
			var names uintptr
			if win32.SUCCEEDED(win32.IDWriteFontFamilyGetFamilyNames(family, &names)) && names != 0 {
				if name, ok := win32.IDWriteLocalizedStringsGetString(names, 0); ok {
					d.familyName = name
				}
				win32.ComRelease(&names)
			}
			win32.ComRelease(&family)
		}
	}
	return true
}

func (d *Device) CreateTextFormat(size float32, alignment, direction, wrapping, paragraph uint32) uintptr {
	if d.dwriteFactory == 0 {
		return 0
	}
	var format uintptr
	hr := int32(-1)
	if d.fontCollection != 0 {
		family := d.familyName
		if family == "" {
			family = "Vazirmatn"
		}
		hr = win32.IDWriteFactory5CreateTextFormat(
			d.dwriteFactory, family, d.fontCollection,
			win32.DWRITE_FONT_WEIGHT_NORMAL, win32.DWRITE_FONT_STYLE_NORMAL, win32.DWRITE_FONT_STRETCH_NORMAL,
			size, "fa-IR", &format,
		)
	}
	if win32.FAILED(hr) || format == 0 {
		win32.ComRelease(&format)
		hr = win32.IDWriteFactory5CreateTextFormat(
			d.dwriteFactory, "Segoe UI", 0,
			win32.DWRITE_FONT_WEIGHT_NORMAL, win32.DWRITE_FONT_STYLE_NORMAL, win32.DWRITE_FONT_STRETCH_NORMAL,
			size, "fa-IR", &format,
		)
	}
	if win32.FAILED(hr) || format == 0 {
		win32.ComRelease(&format)
		return 0
	}
	win32.IDWriteTextFormatSetTextAlignment(format, alignment)
	win32.IDWriteTextFormatSetParagraphAlignment(format, paragraph)
	win32.IDWriteTextFormatSetReadingDirection(format, direction)
	win32.IDWriteTextFormatSetWordWrapping(format, wrapping)
	return format
}
