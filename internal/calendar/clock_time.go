package calendar

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"sezji/internal/win32"
)

var (
	winTimeFmtMu        sync.Mutex
	winTimeFmtCachedAt  uint64
	winTimeFmtShort     string
	winTimeFmtITime     string
	winTimeShowSeconds  bool
	winTimeFmtHasCached bool
)

func loadWindowsTimePrefs() (shortFmt, iTime string, showSeconds bool) {
	nowTick := win32.GetTickCount64()
	winTimeFmtMu.Lock()
	defer winTimeFmtMu.Unlock()
	if winTimeFmtHasCached && nowTick-winTimeFmtCachedAt < 2000 {
		return winTimeFmtShort, winTimeFmtITime, winTimeShowSeconds
	}
	shortFmt, _ = win32.RegQueryHKCUString(`Control Panel\International`, "sShortTime")
	iTime, _ = win32.RegQueryHKCUString(`Control Panel\International`, "iTime")
	if secVal, ok := win32.RegQueryHKCUDword(`Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced`, "ShowSecondsInSystemClock"); ok {
		showSeconds = secVal == 1
	} else {
		showSeconds = false
	}
	winTimeFmtShort = shortFmt
	winTimeFmtITime = iTime
	winTimeShowSeconds = showSeconds
	winTimeFmtCachedAt = nowTick
	winTimeFmtHasCached = true
	return shortFmt, iTime, showSeconds
}

// CurrentWindowsClockTime formats the current local time according to Windows'
// regional 12h/24h & AM/PM settings, rendered with Persian digits and ق.ظ/ب.ظ.
func CurrentWindowsClockTime() string {
	shortFmt, iTime, showSeconds := loadWindowsTimePrefs()
	return FormatWindowsTime(time.Now(), shortFmt, iTime, showSeconds)
}

// FormatWindowsTime formats t using a Windows time format string (e.g. "h:mm tt",
// "HH:mm") and fallback iTime ("1" = 24h, "0" = 12h), with Persian digits and ق.ظ/ب.ظ.
func FormatWindowsTime(t time.Time, shortTimeFmt, iTime string, showSeconds bool) string {
	pattern := strings.TrimSpace(shortTimeFmt)
	if pattern == "" {
		if strings.TrimSpace(iTime) == "1" {
			pattern = "HH:mm"
		} else {
			pattern = "h:mm tt"
		}
	}
	if showSeconds && !hasUnquotedToken(pattern, 's') {
		pattern = injectSecondsPattern(pattern)
	}

	hour24 := t.Hour()
	hour12 := hour24 % 12
	if hour12 == 0 {
		hour12 = 12
	}
	minute := t.Minute()
	second := t.Second()
	ampm := "ق.ظ"
	if hour24 >= 12 {
		ampm = "ب.ظ"
	}

	var b strings.Builder
	b.Grow(len(pattern) + 8)
	n := len(pattern)
	for i := 0; i < n; {
		ch := pattern[i]
		if ch == '\'' {
			i++
			for i < n {
				if pattern[i] == '\'' {
					if i+1 < n && pattern[i+1] == '\'' {
						b.WriteByte('\'')
						i += 2
						continue
					}
					i++
					break
				}
				b.WriteByte(pattern[i])
				i++
			}
			continue
		}
		if ch == 'H' || ch == 'h' || ch == 'm' || ch == 's' || ch == 't' {
			j := i + 1
			for j < n && pattern[j] == ch {
				j++
			}
			count := j - i
			switch ch {
			case 'H':
				writeIntPadded(&b, hour24, count >= 2)
			case 'h':
				writeIntPadded(&b, hour12, count >= 2)
			case 'm':
				writeIntPadded(&b, minute, count >= 2)
			case 's':
				writeIntPadded(&b, second, count >= 2)
			case 't':
				b.WriteString(ampm)
			}
			i = j
			continue
		}
		b.WriteByte(ch)
		i++
	}
	return ToPersianDigits(b.String())
}

func writeIntPadded(b *strings.Builder, val int, pad2 bool) {
	if pad2 && val < 10 {
		b.WriteByte('0')
	}
	b.WriteString(strconv.Itoa(val))
}

func hasUnquotedToken(pattern string, token byte) bool {
	inQuote := false
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '\'' {
			inQuote = !inQuote
			continue
		}
		if !inQuote && pattern[i] == token {
			return true
		}
	}
	return false
}

func injectSecondsPattern(pattern string) string {
	inQuote := false
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '\'' {
			inQuote = !inQuote
			continue
		}
		if !inQuote && pattern[i] == 'm' {
			j := i + 1
			for j < len(pattern) && pattern[j] == 'm' {
				j++
			}
			return pattern[:j] + ":ss" + pattern[j:]
		}
	}
	return pattern
}
