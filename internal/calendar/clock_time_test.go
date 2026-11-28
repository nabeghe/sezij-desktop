package calendar

import (
	"testing"
	"time"
)

func TestFormatWindowsTime(t *testing.T) {
	pmTime := time.Date(2026, 11, 28, 23, 45, 7, 0, time.Local)
	amTime := time.Date(2026, 11, 28, 9, 5, 3, 0, time.Local)
	noonTime := time.Date(2026, 11, 28, 12, 0, 0, 0, time.Local)
	midnightTime := time.Date(2026, 11, 28, 0, 5, 0, 0, time.Local)

	cases := []struct {
		name        string
		t           time.Time
		shortFmt    string
		iTime       string
		showSeconds bool
		want        string
	}{
		{"12h_pm_ampm", pmTime, "h:mm tt", "0", false, "۱۱:۴۵ ب.ظ"},
		{"12h_am_ampm", amTime, "h:mm tt", "0", false, "۹:۰۵ ق.ظ"},
		{"12h_padded_am", amTime, "hh:mm tt", "0", false, "۰۹:۰۵ ق.ظ"},
		{"12h_no_ampm", pmTime, "h:mm", "0", false, "۱۱:۴۵"},
		{"12h_noon", noonTime, "h:mm tt", "0", false, "۱۲:۰۰ ب.ظ"},
		{"12h_midnight", midnightTime, "h:mm tt", "0", false, "۱۲:۰۵ ق.ظ"},
		{"24h_padded", amTime, "HH:mm", "1", false, "۰۹:۰۵"},
		{"24h_unpadded", amTime, "H:mm", "1", false, "۹:۰۵"},
		{"24h_pm", pmTime, "HH:mm", "1", false, "۲۳:۴۵"},
		{"24h_with_seconds", pmTime, "HH:mm", "1", true, "۲۳:۴۵:۰۷"},
		{"12h_with_seconds", amTime, "h:mm tt", "0", true, "۹:۰۵:۰۳ ق.ظ"},
		{"fallback_itime_1", amTime, "", "1", false, "۰۹:۰۵"},
		{"fallback_itime_0", amTime, "", "0", false, "۹:۰۵ ق.ظ"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatWindowsTime(tc.t, tc.shortFmt, tc.iTime, tc.showSeconds)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
