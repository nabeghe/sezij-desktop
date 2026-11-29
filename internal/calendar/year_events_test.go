package calendar

import (
	"strings"
	"testing"

	"sezij/internal/win32"
)

func TestWithUTM(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://www.time.ir/event/detail/97", "https://www.time.ir/event/detail/97?utm_source=herminal.com"},
		{"https://time.ir/event-year?foo=bar", "https://time.ir/event-year?foo=bar&utm_source=herminal.com"},
		{"https://www.time.ir/event/detail/97#top", "https://www.time.ir/event/detail/97?utm_source=herminal.com#top"},
		{"https://www.time.ir/event/detail/97?utm_source=herminal.com", "https://www.time.ir/event/detail/97?utm_source=herminal.com"},
		{"https://example.com/page", "https://example.com/page"},
	}
	for _, tc := range cases {
		if got := WithUTM(tc.in); got != tc.want {
			t.Errorf("WithUTM(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseYearEventsPage(t *testing.T) {
	sample := `<!doctype html><html><body>
<section>
  <h2>مناسبت‌های ماه فروردین</h2>
  <div>
    <div>
      <a href="/event/detail/1" class="row __holiday">
        <span>۱ فروردین</span>
        <span>جشن نوروز/جشن سال نو</span>
      </a>
      <div class="row">
        <span>۲ فروردین</span>
        <span>عید نوروز</span>
      </div>
    </div>
  </div>
</section>
<section>
  <h2>مناسبت‌های ماه اسفند</h2>
  <div>
    <a href="/event/detail/97" class="row __holiday">
      <span>۲۹ اسفند</span>
      <span>روز ملی شدن صنعت نفت ایران</span>
    </a>
  </div>
</section>
</body></html>`

	ye, ok := ParseYearEventsPage(sample, 1405)
	if !ok {
		t.Fatal("ParseYearEventsPage returned ok=false")
	}
	if ye.Year != 1405 {
		t.Fatalf("Year = %d, want 1405", ye.Year)
	}
	d1, ok := ye.Days[dayKey(1, 1)]
	if !ok || !d1.Holiday || len(d1.Occasions) != 1 {
		t.Fatalf("unexpected Farvardin 1: %+v, ok=%v", d1, ok)
	}
	if d1.Occasions[0].Text != "جشن نوروز/جشن سال نو" || d1.Occasions[0].URL != "https://www.time.ir/event/detail/1" {
		t.Fatalf("unexpected Farvardin 1 occasion: %+v", d1.Occasions[0])
	}
	d2, ok := ye.Days[dayKey(1, 2)]
	if !ok || d2.Holiday || len(d2.Occasions) != 1 || d2.Occasions[0].Text != "عید نوروز" {
		t.Fatalf("unexpected Farvardin 2: %+v, ok=%v", d2, ok)
	}
	d29, ok := ye.Days[dayKey(12, 29)]
	if !ok || !d29.Holiday || len(d29.Occasions) != 1 || d29.Occasions[0].URL != "https://www.time.ir/event/detail/97" {
		t.Fatalf("unexpected Esfand 29: %+v, ok=%v", d29, ok)
	}
}

func TestYearEventsJSONRoundTrip(t *testing.T) {
	orig := YearEvents{
		Year: 1405,
		Days: map[int]DayOccasions{
			dayKey(1, 1): {
				Holiday: true,
				Occasions: []Occasion{
					{Text: "جشن نوروز \"بهار\"", URL: "https://www.time.ir/event/detail/1", Holiday: true},
				},
			},
			dayKey(5, 14): {
				Holiday: false,
				Occasions: []Occasion{
					{Text: "صدور فرمان مشروطیت", URL: "", Holiday: false},
				},
			},
		},
	}

	raw := encodeYearEventsJSON(orig)
	got, ok := decodeYearEventsJSON(raw)
	if !ok {
		t.Fatalf("decodeYearEventsJSON failed on:\n%s", string(raw))
	}
	if got.Year != orig.Year || len(got.Days) != len(orig.Days) {
		t.Fatalf("decoded mismatch: got=%+v orig=%+v", got, orig)
	}
	if g1 := got.Days[dayKey(1, 1)]; !g1.Holiday || len(g1.Occasions) != 1 || g1.Occasions[0].Text != orig.Days[dayKey(1, 1)].Occasions[0].Text {
		t.Fatalf("day (1,1) mismatch: %+v", g1)
	}
}

func TestLiveFetchYearEvents(t *testing.T) {
	body, ok := win32.WinHTTPGetHTTPS("www.time.ir", "/event-year", "Mozilla/5.0", "", 4*1024*1024)
	if !ok || len(body) == 0 {
		t.Fatal("WinHTTPGetHTTPS(/event-year) failed")
	}
	ye, ok := ParseYearEventsPage(string(body), 1405)
	if !ok {
		t.Fatal("ParseYearEventsPage(live) returned ok=false")
	}
	if len(ye.Days) < 50 {
		t.Fatalf("expected >= 50 days with occasions, got %d", len(ye.Days))
	}
	farv1, ok := ye.Days[dayKey(1, 1)]
	if !ok || len(farv1.Occasions) == 0 {
		t.Fatalf("expected Farvardin 1 occasions in live data, got ok=%v", ok)
	}
	foundNowruz := false
	for _, occ := range farv1.Occasions {
		if strings.Contains(occ.Text, "نوروز") {
			foundNowruz = true
			break
		}
	}
	if !foundNowruz {
		t.Fatalf("expected Nowruz on Farvardin 1, got %+v", farv1.Occasions)
	}
	azar7, ok := ye.Days[dayKey(9, 7)]
	if !ok {
		t.Fatalf("expected Azar 7 in live data")
	}
	found97 := false
	for _, occ := range azar7.Occasions {
		if occ.URL == "https://www.time.ir/event/detail/97" {
			found97 = true
			break
		}
	}
	if !found97 {
		t.Fatalf("expected https://www.time.ir/event/detail/97 on Azar 7, got %+v", azar7.Occasions)
	}
}

func TestParseYearEventsRSCLinkFallback(t *testing.T) {
	sample := `
<main>
  <h2>مناسبت‌های ماه آذر</h2>
  <div>
    <div class="EventListItem_root">
      <span>7 آذر</span>
      <span>سالروز عملیات مروارید و روز نیروی دریایی ارتش</span>
    </div>
    <div class="EventListItem_root">
      <span>8 آذر</span>
      <span>مناسبت بدون مقاله</span>
    </div>
  </div>
</main>
<script>self.__next_f.push([1,"{\"id\":97,\"title\":\"سالروز عملیات مروارید و روز نیروی دریایی ارتش\",\"body\":\"$1f\",\"jalali_month\":9,\"jalali_day\":7,\"media\":{\"id\":335},\"object_name\":\"event\"},{\"id\":999,\"title\":\"مناسبت بدون مقاله\",\"body\":\"\",\"jalali_month\":9,\"jalali_day\":8,\"media\":null,\"object_name\":\"event\"}"])</script>
`
	ye, ok := ParseYearEventsPage(sample, 1405)
	if !ok {
		t.Fatal("ParseYearEventsPage failed")
	}
	d7 := ye.Days[dayKey(9, 7)]
	if len(d7.Occasions) != 1 || d7.Occasions[0].URL != "https://www.time.ir/event/detail/97" {
		t.Fatalf("expected RSC detail URL for Azar 7, got %+v", d7.Occasions)
	}
	d8 := ye.Days[dayKey(9, 8)]
	if len(d8.Occasions) != 1 || d8.Occasions[0].URL != "" {
		t.Fatalf("expected empty URL for event without article, got %+v", d8.Occasions)
	}
}
