package calendar

import "testing"

func TestGregorianToJalali(t *testing.T) {
	tests := []struct {
		gy, gm, gd int
		want       Date
	}{
		{2024, 3, 20, Date{1403, 1, 1}},
		{2025, 3, 20, Date{1403, 12, 30}}, // 1403 is leap
		{2025, 3, 21, Date{1404, 1, 1}},
		{2026, 11, 25, Date{1405, 9, 4}},
		{1599, 1, 1, Date{}},
		{2024, 2, 30, Date{}},
	}
	for _, tc := range tests {
		got := GregorianToJalali(tc.gy, tc.gm, tc.gd)
		if got != tc.want {
			t.Errorf("GregorianToJalali(%d,%d,%d) = %+v, want %+v", tc.gy, tc.gm, tc.gd, got, tc.want)
		}
	}
}

func TestGregorianToHijri(t *testing.T) {
	got := GregorianToHijri(2026, 11, 25)
	if got.Year != 1448 || got.Month < 5 || got.Month > 7 || got.Day < 1 || got.Day > 30 {
		t.Errorf("unexpected Hijri date for 2026-11-25: %+v", got)
	}
	if bad := GregorianToHijri(2024, 13, 1); bad != (Date{}) {
		t.Errorf("expected zero date for invalid month, got %+v", bad)
	}
}

func TestFormatAndPersianDigits(t *testing.T) {
	got := ToPersianDigits(FormatDate(Date{1405, 9, 4}))
	if got != "۱۴۰۵/۰۹/۰۴" {
		t.Errorf("got %q, want %q", got, "۱۴۰۵/۰۹/۰۴")
	}
}

func TestWeekdayName(t *testing.T) {
	// 2026-11-25 is Wednesday (چهارشنبه)
	if got := WeekdayName(Date{2026, 11, 25}); got != "چهارشنبه" {
		t.Errorf("WeekdayName(2026-11-25) = %q, want چهارشنبه", got)
	}
	// 2026-11-28 is Saturday (شنبه)
	if got := WeekdayName(Date{2026, 11, 28}); got != "شنبه" {
		t.Errorf("WeekdayName(2026-11-28) = %q, want شنبه", got)
	}
}
