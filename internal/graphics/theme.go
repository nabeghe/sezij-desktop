package graphics

import (
	"strconv"
	"strings"
	"sync"

	"sezij/internal/win32"
)

// Theme defines all semantic colors used across Sezij's Direct2D UI cards.
type Theme struct {
	Name       string
	CardTop    win32.D2D1ColorF
	CardBottom win32.D2D1ColorF
	Border     win32.D2D1ColorF
	Separator  win32.D2D1ColorF
	Text       win32.D2D1ColorF
	BodyText   win32.D2D1ColorF
	Muted      win32.D2D1ColorF
	SubText    win32.D2D1ColorF
	DayNumber  win32.D2D1ColorF
	Accent     win32.D2D1ColorF
	AccentText win32.D2D1ColorF
	Holiday    win32.D2D1ColorF
	Success    win32.D2D1ColorF
	PillBg     win32.D2D1ColorF
	PillBorder win32.D2D1ColorF
}

type ThemePreset struct {
	ID    string
	Label string
	Theme Theme
}

var BuiltinThemes = []ThemePreset{
	{
		ID:    "cream",
		Label: "Warm Cream (کرمی گرم)",
		Theme: Theme{
			Name:       "cream",
			CardTop:    ColorOpaque(255, 253, 248),
			CardBottom: ColorOpaque(246, 240, 229),
			Border:     ColorOpaque(221, 211, 196),
			Separator:  ColorOpaque(231, 223, 211),
			Text:       ColorOpaque(37, 33, 28),
			BodyText:   ColorOpaque(63, 57, 49),
			Muted:      ColorOpaque(122, 110, 93),
			SubText:    ColorOpaque(138, 114, 86),
			DayNumber:  ColorOpaque(168, 128, 80),
			Accent:     ColorOpaque(150, 94, 42),
			AccentText: ColorOpaque(255, 253, 248),
			Holiday:    ColorOpaque(190, 43, 43),
			Success:    ColorOpaque(45, 120, 78),
			PillBg:     ColorOpaque(255, 252, 246),
			PillBorder: ColorOpaque(236, 227, 213),
		},
	},
	{
		ID:    "dark",
		Label: "Midnight Dark (تیره شبانه)",
		Theme: Theme{
			Name:       "dark",
			CardTop:    ColorOpaque(34, 38, 46),
			CardBottom: ColorOpaque(24, 27, 34),
			Border:     ColorOpaque(58, 65, 78),
			Separator:  ColorOpaque(50, 56, 68),
			Text:       ColorOpaque(240, 243, 248),
			BodyText:   ColorOpaque(210, 216, 226),
			Muted:      ColorOpaque(152, 162, 179),
			SubText:    ColorOpaque(174, 184, 200),
			DayNumber:  ColorOpaque(224, 176, 102),
			Accent:     ColorOpaque(229, 169, 82),
			AccentText: ColorOpaque(24, 27, 34),
			Holiday:    ColorOpaque(242, 116, 116),
			Success:    ColorOpaque(86, 194, 132),
			PillBg:     ColorOpaque(44, 49, 60),
			PillBorder: ColorOpaque(68, 76, 92),
		},
	},
	{
		ID:    "ocean",
		Label: "Ocean Blue (آبی اقیانوسی)",
		Theme: Theme{
			Name:       "ocean",
			CardTop:    ColorOpaque(246, 250, 255),
			CardBottom: ColorOpaque(232, 240, 250),
			Border:     ColorOpaque(196, 212, 232),
			Separator:  ColorOpaque(212, 224, 240),
			Text:       ColorOpaque(24, 36, 52),
			BodyText:   ColorOpaque(44, 62, 84),
			Muted:      ColorOpaque(98, 118, 142),
			SubText:    ColorOpaque(84, 114, 150),
			DayNumber:  ColorOpaque(56, 122, 196),
			Accent:     ColorOpaque(29, 111, 209),
			AccentText: ColorOpaque(255, 255, 255),
			Holiday:    ColorOpaque(196, 48, 64),
			Success:    ColorOpaque(34, 134, 92),
			PillBg:     ColorOpaque(252, 254, 255),
			PillBorder: ColorOpaque(208, 222, 240),
		},
	},
	{
		ID:    "emerald",
		Label: "Emerald (سبز زمردی)",
		Theme: Theme{
			Name:       "emerald",
			CardTop:    ColorOpaque(246, 251, 247),
			CardBottom: ColorOpaque(233, 244, 236),
			Border:     ColorOpaque(196, 222, 204),
			Separator:  ColorOpaque(212, 232, 218),
			Text:       ColorOpaque(24, 44, 32),
			BodyText:   ColorOpaque(46, 72, 56),
			Muted:      ColorOpaque(96, 126, 108),
			SubText:    ColorOpaque(82, 124, 98),
			DayNumber:  ColorOpaque(48, 136, 94),
			Accent:     ColorOpaque(31, 122, 83),
			AccentText: ColorOpaque(255, 255, 255),
			Holiday:    ColorOpaque(194, 48, 56),
			Success:    ColorOpaque(28, 136, 84),
			PillBg:     ColorOpaque(252, 255, 253),
			PillBorder: ColorOpaque(208, 230, 216),
		},
	},
}

