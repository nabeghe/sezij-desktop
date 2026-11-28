package win32

import (
	"syscall"
	"unsafe"
)

var (
	modGdiplus = syscall.NewLazyDLL("gdiplus.dll")

	procGdiplusStartup                  = modGdiplus.NewProc("GdiplusStartup")
	procGdiplusShutdown                 = modGdiplus.NewProc("GdiplusShutdown")
	procGdipCreateFromHDC               = modGdiplus.NewProc("GdipCreateFromHDC")
	procGdipDeleteGraphics              = modGdiplus.NewProc("GdipDeleteGraphics")
	procGdipSetSmoothingMode            = modGdiplus.NewProc("GdipSetSmoothingMode")
	procGdipSetPixelOffsetMode          = modGdiplus.NewProc("GdipSetPixelOffsetMode")
	procGdipSetTextRenderingHint        = modGdiplus.NewProc("GdipSetTextRenderingHint")
	procGdipSetCompositingMode          = modGdiplus.NewProc("GdipSetCompositingMode")
	procGdipCreatePath                  = modGdiplus.NewProc("GdipCreatePath")
	procGdipDeletePath                  = modGdiplus.NewProc("GdipDeletePath")
	procGdipAddPathArc                  = modGdiplus.NewProc("GdipAddPathArc")
	procGdipClosePathFigure             = modGdiplus.NewProc("GdipClosePathFigure")
	procGdipCreateLineBrush             = modGdiplus.NewProc("GdipCreateLineBrush")
	procGdipCreateSolidFill             = modGdiplus.NewProc("GdipCreateSolidFill")
	procGdipDeleteBrush                 = modGdiplus.NewProc("GdipDeleteBrush")
	procGdipFillPath                    = modGdiplus.NewProc("GdipFillPath")
	procGdipCreatePen1                  = modGdiplus.NewProc("GdipCreatePen1")
	procGdipDeletePen                   = modGdiplus.NewProc("GdipDeletePen")
	procGdipDrawPath                    = modGdiplus.NewProc("GdipDrawPath")
	procGdipCreateStringFormat          = modGdiplus.NewProc("GdipCreateStringFormat")
	procGdipDeleteStringFormat          = modGdiplus.NewProc("GdipDeleteStringFormat")
	procGdipSetStringFormatFlags        = modGdiplus.NewProc("GdipSetStringFormatFlags")
	procGdipSetStringFormatAlign        = modGdiplus.NewProc("GdipSetStringFormatAlign")
	procGdipSetStringFormatLineAlign    = modGdiplus.NewProc("GdipSetStringFormatLineAlign")
	procGdipMeasureString               = modGdiplus.NewProc("GdipMeasureString")
	procGdipDrawString                  = modGdiplus.NewProc("GdipDrawString")
	procGdipNewPrivateFontCollection    = modGdiplus.NewProc("GdipNewPrivateFontCollection")
	procGdipDeletePrivateFontCollection = modGdiplus.NewProc("GdipDeletePrivateFontCollection")
	procGdipPrivateAddMemoryFont        = modGdiplus.NewProc("GdipPrivateAddMemoryFont")
	procGdipGetFontCollectionFamilyCount = modGdiplus.NewProc("GdipGetFontCollectionFamilyCount")
	procGdipGetFontCollectionFamilyList = modGdiplus.NewProc("GdipGetFontCollectionFamilyList")
	procGdipGetFamilyName               = modGdiplus.NewProc("GdipGetFamilyName")
	procGdipCreateFontFamilyFromName    = modGdiplus.NewProc("GdipCreateFontFamilyFromName")
	procGdipDeleteFontFamily            = modGdiplus.NewProc("GdipDeleteFontFamily")
	procGdipCreateFont                  = modGdiplus.NewProc("GdipCreateFont")
	procGdipDeleteFont                  = modGdiplus.NewProc("GdipDeleteFont")
	procGdipCreateBitmapFromStream      = modGdiplus.NewProc("GdipCreateBitmapFromStream")
	procGdipDrawImageRect               = modGdiplus.NewProc("GdipDrawImageRect")
	procGdipDisposeImage                = modGdiplus.NewProc("GdipDisposeImage")
)

const (
	GdipOk = 0

	SmoothingModeAntiAlias      = 4
	PixelOffsetModeHalf         = 4
	TextRenderingHintAntiAlias  = 4
	CompositingModeSourceOver   = 0
	FillModeAlternate           = 0
	WrapModeTile                = 0
	UnitPixel                   = 2
	FontStyleRegular            = 0
	StringFormatFlagsDirectionRightToLeft = 0x00000001
	StringAlignmentNear         = 0
)

