package calendar

import "testing"

func TestParseEventDetailPage(t *testing.T) {
	sample := `<!doctype html><html><head>
	<meta property="og:title" content="عنوان متا | ساعت و تقویم ایران"/>
	<meta name="description" content="توضیح متا"/>
	</head><body><main>
	<div class="random_hash_root">
		<div class="random_hash_header">
			<h1>عملیات مروارید</h1>
			<div>[ 7 دی 1359 ]</div>
		</div>
		<div class="random_hash_image"><img src="/x.jpg"/></div>
		<div class="random_hash_body">
			<h2>پیش‌زمینه عملیات</h2>
			<div>متن <strong>پاراگراف اول</strong> با جزئیات.</div>
			<ul>
				<li>نکته اول لیست</li>
				<li>نکته دوم لیست</li>
			</ul>
			<p>پاراگراف پایانی.</p>
		</div>
	</div>
	</main>
	<div class="footer">فوتر سایت</div>
	</body></html>`

	d, ok := ParseEventDetailPage(sample, "https://www.time.ir/event/detail/97")
	if !ok {
		t.Fatalf("ParseEventDetailPage failed")
	}
	if d.Title != "عملیات مروارید" {
		t.Errorf("Title = %q", d.Title)
	}
	if d.DateLabel != "۷ دی ۱۳۵۹" {
		t.Errorf("DateLabel = %q", d.DateLabel)
	}
	if len(d.Blocks) != 5 {
		t.Fatalf("expected 5 blocks, got %d: %+v", len(d.Blocks), d.Blocks)
	}
	if d.Blocks[0].Kind != BlockHeading || d.Blocks[0].Text != "پیش‌زمینه عملیات" {
		t.Errorf("block[0] = %+v", d.Blocks[0])
	}
	if d.Blocks[1].Kind != BlockParagraph || d.Blocks[1].Text != "متن پاراگراف اول با جزئیات." {
		t.Errorf("block[1] = %+v", d.Blocks[1])
	}
	if d.Blocks[2].Kind != BlockBullet || d.Blocks[2].Text != "نکته اول لیست" {
		t.Errorf("block[2] = %+v", d.Blocks[2])
	}
	if d.Blocks[4].Kind != BlockParagraph || d.Blocks[4].Text != "پاراگراف پایانی." {
		t.Errorf("block[4] = %+v", d.Blocks[4])
	}
}

func TestFetchEventDetailLive97(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live network test in short mode")
	}
	d, ok := FetchEventDetail("https://www.time.ir/event/detail/97")
	if !ok {
		t.Log("time.ir unreachable from test environment")
		return
	}
	t.Logf("live event/detail/97: title=%q date=%q imgURL=%q imgBytes=%d blocks=%d",
		d.Title, d.DateLabel, d.ImageURL, len(d.ImageData), len(d.Blocks))
	if d.Title == "" || d.DateLabel == "" || len(d.Blocks) < 5 {
		t.Errorf("unexpected parsed detail: title=%q date=%q blocks=%d", d.Title, d.DateLabel, len(d.Blocks))
	}
	if d.ImageURL == "" || len(d.ImageData) == 0 {
		t.Errorf("expected hero image for event/detail/97, got imgURL=%q bytes=%d", d.ImageURL, len(d.ImageData))
	}
	cached, cok := LoadCachedEventDetail("https://www.time.ir/event/detail/97")
	if !cok || cached.Title != d.Title || len(cached.ImageData) != len(d.ImageData) {
		t.Errorf("disk cache round-trip failed: ok=%v title=%q imgBytes=%d", cok, cached.Title, len(cached.ImageData))
	}
}
