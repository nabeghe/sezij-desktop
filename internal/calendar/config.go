package calendar

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"sezji/internal/win32"
)

const DefaultHotkey = "Ctrl+Shift+J"

type Config struct {
	AllowOpenInBrowser  bool
	HoverPopoverEnabled bool
	HoverDelayMs        int
	FontScale              int    // 90, 100, 115, 130
	PopoverOccasionsMode   string // "always", "on_click"
	PopoverLayoutOrder     string // "events_top", "dates_top"
	TriggerMode            string // "hover", "ctrl_hover", "middle_click", "shortcut_only"
	TaskbarDateMode        string // "over_clock", "jalali", "windows"
	TaskbarDateStyle       string // "inline", "pill"
	TaskbarDatePos         string // "left", "over_date", "right"
	TaskbarDateOffsetX     int    // -200..200 px horizontal nudge
	TaskbarDateOffsetY     int    // -40..40 px vertical nudge
	TaskbarDateFontScale   int    // 80..150 % font scale for taskbar badge
	TaskbarDatePadding     int    // 2..24 px padding for taskbar badge
	TaskbarDateTransparent bool   // transparent background for taskbar badge
	TaskbarDateColor       string // "auto" or #RRGGBB
	TaskbarDateClickAction string // "popover", "passthrough"
	Hotkey                 string // e.g. "Ctrl+Shift+J"
	Theme               string
}

func configFilePath() string {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		return ""
	}
	dir := filepath.Join(localAppData, "Sezji")
	_ = os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, "config.json")
}

// ThemeFilePath returns %LOCALAPPDATA%\Sezji\theme.json.
func ThemeFilePath() string {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		return ""
	}
	dir := filepath.Join(localAppData, "Sezji")
	_ = os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, "theme.json")
}

// EnsureThemeFile creates %LOCALAPPDATA%\Sezji\theme.json with default colors if missing.
func EnsureThemeFile(defaultBody string) string {
	path := ThemeFilePath()
	if path == "" {
		return ""
	}
	if _, err := os.Stat(path); os.IsNotExist(err) && defaultBody != "" {
		_ = os.WriteFile(path, []byte(defaultBody), 0o644)
	}
	return path
}

// LoadThemeOverrides reads %LOCALAPPDATA%\Sezji\theme.json into a base preset name and hex color map.
func LoadThemeOverrides() (string, map[string]string) {
	base := "cream"
	overrides := make(map[string]string)
	path := ThemeFilePath()
	if path == "" {
		return base, overrides
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return base, overrides
	}
	r := jsonReader{data: data}
	if !r.expect('{') {
		return base, overrides
	}
	r.skipSpace()
	if r.pos < len(r.data) && r.data[r.pos] == '}' {
		return base, overrides
	}
	for {
		key, ok := r.readString()
		if !ok || !r.expect(':') {
			break
		}
		if val, vok := r.readString(); vok {
			lk := strings.ToLower(strings.TrimSpace(key))
			if lk == "base" {
				base = val
			} else {
				overrides[lk] = val
			}
		} else if !r.skipValue(1) {
			break
		}
		r.skipSpace()
		if r.pos >= len(r.data) || r.data[r.pos] != ',' {
			break
		}
		r.pos++
	}
	return base, overrides
}

