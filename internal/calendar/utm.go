package calendar

import "strings"

const utmParam = "utm_source=herminal.com"

// WithUTM appends utm_source=herminal.com to time.ir URLs when opened externally.
func WithUTM(rawURL string) string {
	if rawURL == "" || !strings.Contains(rawURL, "time.ir") || strings.Contains(rawURL, "utm_source=") {
		return rawURL
	}
	base, frag := rawURL, ""
	if idx := strings.IndexByte(rawURL, '#'); idx >= 0 {
		base = rawURL[:idx]
		frag = rawURL[idx:]
	}
	if strings.Contains(base, "?") {
		return base + "&" + utmParam + frag
	}
	return base + "?" + utmParam + frag
}