type GdiplusStartupInput struct {
	GdiplusVersion           uint32
	_                        uint32
	DebugEventCallback       uintptr
	SuppressBackgroundThread int32
	SuppressExternalCodecs   int32
}

type GdipPointF struct {
	X, Y float32
}

type GdipRectF struct {
	X, Y, Width, Height float32
}

func ARGB(a, r, g, b byte) uint32 {
	return (uint32(a) << 24) | (uint32(r) << 16) | (uint32(g) << 8) | uint32(b)
}

func GdiplusStartup(token *uintptr) int32 {
	in := GdiplusStartupInput{GdiplusVersion: 1}
	r, _, _ := procGdiplusStartup.Call(uintptr(unsafe.Pointer(token)), uintptr(unsafe.Pointer(&in)), 0)
	return int32(r)
}

func GdiplusShutdown(token uintptr) {
	if token != 0 {
		procGdiplusShutdown.Call(token)
	}
}

func GdipCreateFromHDC(hdc uintptr) uintptr {
	var g uintptr
	if r, _, _ := procGdipCreateFromHDC.Call(hdc, uintptr(unsafe.Pointer(&g))); r != GdipOk {
		return 0
	}
	return g
}

func GdipDeleteGraphics(g uintptr) {
	if g != 0 {
		procGdipDeleteGraphics.Call(g)
	}
}

func GdipSetSmoothingMode(g uintptr, mode int32) {
	procGdipSetSmoothingMode.Call(g, uintptr(mode))
}

func GdipSetPixelOffsetMode(g uintptr, mode int32) {
	procGdipSetPixelOffsetMode.Call(g, uintptr(mode))
}

func GdipSetTextRenderingHint(g uintptr, hint int32) {
	procGdipSetTextRenderingHint.Call(g, uintptr(hint))
}

func GdipSetCompositingMode(g uintptr, mode int32) {
	procGdipSetCompositingMode.Call(g, uintptr(mode))
}

func GdipCreatePath() uintptr {
	var p uintptr
	if r, _, _ := procGdipCreatePath.Call(FillModeAlternate, uintptr(unsafe.Pointer(&p))); r != GdipOk {
		return 0
	}
	return p
}

func GdipDeletePath(p uintptr) {
	if p != 0 {
		procGdipDeletePath.Call(p)
	}
}

func GdipAddPathArc(p uintptr, x, y, w, h, startAngle, sweepAngle float32) {
	procGdipAddPathArc.Call(p, Float32Arg(x), Float32Arg(y), Float32Arg(w), Float32Arg(h), Float32Arg(startAngle), Float32Arg(sweepAngle))
}

func GdipClosePathFigure(p uintptr) {
	procGdipClosePathFigure.Call(p)
}

func GdipCreateLineBrush(p1, p2 GdipPointF, c1, c2 uint32) uintptr {
	var b uintptr
	if r, _, _ := procGdipCreateLineBrush.Call(uintptr(unsafe.Pointer(&p1)), uintptr(unsafe.Pointer(&p2)), uintptr(c1), uintptr(c2), WrapModeTile, uintptr(unsafe.Pointer(&b))); r != GdipOk {
		return 0
	}
	return b
}

func GdipCreateSolidFill(color uint32) uintptr {
	var b uintptr
	if r, _, _ := procGdipCreateSolidFill.Call(uintptr(color), uintptr(unsafe.Pointer(&b))); r != GdipOk {
		return 0
	}
	return b
}

func GdipDeleteBrush(b uintptr) {
	if b != 0 {
		procGdipDeleteBrush.Call(b)
	}
}

func GdipFillPath(g, brush, path uintptr) {
	if g != 0 && brush != 0 && path != 0 {
		procGdipFillPath.Call(g, brush, path)
	}
}

func GdipCreatePen1(color uint32, width float32) uintptr {
	var pen uintptr
	if r, _, _ := procGdipCreatePen1.Call(uintptr(color), Float32Arg(width), UnitPixel, uintptr(unsafe.Pointer(&pen))); r != GdipOk {
		return 0
	}
	return pen
}

func GdipDeletePen(pen uintptr) {
	if pen != 0 {
		procGdipDeletePen.Call(pen)
	}
}

func GdipDrawPath(g, pen, path uintptr) {
	if g != 0 && pen != 0 && path != 0 {
		procGdipDrawPath.Call(g, pen, path)
	}
}

func GdipCreateStringFormat() uintptr {
	var sf uintptr
	if r, _, _ := procGdipCreateStringFormat.Call(0, 0, uintptr(unsafe.Pointer(&sf))); r != GdipOk {
		return 0
	}
	return sf
}

func GdipDeleteStringFormat(sf uintptr) {
	if sf != 0 {
		procGdipDeleteStringFormat.Call(sf)
	}
}

