package calendar

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"sezji/internal/win32"
)

type EventBlockKind uint8

const (
	BlockParagraph EventBlockKind = iota
	BlockHeading
	BlockBullet
)

type EventBlock struct {
	Kind EventBlockKind
	Text string
}

type EventDetail struct {
	Title     string
	DateLabel string
	URL       string
	ImageURL  string
	ImageData []byte
	FetchedAt int64
	Blocks    []EventBlock
}

const EventCacheTTLSeconds int64 = 6 * 3600

func findTagOpen(html []rune, start, limit int, name string) (tagInfo, int, bool) {
	open := "<" + name
	openLen := len([]rune(open))
	pos := start
	for pos < limit {
		idx := indexRunes(html, pos, open)
		if idx < 0 || idx >= limit {
			return tagInfo{}, 0, false
		}
		nameEnd := idx + openLen
		if nameEnd < limit && isNameBoundary(html[nameEnd]) {
			if tag, ok := readTagAt(html, idx); ok && !tag.closing {
				return tag, idx, true
			}
		}
		pos = nameEnd
	}
	return tagInfo{}, 0, false
}

func extractAttr(tagRaw, attrName string) string {
	needle := attrName + `="`
	idx := strings.Index(tagRaw, needle)
	if idx < 0 {
		needle = attrName + `='`
		idx = strings.Index(tagRaw, needle)
		if idx < 0 {
			return ""
		}
		rest := tagRaw[idx+len(needle):]
		if end := strings.IndexByte(rest, '\''); end >= 0 {
			return decodeEntities(rest[:end])
		}
		return ""
	}
	rest := tagRaw[idx+len(needle):]
	if end := strings.IndexByte(rest, '"'); end >= 0 {
		return decodeEntities(rest[:end])
	}
	return ""
}

func extractMetaContent(html []rune, attrNeedle string) string {
	pos := 0
	for pos < len(html) {
		tag, idx, ok := findTagOpen(html, pos, len(html), "meta")
		if !ok {
			break
		}
		raw := string(html[idx : tag.tagEnd+1])
		if strings.Contains(raw, attrNeedle) {
			if val := extractAttr(raw, "content"); val != "" {
				return trimString(val)
			}
		}
		pos = tag.tagEnd + 1
	}
	return ""
}