// SaveConfig writes %LOCALAPPDATA%\Sezji\config.json atomically.
func SaveConfig(cfg Config) bool {
	path := configFilePath()
	if path == "" {
		return false
	}
	theme := strings.TrimSpace(cfg.Theme)
	if theme == "" {
		theme = "auto"
	}
	triggerMode := NormalizeTriggerMode(cfg.TriggerMode)
	taskbarDateMode := NormalizeTaskbarDateMode(cfg.TaskbarDateMode)
	taskbarDateStyle := NormalizeTaskbarDateStyle(cfg.TaskbarDateStyle)
	taskbarDatePos := NormalizeTaskbarDatePos(cfg.TaskbarDatePos)
	offsetX := cfg.TaskbarDateOffsetX
	if offsetX < -200 {
		offsetX = -200
	} else if offsetX > 200 {
		offsetX = 200
	}
	offsetY := cfg.TaskbarDateOffsetY
	if offsetY < -40 {
		offsetY = -40
	} else if offsetY > 40 {
		offsetY = 40
	}
	tbFont := cfg.TaskbarDateFontScale
	if tbFont < 80 || tbFont > 150 {
		tbFont = 100
	}
	tbPad := cfg.TaskbarDatePadding
	if tbPad < 2 || tbPad > 24 {
		tbPad = 6
	}
	tbClick := NormalizeTaskbarDateClickAction(cfg.TaskbarDateClickAction)
	tbColor := strings.TrimSpace(cfg.TaskbarDateColor)
	if tbColor == "" {
		tbColor = "auto"
	}
	hotkey := strings.TrimSpace(cfg.Hotkey)
	if hotkey == "" {
		hotkey = DefaultHotkey
	}
	delay := cfg.HoverDelayMs
	if delay < 0 {
		delay = 0
	}
	fontScale := cfg.FontScale
	if fontScale < 85 || fontScale > 135 {
		fontScale = 115
	}
	var b strings.Builder
	b.WriteString("{\n  \"allow_open_in_browser\": ")
	if cfg.AllowOpenInBrowser {
		b.WriteString("true")
	} else {
		b.WriteString("false")
	}
	b.WriteString(",\n  \"hover_popover_enabled\": ")
	if cfg.HoverPopoverEnabled {
		b.WriteString("true")
	} else {
		b.WriteString("false")
	}
	b.WriteString(",\n  \"hover_delay_ms\": ")
	b.WriteString(strconv.Itoa(delay))
	b.WriteString(",\n  \"font_scale\": ")
	b.WriteString(strconv.Itoa(fontScale))
	b.WriteString(",\n  \"popover_occasions_mode\": ")
	appendJSONString(&b, NormalizePopoverOccasionsMode(cfg.PopoverOccasionsMode))
	b.WriteString(",\n  \"popover_layout_order\": ")
	appendJSONString(&b, NormalizePopoverLayoutOrder(cfg.PopoverLayoutOrder))
	b.WriteString(",\n  \"trigger_mode\": ")
	appendJSONString(&b, triggerMode)
	b.WriteString(",\n  \"taskbar_date_mode\": ")
	appendJSONString(&b, taskbarDateMode)
	b.WriteString(",\n  \"taskbar_date_style\": ")
	appendJSONString(&b, taskbarDateStyle)
	b.WriteString(",\n  \"taskbar_date_pos\": ")
	appendJSONString(&b, taskbarDatePos)
	b.WriteString(",\n  \"taskbar_date_offset_x\": ")
	b.WriteString(strconv.Itoa(offsetX))
	b.WriteString(",\n  \"taskbar_date_offset_y\": ")
	b.WriteString(strconv.Itoa(offsetY))
	b.WriteString(",\n  \"taskbar_date_font_scale\": ")
	b.WriteString(strconv.Itoa(tbFont))
	b.WriteString(",\n  \"taskbar_date_padding\": ")
	b.WriteString(strconv.Itoa(tbPad))
	b.WriteString(",\n  \"taskbar_date_transparent\": ")
	if cfg.TaskbarDateTransparent {
		b.WriteString("true")
	} else {
		b.WriteString("false")
	}
	b.WriteString(",\n  \"taskbar_date_color\": ")
	appendJSONString(&b, tbColor)
	b.WriteString(",\n  \"taskbar_date_click_action\": ")
	appendJSONString(&b, tbClick)
	b.WriteString(",\n  \"hotkey\": ")
	appendJSONString(&b, hotkey)
	b.WriteString(",\n  \"theme\": ")
	appendJSONString(&b, theme)
	b.WriteString("\n}\n")
	return os.WriteFile(path, []byte(b.String()), 0o644) == nil
}

func NormalizeTriggerMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "ctrl_hover", "middle_click", "shortcut_only":
		return strings.ToLower(strings.TrimSpace(mode))
	default:
		return "hover"
	}
}

func NormalizeTaskbarDateMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "windows", "jalali":
		return strings.ToLower(strings.TrimSpace(mode))
	default:
		return "over_clock"
	}
}

func NormalizeTaskbarDateStyle(style string) string {
	if strings.ToLower(strings.TrimSpace(style)) == "pill" {
		return "pill"
	}
	return "inline"
}

