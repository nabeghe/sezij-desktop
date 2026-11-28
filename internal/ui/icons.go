package ui

import (
	"math"

	"sezji/internal/win32"
)

func drawIconButtonBg(context uintptr, rect win32.RECT, hovered bool, pillBrush, borderBrush uintptr, s float32) {
	if !hovered || pillBrush == 0 {
		return
	}
	rf := win32.D2D1RectF{
		Left:   float32(rect.Left),
		Top:    float32(rect.Top),
		Right:  float32(rect.Right),
		Bottom: float32(rect.Bottom),
	}
	rr := win32.D2D1RoundedRect{Rect: rf, RadiusX: 7.0 * s, RadiusY: 7.0 * s}
	win32.ID2D1DeviceContextFillRoundedRectangle(context, rr, pillBrush)
	if borderBrush != 0 {
		win32.ID2D1DeviceContextDrawRoundedRectangle(context, rr, borderBrush, 1.0)
	}
}

func drawCircleOutline(context uintptr, cx, cy, r float32, brush uintptr, stroke float32) {
	win32.ID2D1DeviceContextDrawRoundedRectangle(context, win32.D2D1RoundedRect{
		Rect:    win32.D2D1RectF{Left: cx - r, Top: cy - r, Right: cx + r, Bottom: cy + r},
		RadiusX: r,
		RadiusY: r,
	}, brush, stroke)
}

// DrawInfoIcon draws a crisp circular "i" icon centered inside rect.
func DrawInfoIcon(context uintptr, rect win32.RECT, brush uintptr, s float32) {
	cx := float32(rect.Left+rect.Right) * 0.5
	cy := float32(rect.Top+rect.Bottom) * 0.5
	r := 6.6 * s
	stroke := 1.35 * s
	if stroke < 1.1 {
		stroke = 1.1
	}
	drawCircleOutline(context, cx, cy, r, brush, stroke)
	// Dot of 'i'
	win32.ID2D1DeviceContextFillEllipse(context, win32.D2D1Ellipse{
		Point:   win32.D2D1Point2F{X: cx, Y: cy - 2.6*s},
		RadiusX: 0.95 * s,
		RadiusY: 0.95 * s,
	}, brush)
	// Stem of 'i'
	win32.ID2D1DeviceContextDrawLine(context,
		win32.D2D1Point2F{X: cx, Y: cy - 0.5*s},
		win32.D2D1Point2F{X: cx, Y: cy + 3.4*s},
		brush, stroke)
}

// DrawRefreshIcon draws a crisp circular refresh arrow centered inside rect.
func DrawRefreshIcon(context uintptr, rect win32.RECT, brush uintptr, s float32) {
	cx := float32(rect.Left+rect.Right) * 0.5
	cy := float32(rect.Top+rect.Bottom) * 0.5
	r := 6.0 * s
	stroke := 1.4 * s
	if stroke < 1.1 {
		stroke = 1.1
	}
	const steps = 14
	const startDeg = 35.0
	const endDeg = 315.0
	for i := 0; i < steps; i++ {
		a1 := (startDeg + (endDeg-startDeg)*float64(i)/steps) * math.Pi / 180.0
		a2 := (startDeg + (endDeg-startDeg)*float64(i+1)/steps) * math.Pi / 180.0
		p1 := win32.D2D1Point2F{X: cx + r*float32(math.Cos(a1)), Y: cy + r*float32(math.Sin(a1))}
		p2 := win32.D2D1Point2F{X: cx + r*float32(math.Cos(a2)), Y: cy + r*float32(math.Sin(a2))}
		win32.ID2D1DeviceContextDrawLine(context, p1, p2, brush, stroke)
	}
	tipRad := endDeg * math.Pi / 180.0
	tip := win32.D2D1Point2F{X: cx + r*float32(math.Cos(tipRad)), Y: cy + r*float32(math.Sin(tipRad))}
	win32.ID2D1DeviceContextDrawLine(context, tip, win32.D2D1Point2F{X: tip.X - 3.6*s, Y: tip.Y - 0.4*s}, brush, stroke)
	win32.ID2D1DeviceContextDrawLine(context, tip, win32.D2D1Point2F{X: tip.X - 0.3*s, Y: tip.Y - 3.6*s}, brush, stroke)
}

// DrawSettingsIcon draws a crisp gear icon centered inside rect.
func DrawSettingsIcon(context uintptr, rect win32.RECT, brush uintptr, s float32) {
	cx := float32(rect.Left+rect.Right) * 0.5
	cy := float32(rect.Top+rect.Bottom) * 0.5
	stroke := 1.35 * s
	if stroke < 1.1 {
		stroke = 1.1
	}
	drawCircleOutline(context, cx, cy, 2.4*s, brush, stroke)
	drawCircleOutline(context, cx, cy, 4.8*s, brush, stroke)
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		cosA := float32(math.Cos(ang))
		sinA := float32(math.Sin(ang))
		p1 := win32.D2D1Point2F{X: cx + 4.9*s*cosA, Y: cy + 4.9*s*sinA}
		p2 := win32.D2D1Point2F{X: cx + 6.8*s*cosA, Y: cy + 6.8*s*sinA}
		win32.ID2D1DeviceContextDrawLine(context, p1, p2, brush, 1.6*s)
	}
}