func percentDecode(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			h1, ok1 := hexNibble(s[i+1])
			h2, ok2 := hexNibble(s[i+2])
			if ok1 && ok2 {
				b.WriteByte((h1 << 4) | h2)
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func hexNibble(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func resolveEventImageURL(raw string) string {
	raw = trimString(raw)
	if raw == "" || strings.HasPrefix(raw, "data:") {
		return ""
	}
	// Unwrap Next.js /_next/image?url=<encoded>&... to get the direct image URL.
	if idx := strings.Index(raw, "/_next/image?"); idx >= 0 {
		q := raw[idx+len("/_next/image?"):]
		for _, part := range strings.Split(q, "&") {
			if strings.HasPrefix(part, "url=") {
				decoded := percentDecode(strings.TrimPrefix(part, "url="))
				if strings.HasPrefix(decoded, "https://") || strings.HasPrefix(decoded, "http://") {
					return decoded
				}
				if strings.HasPrefix(decoded, "/") {
					return siteBase + decoded
				}
			}
		}
	}
	if strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://") {
		return raw
	}
	if strings.HasPrefix(raw, "/") {
		return siteBase + raw
	}
	return siteBase + "/" + raw
}

func cleanDateBadge(raw string) string {
	s := trimString(raw)
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") && len(s) >= 2 {
		s = trimString(s[1 : len(s)-1])
	}
	return ToPersianDigits(s)
}

func hasBlockDescendant(html []rune, start, end int) bool {
	pos := start
	for pos < end {
		next := indexRune(html, pos, '<')
		if next < 0 || next >= end {
			return false
		}
		if hasPrefixRunes(html, next, "<!--") {
			cEnd := indexRunes(html, next+4, "-->")
			if cEnd < 0 || cEnd >= end {
				return false
			}
			pos = cEnd + 3
			continue
		}
		tag, ok := readTagAt(html, next)
		if !ok {
			pos = next + 1
			continue
		}
		if !tag.closing {
			switch tag.name {
			case "div", "p", "ul", "ol", "li", "h1", "h2", "h3", "h4", "section", "article", "blockquote":
				return true
			}
		}
		pos = tag.tagEnd + 1
	}
	return false
}

// ParseEventDetailPage extracts the event title, historical date badge, hero
// image URL, and structured article blocks from a time.ir event detail page.
func ParseEventDetailPage(htmlStr, pageURL string) (EventDetail, bool) {
	html := []rune(htmlStr)
	var detail EventDetail
	detail.URL = pageURL

	scopeStart, scopeEnd := 0, len(html)
	if mainTag, _, ok := findTagOpen(html, 0, len(html), "main"); ok {
		if end, ok := findElementEnd(html, mainTag); ok {
			scopeStart = mainTag.tagEnd + 1
			scopeEnd = end - (len([]rune(mainTag.name)) + 3)
		}
	} else if artTag, _, ok := findTagOpen(html, 0, len(html), "article"); ok {
		if end, ok := findElementEnd(html, artTag); ok {
			scopeStart = artTag.tagEnd + 1
			scopeEnd = end - (len([]rune(artTag.name)) + 3)
		}
	}

	walkPos := scopeStart
	if h1Tag, _, ok := findTagOpen(html, scopeStart, scopeEnd, "h1"); ok {
		if h1End, ok := findElementEnd(html, h1Tag); ok {
			cEnd := h1End - (len([]rune(h1Tag.name)) + 3)
			if cEnd > h1Tag.tagEnd+1 {
				detail.Title = trimString(textOf(html[h1Tag.tagEnd+1 : cEnd]))
			}
			walkPos = h1End

			if sib, ok := nextSiblingElement(html, h1End, "div", scopeEnd); ok {
				cand := trimString(textOf(html[sib.contentStart:sib.contentEnd]))
				if strings.HasPrefix(cand, "[") && strings.HasSuffix(cand, "]") {
					detail.DateLabel = cleanDateBadge(cand)
					walkPos = sib.afterEnd
				}
			} else if sib, ok := nextSiblingElement(html, h1End, "p", scopeEnd); ok {
				cand := trimString(textOf(html[sib.contentStart:sib.contentEnd]))
				if strings.HasPrefix(cand, "[") && strings.HasSuffix(cand, "]") {
					detail.DateLabel = cleanDateBadge(cand)
					walkPos = sib.afterEnd
				}
			}
		}
	}

	if detail.Title == "" {
		ogTitle := extractMetaContent(html, `property="og:title"`)
		if bar := strings.Index(ogTitle, "|"); bar > 0 {
			ogTitle = trimString(ogTitle[:bar])
		}
		detail.Title = ogTitle
	}

	pos := walkPos
	for pos < scopeEnd {
		next := indexRune(html, pos, '<')
		if next < 0 || next >= scopeEnd {
			break
		}
		if hasPrefixRunes(html, next, "<!--") {
			cEnd := indexRunes(html, next+4, "-->")
			if cEnd < 0 || cEnd >= scopeEnd {
				break
			}
			pos = cEnd + 3
			continue
		}
		tag, ok := readTagAt(html, next)
		if !ok {
			pos = next + 1
			continue
		}
		if tag.closing {
			pos = tag.tagEnd + 1
			continue
		}

		if tag.name == "footer" || tag.name == "nav" {
			break
		}
		if tag.name == "script" || tag.name == "style" || tag.name == "noscript" ||
			tag.name == "svg" || tag.name == "form" || tag.name == "button" {
			if !tag.selfClosing && !isVoidTag(tag.name) {
				if end, ok := findElementEnd(html, tag); ok {
					pos = end
					continue
				}
			}
			pos = tag.tagEnd + 1
			continue
		}

		if tag.name == "img" && detail.ImageURL == "" {
			rawTag := string(html[next : tag.tagEnd+1])
			src := extractAttr(rawTag, "src")
			if src == "" {
				src = extractAttr(rawTag, "data-src")
			}
			detail.ImageURL = resolveEventImageURL(src)
			pos = tag.tagEnd + 1
			continue
		}

		if tag.selfClosing || isVoidTag(tag.name) {
			pos = tag.tagEnd + 1
			continue
		}

		switch tag.name {
		case "h2", "h3", "h4":
			if end, ok := findElementEnd(html, tag); ok && end <= scopeEnd {
				cEnd := end - (len([]rune(tag.name)) + 3)
				if cEnd > tag.tagEnd+1 {
					txt := trimString(textOf(html[tag.tagEnd+1 : cEnd]))
					if txt != "" {
						detail.Blocks = append(detail.Blocks, EventBlock{Kind: BlockHeading, Text: ToPersianDigits(txt)})
					}
				}
				pos = end
				continue
			}
		case "li":
			if end, ok := findElementEnd(html, tag); ok && end <= scopeEnd {
				cEnd := end - (len([]rune(tag.name)) + 3)
				if cEnd > tag.tagEnd+1 {
					txt := trimString(textOf(html[tag.tagEnd+1 : cEnd]))
					if txt != "" {
						detail.Blocks = append(detail.Blocks, EventBlock{Kind: BlockBullet, Text: ToPersianDigits(txt)})
					}
				}
				pos = end
				continue
			}
		case "p", "blockquote":
			if end, ok := findElementEnd(html, tag); ok && end <= scopeEnd {
				cEnd := end - (len([]rune(tag.name)) + 3)
				if cEnd > tag.tagEnd+1 {
					txt := trimString(textOf(html[tag.tagEnd+1 : cEnd]))
					if txt != "" && !(strings.HasPrefix(txt, "[") && strings.HasSuffix(txt, "]")) {
						detail.Blocks = append(detail.Blocks, EventBlock{Kind: BlockParagraph, Text: ToPersianDigits(txt)})
					}
				}
				pos = end
				continue
			}
		case "div":
			if end, ok := findElementEnd(html, tag); ok && end <= scopeEnd {
				cEnd := end - (len([]rune(tag.name)) + 3)
				if cEnd > tag.tagEnd+1 && !hasBlockDescendant(html, tag.tagEnd+1, cEnd) {
					txt := trimString(textOf(html[tag.tagEnd+1 : cEnd]))
					if txt != "" && !(strings.HasPrefix(txt, "[") && strings.HasSuffix(txt, "]")) {
						detail.Blocks = append(detail.Blocks, EventBlock{Kind: BlockParagraph, Text: ToPersianDigits(txt)})
					}
					pos = end
					continue
				}
			}
		}

		pos = tag.tagEnd + 1
	}

	if detail.ImageURL == "" {
		if ogImg := extractMetaContent(html, `property="og:image"`); ogImg != "" {
			detail.ImageURL = resolveEventImageURL(ogImg)
		}
	}

	if len(detail.Blocks) == 0 {
		if desc := extractMetaContent(html, `name="description"`); desc != "" && desc != detail.Title {
			detail.Blocks = append(detail.Blocks, EventBlock{Kind: BlockParagraph, Text: ToPersianDigits(desc)})
		}
	}

	if detail.Title == "" && len(detail.Blocks) == 0 {
		return EventDetail{}, false
	}
	return detail, true
}

func splitHTTPSURL(rawURL string) (host, path string, ok bool) {
	s := rawURL
	if strings.HasPrefix(s, "https://") {
		s = strings.TrimPrefix(s, "https://")
	} else if strings.HasPrefix(s, "http://") {
		s = strings.TrimPrefix(s, "http://")
	} else if strings.HasPrefix(s, "/") {
		return "www.time.ir", s, true
	} else {
		return "", "", false
	}
	slash := strings.IndexByte(s, '/')
	if slash < 0 {
		return s, "/", s != ""
	}
	return s[:slash], s[slash:], slash > 0
}

func fetchImageBytes(rawURL string) ([]byte, bool) {
	host, path, ok := splitHTTPSURL(rawURL)
	if !ok {
		return nil, false
	}
	imgHdr := "Accept: image/avif,image/webp,image/png,image/jpeg,*/*;q=0.8\r\nAccept-Encoding: identity\r\n"
	return win32.WinHTTPGetHTTPS(host, path, userAgent, imgHdr, maxBodyBytes)
}

// --- Persistent Disk Cache for Event Details & Images ---

func fnv64aHex(s string) string {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	const hex = "0123456789abcdef"
	var buf [16]byte
	for i := 15; i >= 0; i-- {
		buf[i] = hex[h&0xF]
		h >>= 4
	}
	return string(buf[:])
}

func eventCachePaths(rawURL string) (jsonPath, imgPath string) {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" || rawURL == "" {
		return "", ""
	}
	dir := filepath.Join(localAppData, "Sezji", "events")
	_ = os.MkdirAll(dir, 0o755)
	key := fnv64aHex(rawURL)
	return filepath.Join(dir, key+".json"), filepath.Join(dir, key+".img")
}