func NormalizeTaskbarDatePos(pos string) string {
	switch strings.ToLower(strings.TrimSpace(pos)) {
	case "over_date", "right":
		return strings.ToLower(strings.TrimSpace(pos))
	default:
		return "left"
	}
}

func NormalizeTaskbarDateClickAction(act string) string {
	if strings.ToLower(strings.TrimSpace(act)) == "popover" {
		return "popover"
	}
	return "passthrough"
}

func NormalizePopoverOccasionsMode(mode string) string {
	if strings.ToLower(strings.TrimSpace(mode)) == "on_click" {
		return "on_click"
	}
	return "always"
}

func NormalizePopoverLayoutOrder(order string) string {
	if strings.ToLower(strings.TrimSpace(order)) == "dates_top" {
		return "dates_top"
	}
	return "events_top"
}

// ParseHotkey parses shortcuts like "Ctrl+Alt+Shift+Z" into Win32 modifiers and VK code.
func ParseHotkey(s string) (uint32, uint32, bool) {
	parts := strings.Split(strings.TrimSpace(s), "+")
	if len(parts) < 2 {
		return 0, 0, false
	}
	var mods uint32
	var vk uint32
	for _, raw := range parts {
		p := strings.ToUpper(strings.TrimSpace(raw))
		switch p {
		case "CTRL", "CONTROL":
			mods |= win32.MOD_CONTROL
		case "ALT":
			mods |= win32.MOD_ALT
		case "SHIFT":
			mods |= win32.MOD_SHIFT
		case "WIN", "SUPER":
			mods |= win32.MOD_WIN
		case "SPACE":
			vk = 0x20
		default:
			if len(p) == 1 && ((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= '0' && p[0] <= '9')) {
				vk = uint32(p[0])
			} else if strings.HasPrefix(p, "F") && len(p) <= 3 {
				if n, err := strconv.Atoi(p[1:]); err == nil && n >= 1 && n <= 12 {
					vk = uint32(0x70 + n - 1)
				}
			}
		}
	}
	if mods == 0 || vk == 0 {
		return 0, 0, false
	}
	return mods, vk, true
}

// DefaultConfig returns the factory default configuration.
func DefaultConfig() Config {
	return Config{
		AllowOpenInBrowser:  false,
		HoverPopoverEnabled: true,
		HoverDelayMs:        120,
		FontScale:              115,
		PopoverOccasionsMode:   "always",
		PopoverLayoutOrder:     "events_top",
		TriggerMode:            "hover",
		TaskbarDateMode:        "over_clock",
		TaskbarDateStyle:       "inline",
		TaskbarDatePos:         "left",
		TaskbarDateOffsetX:     0,
		TaskbarDateOffsetY:     0,
		TaskbarDateFontScale:   100,
		TaskbarDatePadding:     6,
		TaskbarDateTransparent: false,
		TaskbarDateColor:       "auto",
		TaskbarDateClickAction: "passthrough",
		Hotkey:                 DefaultHotkey,
		Theme:               "auto",
	}
}

// ResetConfig restores config.json (and theme.json if defaultBody is non-empty)
// to factory defaults and returns the resulting Config.
func ResetConfig(defaultThemeJSON string) Config {
	cfg := DefaultConfig()
	SaveConfig(cfg)
	if path := ThemeFilePath(); path != "" && defaultThemeJSON != "" {
		_ = os.WriteFile(path, []byte(defaultThemeJSON), 0o644)
	}
	return cfg
}

