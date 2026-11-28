package calendar

import (
	"testing"

	"sezji/internal/win32"
)

func TestJalaliToGregorianRoundTrip(t *testing.T) {
	dates := []Date{
		{2024, 2, 29},
		{2024, 3, 20},
		{2025, 3, 20}, // 1403/12/30 leap
		{2025, 3, 21}, // 1404/01/01
		{2026, 11, 28},
		{2026, 12, 31},
		{2027, 1, 1},
	}
	for _, g := range dates {
		j := GregorianToJalali(g.Year, g.Month, g.Day)
		back := JalaliToGregorian(j.Year, j.Month, j.Day)
		if back != g {
			t.Errorf("round-trip failed: g=%+v -> j=%+v -> back=%+v", g, j, back)
		}
	}
}

func TestParseCalendarHeaderAndSecondary(t *testing.T) {
	sys, y, m, ok := ParseCalendarHeader("November 2026")
	if !ok || sys != CalendarSystemGregorian || y != 2026 || m != 11 {
		t.Fatalf("ParseCalendarHeader(November 2026) = (%v,%d,%d,%v)", sys, y, m, ok)
	}
	badge := FormatSecondaryMonthHeader(sys, y, m)
	if badge != "آبان – آذر ۱۴۰۵" {
		t.Errorf("FormatSecondaryMonthHeader(2026-11) = %q, want %q", badge, "آبان – آذر ۱۴۰۵")
	}

	sys2, y2, m2, ok2 := ParseCalendarHeader("آذر ۱۴۰۵")
	if !ok2 || sys2 != CalendarSystemJalali || y2 != 1405 || m2 != 9 {
		t.Fatalf("ParseCalendarHeader(آذر ۱۴۰۵) = (%v,%d,%d,%v)", sys2, y2, m2, ok2)
	}
	badge2 := FormatSecondaryMonthHeader(sys2, y2, m2)
	if badge2 != "Nov – Dec 2026" {
		t.Errorf("FormatSecondaryMonthHeader(1405-09) = %q, want %q", badge2, "Nov – Dec 2026")
	}
}

func TestResolveFlyoutGrid(t *testing.T) {
	// Mini grid around Nov 2026: Oct 31, Nov 1..30, Dec 1..2
	raw := []RawFlyoutCell{
		{Rect: win32.RECT{Left: 0, Top: 0, Right: 40, Bottom: 40}, Name: "Saturday, October 31, 2026"},
		{Rect: win32.RECT{Left: 40, Top: 0, Right: 80, Bottom: 40}, Name: "Sunday, November 1, 2026"},
		{Rect: win32.RECT{Left: 80, Top: 0, Right: 120, Bottom: 40}, Name: "22"},
		{Rect: win32.RECT{Left: 120, Top: 0, Right: 160, Bottom: 40}, Name: "28"},
		{Rect: win32.RECT{Left: 0, Top: 40, Right: 40, Bottom: 80}, Name: "1"},
	}
	resolved := ResolveFlyoutGrid(CalendarSystemGregorian, 2026, 11, raw)
	if len(resolved) != 5 {
		t.Fatalf("expected 5 cells, got %d", len(resolved))
	}
	// Oct 31, 2026 -> 1405/08/09
	if resolved[0].IsMainMonth || resolved[0].Jalali != (Date{1405, 8, 9}) || resolved[0].PrimaryLabel != "۹" {
		t.Errorf("cell 0 = %+v", resolved[0])
	}
	// Nov 1, 2026 -> 1405/08/10
	if !resolved[1].IsMainMonth || resolved[1].Jalali != (Date{1405, 8, 10}) || resolved[1].PrimaryLabel != "۱۰" {
		t.Errorf("cell 1 = %+v", resolved[1])
	}
	// Nov 22, 2026 -> 1405/09/01 (month start!)
	if !resolved[2].IsMonthStart || resolved[2].Jalali != (Date{1405, 9, 1}) || resolved[2].PrimaryLabel != "۱" {
		t.Errorf("cell 2 = %+v", resolved[2])
	}
	// Nov 28, 2026 -> 1405/09/07
	if resolved[3].Jalali != (Date{1405, 9, 7}) || resolved[3].PrimaryLabel != "۷" {
		t.Errorf("cell 3 = %+v", resolved[3])
	}
	// Dec 1, 2026 -> 1405/09/10 (next month)
	if resolved[4].IsMainMonth || resolved[4].Jalali != (Date{1405, 9, 10}) {
		t.Errorf("cell 4 = %+v", resolved[4])
	}
}