func encodeEventDetailJSON(d EventDetail) []byte {
	var b strings.Builder
	b.Grow(512 + len(d.Blocks)*128)
	b.WriteString("{\n  \"title\": ")
	appendJSONString(&b, d.Title)
	b.WriteString(",\n  \"dateLabel\": ")
	appendJSONString(&b, d.DateLabel)
	b.WriteString(",\n  \"url\": ")
	appendJSONString(&b, d.URL)
	b.WriteString(",\n  \"imageUrl\": ")
	appendJSONString(&b, d.ImageURL)
	b.WriteString(",\n  \"fetchedAt\": ")
	b.WriteString(strconv.FormatInt(d.FetchedAt, 10))
	b.WriteString(",\n  \"blocks\": [")
	for i, blk := range d.Blocks {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString("\n    {\"kind\": ")
		b.WriteString(strconv.Itoa(int(blk.Kind)))
		b.WriteString(", \"text\": ")
		appendJSONString(&b, blk.Text)
		b.WriteByte('}')
	}
	if len(d.Blocks) > 0 {
		b.WriteString("\n  ")
	}
	b.WriteString("]\n}\n")
	return []byte(b.String())
}

func (r *jsonReader) readInt64() (int64, bool) {
	r.skipSpace()
	neg := false
	if r.pos < len(r.data) && r.data[r.pos] == '-' {
		neg = true
		r.pos++
	}
	start := r.pos
	var val int64
	for r.pos < len(r.data) && r.data[r.pos] >= '0' && r.data[r.pos] <= '9' {
		val = val*10 + int64(r.data[r.pos]-'0')
		r.pos++
	}
	if r.pos == start {
		return 0, false
	}
	if neg {
		val = -val
	}
	return val, true
}