var (
	themeMu          sync.RWMutex
	activeTheme      = WindowsTheme()
	fontScalePercent = 115
)

func SetFontScale(percent int) {
	if percent < 85 {
		percent = 85
	} else if percent > 135 {
		percent = 135
	}
	themeMu.Lock()
	fontScalePercent = percent
	themeMu.Unlock()
}

func FontScale() float32 {
	themeMu.RLock()
	p := fontScalePercent
	themeMu.RUnlock()
	if p <= 0 {
		return 1.0
	}
	return float32(p) / 100.0
}

func CurrentTheme() Theme {
	themeMu.RLock()
	th := activeTheme
	themeMu.RUnlock()
	return th
}

func WindowsTheme() Theme {
	light := false
	if v, ok := win32.RegQueryHKCUDword(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "SystemUsesLightTheme"); ok {
		light = v != 0
	} else if v, ok := win32.RegQueryHKCUDword(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "AppsUseLightTheme"); ok {
		light = v != 0
	}

	// Default Windows 11 blue accent (#0078D4).
	accR, accG, accB := 0, 120, 212
	if abgr, ok := win32.RegQueryHKCUDword(`Software\Microsoft\Windows\DWM`, "AccentColor"); ok {
		accR = int(abgr & 0xFF)
		accG = int((abgr >> 8) & 0xFF)
		accB = int((abgr >> 16) & 0xFF)
	} else if argb, ok := win32.RegQueryHKCUDword(`Software\Microsoft\Windows\DWM`, "ColorizationColor"); ok {
		accR = int((argb >> 16) & 0xFF)
		accG = int((argb >> 8) & 0xFF)
		accB = int(argb & 0xFF)
	}

	luma := (accR*299 + accG*587 + accB*114) / 1000
	if light {
		// Ensure accent is dark enough on light background.
		if luma > 165 {
			accR = (accR * 70) / 100
			accG = (accG * 70) / 100
			accB = (accB * 70) / 100
		}
		accent := ColorOpaque(accR, accG, accB)
		return Theme{
			Name:       "auto",
			CardTop:    ColorOpaque(249, 250, 252),
			CardBottom: ColorOpaque(239, 242, 246),
			Border:     ColorOpaque(214, 219, 226),
			Separator:  ColorOpaque(224, 228, 234),
			Text:       ColorOpaque(26, 28, 32),
			BodyText:   ColorOpaque(52, 56, 64),
			Muted:      ColorOpaque(102, 108, 118),
			SubText:    ColorOpaque(92, 102, 116),
			DayNumber:  accent,
			Accent:     accent,
			AccentText: ColorOpaque(255, 255, 255),
			Holiday:    ColorOpaque(196, 43, 43),
			Success:    ColorOpaque(34, 134, 88),
			PillBg:     ColorOpaque(255, 255, 255),
			PillBorder: ColorOpaque(218, 222, 229),
		}
	}

	// Ensure accent is bright enough on dark background.
	if luma < 125 {
		accR = accR + ((255 - accR) * 35 / 100)
		accG = accG + ((255 - accG) * 35 / 100)
		accB = accB + ((255 - accB) * 35 / 100)
	}
	accent := ColorOpaque(accR, accG, accB)
	return Theme{
		Name:       "auto",
		CardTop:    ColorOpaque(38, 40, 46),
		CardBottom: ColorOpaque(28, 30, 35),
		Border:     ColorOpaque(62, 66, 76),
		Separator:  ColorOpaque(52, 56, 65),
		Text:       ColorOpaque(243, 244, 247),
		BodyText:   ColorOpaque(214, 218, 226),
		Muted:      ColorOpaque(156, 162, 174),
		SubText:    ColorOpaque(178, 184, 196),
		DayNumber:  accent,
		Accent:     accent,
		AccentText: ColorOpaque(22, 24, 28),
		Holiday:    ColorOpaque(244, 118, 118),
		Success:    ColorOpaque(86, 196, 134),
		PillBg:     ColorOpaque(48, 51, 59),
		PillBorder: ColorOpaque(72, 77, 89),
	}
}

