package graphics

import "sezji/internal/win32"

func Color(r, g, b int, alpha float32) win32.D2D1ColorF {
	return win32.D2D1ColorF{
		R: float32(r) / 255.0,
		G: float32(g) / 255.0,
		B: float32(b) / 255.0,
		A: alpha,
	}
}

func ColorOpaque(r, g, b int) win32.D2D1ColorF {
	return Color(r, g, b, 1.0)
}

// CreateCardBrush creates the vertical gradient every card shares from the active theme.
func CreateCardBrush(context uintptr, bodyRect win32.D2D1RectF) uintptr {
	if context == 0 {
		return 0
	}
	th := CurrentTheme()
	stops := []win32.D2D1GradientStop{
		{Position: 0.0, Color: th.CardTop},
		{Position: 1.0, Color: th.CardBottom},
	}
	var stopCollection uintptr
	if win32.FAILED(win32.ID2D1DeviceContextCreateGradientStopCollection(
		context, stops, win32.D2D1_GAMMA_2_2, win32.D2D1_EXTEND_MODE_CLAMP, &stopCollection)) || stopCollection == 0 {
		return 0
	}
	defer win32.ComRelease(&stopCollection)

	props := win32.D2D1LinearGradientBrushProperties{
		StartPoint: win32.D2D1Point2F{X: bodyRect.Left, Y: bodyRect.Top},
		EndPoint:   win32.D2D1Point2F{X: bodyRect.Left, Y: bodyRect.Bottom},
	}
	var brush uintptr
	if win32.FAILED(win32.ID2D1DeviceContextCreateLinearGradientBrush(context, props, stopCollection, &brush)) {
		win32.ComRelease(&brush)
		return 0
	}
	return brush
}