func decodeEventDetailJSON(data []byte) (EventDetail, bool) {
	r := jsonReader{data: data}
	if !r.expect('{') {
		return EventDetail{}, false
	}
	var d EventDetail
	r.skipSpace()
	if r.pos < len(r.data) && r.data[r.pos] == '}' {
		return EventDetail{}, false
	}
	for {
		key, ok := r.readString()
		if !ok || !r.expect(':') {
			return EventDetail{}, false
		}
		switch key {
		case "title":
			d.Title, ok = r.readString()
		case "dateLabel":
			d.DateLabel, ok = r.readString()
		case "url":
			d.URL, ok = r.readString()
		case "imageUrl":
			d.ImageURL, ok = r.readString()
		case "fetchedAt":
			d.FetchedAt, ok = r.readInt64()
		case "blocks":
			if !r.expect('[') {
				return EventDetail{}, false
			}
			r.skipSpace()
			if r.pos < len(r.data) && r.data[r.pos] == ']' {
				r.pos++
				ok = true
				break
			}
			for {
				if !r.expect('{') {
					return EventDetail{}, false
				}
				var blk EventBlock
				var kInt int
				for {
					bk, bok := r.readString()
					if !bok || !r.expect(':') {
						return EventDetail{}, false
					}
					switch bk {
					case "kind":
						kInt, bok = r.readInt()
						blk.Kind = EventBlockKind(kInt)
					case "text":
						blk.Text, bok = r.readString()
					default:
						bok = r.skipValue(1)
					}
					if !bok {
						return EventDetail{}, false
					}
					r.skipSpace()
					if r.pos < len(r.data) && r.data[r.pos] == ',' {
						r.pos++
						continue
					}
					if r.pos < len(r.data) && r.data[r.pos] == '}' {
						r.pos++
						break
					}
					return EventDetail{}, false
				}
				if blk.Text != "" {
					d.Blocks = append(d.Blocks, blk)
				}
				r.skipSpace()
				if r.pos < len(r.data) && r.data[r.pos] == ',' {
					r.pos++
					continue
				}
				if r.pos < len(r.data) && r.data[r.pos] == ']' {
					r.pos++
					ok = true
					break
				}
				return EventDetail{}, false
			}
		default:
			ok = r.skipValue(1)
		}
		if !ok {
			return EventDetail{}, false
		}
		r.skipSpace()
		if r.pos < len(r.data) && r.data[r.pos] == ',' {
			r.pos++
			continue
		}
		if r.pos < len(r.data) && r.data[r.pos] == '}' {
			r.pos++
			break
		}
		return EventDetail{}, false
	}
	if d.Title == "" && len(d.Blocks) == 0 {
		return EventDetail{}, false
	}
	return d, true
}