func FindPresetTheme(name string) (Theme, bool) {
	norm := strings.ToLower(strings.TrimSpace(name))
	if norm == "" || norm == "auto" {
		return WindowsTheme(), true
	}
	for _, p := range BuiltinThemes {
		if p.ID == norm {
			return p.Theme, true
		}
	}
	return WindowsTheme(), false
}

func SetTheme(name string) {
	th, _ := FindPresetTheme(name)
	themeMu.Lock()
	activeTheme = th
	themeMu.Unlock()
}

func SetCustomTheme(baseName string, overrides map[string]string) {
	th, _ := FindPresetTheme(baseName)
	th.Name = "custom"
	applyOverrides(&th, overrides)
	themeMu.Lock()
	activeTheme = th
	themeMu.Unlock()
}

func WithAlpha(c win32.D2D1ColorF, alpha float32) win32.D2D1ColorF {
	c.A = alpha
	return c
}

// ParseHexColor parses #RRGGBB or #RRGGBBAA hex color strings.
func ParseHexColor(s string) (win32.D2D1ColorF, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 && len(s) != 8 {
		return win32.D2D1ColorF{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return win32.D2D1ColorF{}, false
	}
	if len(s) == 6 {
		r := int((v >> 16) & 0xFF)
		g := int((v >> 8) & 0xFF)
		b := int(v & 0xFF)
		return ColorOpaque(r, g, b), true
	}
	r := int((v >> 24) & 0xFF)
	g := int((v >> 16) & 0xFF)
	b := int((v >> 8) & 0xFF)
	a := float32(v&0xFF) / 255.0
	return Color(r, g, b, a), true
}

func applyOverrides(th *Theme, overrides map[string]string) {
	for k, v := range overrides {
		c, ok := ParseHexColor(v)
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "card_top":
			th.CardTop = c
		case "card_bottom":
			th.CardBottom = c
		case "border":
			th.Border = c
		case "separator":
			th.Separator = c
		case "text":
			th.Text = c
		case "body_text":
			th.BodyText = c
		case "muted":
			th.Muted = c
		case "sub_text":
			th.SubText = c
		case "day_number":
			th.DayNumber = c
		case "accent":
			th.Accent = c
		case "accent_text":
			th.AccentText = c
		case "holiday":
			th.Holiday = c
		case "success":
			th.Success = c
		case "pill_bg":
			th.PillBg = c
		case "pill_border":
			th.PillBorder = c
		}
	}
}

// DefaultThemeJSON returns a human-editable template for %LOCALAPPDATA%\Sezij\theme.json.
func DefaultThemeJSON() string {
	return `{
  "base": "cream",
  "card_top": "#FFFDF8",
  "card_bottom": "#F6F0E5",
  "border": "#DDD3C4",
  "separator": "#E7DFD3",
  "text": "#25211C",
  "body_text": "#3F3931",
  "muted": "#7A6E5D",
  "sub_text": "#8A7256",
  "day_number": "#A88050",
  "accent": "#965E2A",
  "accent_text": "#FFFDF8",
  "holiday": "#BE2B2B",
  "success": "#2D784E",
  "pill_bg": "#FFFCF6",
  "pill_border": "#ECE3D5"
}
`
}
