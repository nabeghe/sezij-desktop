package graphics

import (
	"math"

	"sezij/internal/win32"
)

type MotionPhase uint8

const (
	PhaseHidden MotionPhase = iota
	PhaseShowing
	PhaseShown
	PhaseHiding
)

// CardMotion drives the shared cubic ease-out fade/slide entrance and exit for
// the popover and About cards.
type CardMotion struct {
	device         uintptr
	visual         uintptr
	effects        uintptr
	phase          MotionPhase
	startTick      uint64
	hideStartAlpha int
	slideDistance  int
	direction      int
	showDurationMs float64
	hideDurationMs float64
	alpha          int
}

func NewCardMotion() CardMotion {
	return CardMotion{
		hideStartAlpha: 255,
		slideDistance:  6,
		direction:      1,
		showDurationMs: 125.0,
		hideDurationMs: 85.0,
	}
}

func (m *CardMotion) Attach(device, visual, effects uintptr) {
	m.device = device
	m.visual = visual
	m.effects = effects
}

func (m *CardMotion) BeginShow(slideDistance, direction int, durationMs float64) {
	m.phase = PhaseShowing
	m.startTick = win32.GetTickCount64()
	m.slideDistance = slideDistance
	m.direction = direction
	m.showDurationMs = durationMs
	m.alpha = 0
	m.ApplyFrame(0, m.slideDistance)
}

func (m *CardMotion) BeginHide(startAlpha, slideDistance, direction int, durationMs float64) {
	m.hideStartAlpha = startAlpha
	m.slideDistance = slideDistance
	m.direction = direction
	m.hideDurationMs = durationMs
	m.phase = PhaseHiding
	m.startTick = win32.GetTickCount64()
}

func (m *CardMotion) HideNow() {
	m.phase = PhaseHidden
	m.ApplyFrame(0, 0)
}

func (m *CardMotion) IsVisible() bool   { return m.phase != PhaseHidden }
func (m *CardMotion) IsAnimating() bool { return m.phase == PhaseShowing || m.phase == PhaseHiding }
func (m *CardMotion) Phase() MotionPhase { return m.phase }
func (m *CardMotion) Alpha() int        { return m.alpha }

func (m *CardMotion) ApplyFrame(alpha, offset int) {
	if m.effects == 0 || m.visual == 0 || m.device == 0 {
		return
	}
	clamped := alpha
	if clamped < 0 {
		clamped = 0
	} else if clamped > 255 {
		clamped = 255
	}
	win32.IDCompositionEffectGroupSetOpacity(m.effects, float32(clamped)/255.0)
	win32.IDCompositionVisualSetOffsetY(m.visual, float32(m.direction*offset))
	win32.IDCompositionDeviceCommit(m.device)
	m.alpha = clamped
}

func (m *CardMotion) Tick() bool {
	if m.phase != PhaseShowing && m.phase != PhaseHiding {
		return false
	}
	duration := m.hideDurationMs
	if m.phase == PhaseShowing {
		duration = m.showDurationMs
	}
	elapsed := float64(win32.GetTickCount64() - m.startTick)
	t := elapsed / duration
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	eased := 1.0 - math.Pow(1.0-t, 3.0)

	var alpha, offset int
	if m.phase == PhaseShowing {
		alpha = int(math.Round(255.0 * eased))
		offset = int(math.Round((1.0 - eased) * float64(m.slideDistance)))
	} else {
		alpha = int(math.Round(float64(m.hideStartAlpha) * (1.0 - eased)))
		offset = int(math.Round(eased * float64(m.slideDistance) * 0.6))
	}

	finished := t >= 1.0
	m.ApplyFrame(alpha, offset)
	if finished {
		if m.phase == PhaseShowing {
			m.phase = PhaseShown
			m.alpha = 255
		} else {
			m.phase = PhaseHidden
		}
	}
	return finished
}