func SaveEventDetailCache(d EventDetail) {
	jsonPath, imgPath := eventCachePaths(d.URL)
	if jsonPath == "" {
		return
	}
	data := encodeEventDetailJSON(d)
	tmp := jsonPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err == nil {
		_ = os.Rename(tmp, jsonPath)
	} else {
		_ = os.Remove(tmp)
	}
	if len(d.ImageData) > 0 && imgPath != "" {
		tmpImg := imgPath + ".tmp"
		if err := os.WriteFile(tmpImg, d.ImageData, 0o644); err == nil {
			_ = os.Rename(tmpImg, imgPath)
		} else {
			_ = os.Remove(tmpImg)
		}
	}
}

func LoadCachedEventDetail(rawURL string) (EventDetail, bool) {
	jsonPath, imgPath := eventCachePaths(rawURL)
	if jsonPath == "" {
		return EventDetail{}, false
	}
	data, err := os.ReadFile(jsonPath)
	if err != nil || len(data) == 0 {
		return EventDetail{}, false
	}
	d, ok := decodeEventDetailJSON(data)
	if !ok {
		return EventDetail{}, false
	}
	if imgPath != "" {
		if img, ierr := os.ReadFile(imgPath); ierr == nil && len(img) > 0 {
			d.ImageData = img
		}
	}
	return d, true
}

func IsEventCacheStale(d EventDetail) bool {
	if d.FetchedAt <= 0 {
		return true
	}
	return time.Now().Unix()-d.FetchedAt >= EventCacheTTLSeconds
}

// FetchEventDetail downloads, parses, and caches a time.ir event detail page
// along with its hero image.
func FetchEventDetail(rawURL string) (EventDetail, bool) {
	host, path, ok := splitHTTPSURL(rawURL)
	if !ok {
		return EventDetail{}, false
	}
	body, ok := win32.WinHTTPGetHTTPS(host, path, userAgent, headers, maxBodyBytes)
	if !ok || !utf8.Valid(body) {
		return EventDetail{}, false
	}
	detail, ok := ParseEventDetailPage(string(body), rawURL)
	if !ok {
		return EventDetail{}, false
	}
	detail.FetchedAt = time.Now().Unix()
	if detail.ImageURL != "" {
		if img, iok := fetchImageBytes(detail.ImageURL); iok {
			detail.ImageData = img
		}
	}
	SaveEventDetailCache(detail)
	return detail, true
}
