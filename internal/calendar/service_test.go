package calendar

import "testing"

func TestParseTodayPage(t *testing.T) {
	sampleHTML := `
	<html><body>
	<div class="box">
		<p>تاریخ خورشیدی</p>
		<p>۱۴۰۵/۰۹/۰۴</p>
		<p>چهارشنبه - 04 آذر 1405</p>
	</div>
	<div class="box">
		<p>تاریخ میلادی</p>
		<p>2026-11-25</p>
		<p>Wednesday - 25 November 2026</p>
	</div>
	<div class="box">
		<p>تاریخ قمری</p>
		<p>١٤٤٨/٠٦/١٥</p>
		<p>الأربعاء - 15 جمادي الثاني 1448</p>
	</div>
	<h2>مناسبت‌های امروز</h2>
	<div>
		<a class="item" href="/event/1"><div>روز عادی &amp; تست<span>[ ۴ آذر ]</span></div></a>
		<div class="item __holiday"><div><span>شهادت [ ۱۵ جمادی الثانی ]</span></div></div>
		<a class="item" href="https://example.com/ev"><div>رویداد دیگر</div></a>
	</div>
	</body></html>`

	snap, ok := ParseTodayPage(sampleHTML, Date{1405, 9, 4})
	if !ok || !snap.Valid {
		t.Fatalf("ParseTodayPage failed")
	}
	if snap.Jalali != (Date{1405, 9, 4}) {
		t.Errorf("Jalali = %+v", snap.Jalali)
	}
	if snap.JalaliMonthName != "آذر" {
		t.Errorf("JalaliMonthName = %q", snap.JalaliMonthName)
	}
	if snap.Gregorian != (Date{2026, 11, 25}) {
		t.Errorf("Gregorian = %+v", snap.Gregorian)
	}
	if snap.Hijri != (Date{1448, 6, 15}) {
		t.Errorf("Hijri = %+v", snap.Hijri)
	}
	if snap.HijriMonthName != "جمادي الثاني" {
		t.Errorf("HijriMonthName = %q", snap.HijriMonthName)
	}
	if !snap.Holiday {
		t.Errorf("expected Holiday=true")
	}
	if len(snap.Occasions) != 3 {
		t.Fatalf("expected 3 occasions, got %d: %+v", len(snap.Occasions), snap.Occasions)
	}
	// Holiday occasion must be stably partitioned to the front.
	if !snap.Occasions[0].Holiday || snap.Occasions[0].Text != "شهادت" || snap.Occasions[0].URL != "" {
		t.Errorf("Occasion[0] = %+v", snap.Occasions[0])
	}
	if snap.Occasions[1].Text != "روز عادی & تست" || snap.Occasions[1].URL != "https://www.time.ir/event/1" {
		t.Errorf("Occasion[1] = %+v", snap.Occasions[1])
	}
	if snap.Occasions[2].Text != "رویداد دیگر" || snap.Occasions[2].URL != "https://example.com/ev" {
		t.Errorf("Occasion[2] = %+v", snap.Occasions[2])
	}

	// JSON round-trip
	encoded, err := encodeSnapshotJSON(snap)
	if err != nil {
		t.Fatalf("encodeSnapshotJSON: %v", err)
	}
	decoded, ok := decodeSnapshotJSON(encoded)
	if !ok {
		t.Fatalf("decodeSnapshotJSON failed")
	}
	if !SameSnapshot(snap, decoded) {
		t.Errorf("round-trip mismatch:\ngot  %+v\nwant %+v", decoded, snap)
	}
}

func TestFetchTodayLive(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live network check in short mode")
	}
	greg := LocalGregorian()
	req := GregorianToJalali(greg.Year, greg.Month, greg.Day)
	snap, ok := fetchToday(req)
	if !ok {
		t.Log("time.ir unreachable from test environment (offline fallback verified by unit tests)")
		return
	}
	t.Logf("live time.ir parsed: jalali=%+v (%s) greg=%+v hijri=%+v (%s) holiday=%v occasions=%d",
		snap.Jalali, snap.JalaliMonthName, snap.Gregorian, snap.Hijri, snap.HijriMonthName, snap.Holiday, len(snap.Occasions))
	if !snap.Valid || snap.Gregorian.Year == 0 || snap.Jalali.Year == 0 {
		t.Errorf("invalid live snapshot: %+v", snap)
	}
}