func GdipSetStringFormatFlags(sf uintptr, flags int32) {
	procGdipSetStringFormatFlags.Call(sf, uintptr(flags))
}

func GdipSetStringFormatAlign(sf uintptr, align int32) {
	procGdipSetStringFormatAlign.Call(sf, uintptr(align))
}

func GdipSetStringFormatLineAlign(sf uintptr, align int32) {
	procGdipSetStringFormatLineAlign.Call(sf, uintptr(align))
}

func GdipMeasureString(g uintptr, text string, font uintptr, layoutRect GdipRectF, format uintptr) GdipRectF {
	u16 := UTF16Slice(text)
	var out GdipRectF
	if len(u16) == 0 || g == 0 || font == 0 {
		return out
	}
	procGdipMeasureString.Call(g, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)), font, uintptr(unsafe.Pointer(&layoutRect)), format, uintptr(unsafe.Pointer(&out)), 0, 0)
	return out
}

func GdipDrawString(g uintptr, text string, font uintptr, layoutRect GdipRectF, format, brush uintptr) {
	u16 := UTF16Slice(text)
	if len(u16) == 0 || g == 0 || font == 0 || brush == 0 {
		return
	}
	procGdipDrawString.Call(g, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)), font, uintptr(unsafe.Pointer(&layoutRect)), format, brush)
}

func GdipNewPrivateFontCollection() uintptr {
	var fc uintptr
	if r, _, _ := procGdipNewPrivateFontCollection.Call(uintptr(unsafe.Pointer(&fc))); r != GdipOk {
		return 0
	}
	return fc
}

func GdipDeletePrivateFontCollection(fc *uintptr) {
	if fc != nil && *fc != 0 {
		procGdipDeletePrivateFontCollection.Call(uintptr(unsafe.Pointer(fc)))
		*fc = 0
	}
}

func GdipPrivateAddMemoryFont(fc uintptr, data []byte) bool {
	if fc == 0 || len(data) == 0 {
		return false
	}
	r, _, _ := procGdipPrivateAddMemoryFont.Call(fc, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	return r == GdipOk
}

func GdipGetFontCollectionFamilyCount(fc uintptr) int32 {
	var count int32
	if r, _, _ := procGdipGetFontCollectionFamilyCount.Call(fc, uintptr(unsafe.Pointer(&count))); r != GdipOk {
		return 0
	}
	return count
}

func GdipGetFirstFontFamily(fc uintptr) (uintptr, string) {
	var family uintptr
	var found int32
	if r, _, _ := procGdipGetFontCollectionFamilyList.Call(fc, 1, uintptr(unsafe.Pointer(&family)), uintptr(unsafe.Pointer(&found))); r != GdipOk || found == 0 || family == 0 {
		return 0, ""
	}
	var nameBuf [32]uint16
	if r, _, _ := procGdipGetFamilyName.Call(family, uintptr(unsafe.Pointer(&nameBuf[0])), 0); r != GdipOk {
		return family, ""
	}
	return family, syscall.UTF16ToString(nameBuf[:])
}

func GdipCreateFontFamilyFromName(name string, collection uintptr) uintptr {
	var fam uintptr
	if r, _, _ := procGdipCreateFontFamilyFromName.Call(uintptr(unsafe.Pointer(UTF16Ptr(name))), collection, uintptr(unsafe.Pointer(&fam))); r != GdipOk {
		return 0
	}
	return fam
}

func GdipDeleteFontFamily(fam uintptr) {
	if fam != 0 {
		procGdipDeleteFontFamily.Call(fam)
	}
}

func GdipCreateFont(family uintptr, emSize float32) uintptr {
	var font uintptr
	if r, _, _ := procGdipCreateFont.Call(family, Float32Arg(emSize), FontStyleRegular, UnitPixel, uintptr(unsafe.Pointer(&font))); r != GdipOk {
		return 0
	}
	return font
}

func GdipDeleteFont(font uintptr) {
	if font != 0 {
		procGdipDeleteFont.Call(font)
	}
}

func GdipCreateBitmapFromStream(stream uintptr) uintptr {
	var bmp uintptr
	if r, _, _ := procGdipCreateBitmapFromStream.Call(stream, uintptr(unsafe.Pointer(&bmp))); r != GdipOk {
		return 0
	}
	return bmp
}

func GdipDrawImageRect(g, img uintptr, x, y, w, h float32) {
	if g != 0 && img != 0 {
		procGdipDrawImageRect.Call(g, img, Float32Arg(x), Float32Arg(y), Float32Arg(w), Float32Arg(h))
	}
}

func GdipDisposeImage(img uintptr) {
	if img != 0 {
		procGdipDisposeImage.Call(img)
	}
}