// LoadConfig reads %LOCALAPPDATA%\Sezji\config.json (creating a default file
// with allow_open_in_browser=false, hover_popover_enabled=true, and theme="auto").
func LoadConfig() Config {
	cfg := DefaultConfig()
	path := configFilePath()
	if path == "" {
		return cfg
	}
	data, err := os.ReadFile(path)
	if err != nil {
		SaveConfig(cfg)
		return cfg
	}

	r := jsonReader{data: data}
	if !r.expect('{') {
		return cfg
	}
	r.skipSpace()
	if r.pos < len(r.data) && r.data[r.pos] == '}' {
		return cfg
	}
	for {
		key, ok := r.readString()
		if !ok || !r.expect(':') {
			break
		}
		switch strings.ToLower(key) {
		case "allow_open_in_browser":
			if val, vok := r.readBool(); vok {
				cfg.AllowOpenInBrowser = val
			} else {
				_ = r.skipValue(1)
			}
		case "hover_popover_enabled":
			if val, vok := r.readBool(); vok {
				cfg.HoverPopoverEnabled = val
			} else {
				_ = r.skipValue(1)
			}
		case "hover_delay_ms":
			if val, vok := r.readInt(); vok && val >= 0 && val <= 5000 {
				cfg.HoverDelayMs = val
			} else {
				_ = r.skipValue(1)
			}
		case "font_scale":
			if val, vok := r.readInt(); vok && val >= 85 && val <= 135 {
				cfg.FontScale = val
			} else {
				_ = r.skipValue(1)
			}
		case "popover_occasions_mode":
			if val, vok := r.readString(); vok {
				cfg.PopoverOccasionsMode = NormalizePopoverOccasionsMode(val)
			} else {
				_ = r.skipValue(1)
			}
		case "popover_layout_order":
			if val, vok := r.readString(); vok {
				cfg.PopoverLayoutOrder = NormalizePopoverLayoutOrder(val)
			} else {
				_ = r.skipValue(1)
			}
		case "trigger_mode":
			if val, vok := r.readString(); vok {
				cfg.TriggerMode = NormalizeTriggerMode(val)
			} else {
				_ = r.skipValue(1)
			}
		case "taskbar_date_mode":
			if val, vok := r.readString(); vok {
				cfg.TaskbarDateMode = NormalizeTaskbarDateMode(val)
			} else {
				_ = r.skipValue(1)
			}
		case "taskbar_date_style":
			if val, vok := r.readString(); vok {
				cfg.TaskbarDateStyle = NormalizeTaskbarDateStyle(val)
			} else {
				_ = r.skipValue(1)
			}
		case "taskbar_date_pos":
			if val, vok := r.readString(); vok {
				cfg.TaskbarDatePos = NormalizeTaskbarDatePos(val)
			} else {
				_ = r.skipValue(1)
			}
		case "taskbar_date_offset_x":
			if val, vok := r.readInt(); vok && val >= -200 && val <= 200 {
				cfg.TaskbarDateOffsetX = val
			} else {
				_ = r.skipValue(1)
			}
		case "taskbar_date_offset_y":
			if val, vok := r.readInt(); vok && val >= -40 && val <= 40 {
				cfg.TaskbarDateOffsetY = val
			} else {
				_ = r.skipValue(1)
			}
		case "taskbar_date_font_scale":
			if val, vok := r.readInt(); vok && val >= 80 && val <= 150 {
				cfg.TaskbarDateFontScale = val
			} else {
				_ = r.skipValue(1)
			}
		case "taskbar_date_padding":
			if val, vok := r.readInt(); vok && val >= 2 && val <= 24 {
				cfg.TaskbarDatePadding = val
			} else {
				_ = r.skipValue(1)
			}
		case "taskbar_date_transparent":
			if val, vok := r.readBool(); vok {
				cfg.TaskbarDateTransparent = val
			} else {
				_ = r.skipValue(1)
			}
		case "taskbar_date_color":
			if val, vok := r.readString(); vok && strings.TrimSpace(val) != "" {
				cfg.TaskbarDateColor = strings.TrimSpace(val)
			} else {
				_ = r.skipValue(1)
			}
		case "taskbar_date_click_action":
			if val, vok := r.readString(); vok {
				cfg.TaskbarDateClickAction = NormalizeTaskbarDateClickAction(val)
			} else {
				_ = r.skipValue(1)
			}
		case "hotkey":
			if val, vok := r.readString(); vok && strings.TrimSpace(val) != "" {
				cfg.Hotkey = strings.TrimSpace(val)
			} else {
				_ = r.skipValue(1)
			}
		case "theme":
			if val, vok := r.readString(); vok && strings.TrimSpace(val) != "" {
				cfg.Theme = strings.ToLower(strings.TrimSpace(val))
			} else {
				_ = r.skipValue(1)
			}
		default:
			if !r.skipValue(1) {
				return cfg
			}
		}
		r.skipSpace()
		if r.pos >= len(r.data) || r.data[r.pos] != ',' {
			break
		}
		r.pos++
	}
	return cfg
}
