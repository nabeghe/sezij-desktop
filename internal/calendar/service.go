package calendar

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"

	"sezij/internal/win32"
)

const (
	siteBase  = "https://www.time.ir"
	userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	headers   = "Accept: text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8\r\n" +
		"Accept-Encoding: identity\r\n" +
		"Accept-Language: fa-IR,fa;q=0.9,en;q=0.8\r\n"
	maxBodyBytes = 4 * 1024 * 1024
)

func digitValue(r rune) (int, bool) {
	if r >= '0' && r <= '9' {
		return int(r - '0'), true
	}
	if r >= 0x06F0 && r <= 0x06F9 {
		return int(r - 0x06F0), true
	}
	if r >= 0x0660 && r <= 0x0669 {
		return int(r - 0x0660), true
	}
	return 0, false
}

func isBidiMark(r rune) bool {
	return r == 0x200E || r == 0x200F || r == 0x061C ||
		(r >= 0x202A && r <= 0x202E) ||
		(r >= 0x2066 && r <= 0x2069)
}

func isHTMLSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == 0x00A0 || r == 0x200B
}

func trimRunes(s []rune) []rune {
	first := 0
	last := len(s)
	for first < last && (isHTMLSpace(s[first]) || isBidiMark(s[first])) {
		first++
	}
	for last > first && (isHTMLSpace(s[last-1]) || isBidiMark(s[last-1])) {
		last--
	}
	return s[first:last]
}

func trimString(s string) string {
	return string(trimRunes([]rune(s)))
}

func decodeEntities(text string) string {
	rs := []rune(text)
	var out strings.Builder
	out.Grow(len(text))
	for i := 0; i < len(rs); i++ {
		if rs[i] != '&' {
			out.WriteRune(rs[i])
			continue
		}
		end := -1
		limit := i + 13
		if limit > len(rs) {
			limit = len(rs)
		}
		for j := i + 1; j < limit; j++ {
			if rs[j] == ';' {
				end = j
				break
			}
		}
		if end == -1 {
			out.WriteRune('&')
			continue
		}
		entity := string(rs[i+1 : end])
		switch entity {
		case "amp":
			out.WriteRune('&')
		case "lt":
			out.WriteRune('<')
		case "gt":
			out.WriteRune('>')
		case "quot":
			out.WriteRune('"')
		case "apos":
			out.WriteRune('\'')
		case "nbsp":
			out.WriteRune(' ')
		default:
			if len(entity) > 1 && entity[0] == '#' {
				entRunes := rs[i+1 : end]
				val := -1
				if len(entRunes) > 2 && (entRunes[1] == 'x' || entRunes[1] == 'X') {
					hex := 0
					ok := true
					for k := 2; k < len(entRunes) && ok; k++ {
						d := entRunes[k]
						var dv int
						switch {
						case d >= '0' && d <= '9':
							dv = int(d - '0')
						case d >= 'a' && d <= 'f':
							dv = int(d-'a') + 10
						case d >= 'A' && d <= 'F':
							dv = int(d-'A') + 10
						default:
							ok = false
						}
						hex = hex*16 + dv
					}
					if ok {
						val = hex
					}
				} else {
					dec := 0
					ok := true
					for k := 1; k < len(entRunes) && ok; k++ {
						dv, valid := digitValue(entRunes[k])
						if !valid {
							ok = false
							break
						}
						dec = dec*10 + dv
					}
					if ok {
						val = dec
					}
				}
				if val > 0 && val <= 0x10FFFF {
					out.WriteRune(rune(val))
					i = end
					continue
				}
			}
			out.WriteRune('&')
			continue
		}
		i = end
	}
	return out.String()
}

func hasPrefixRunes(s []rune, idx int, prefix string) bool {
	pr := []rune(prefix)
	if idx+len(pr) > len(s) {
		return false
	}
	for i, r := range pr {
		if s[idx+i] != r {
			return false
		}
	}
	return true
}

func indexRunes(s []rune, start int, needle string) int {
	nr := []rune(needle)
	if len(nr) == 0 {
		return start
	}
	limit := len(s) - len(nr)
	for i := start; i <= limit; i++ {
		if s[i] != nr[0] {
			continue
		}
		match := true
		for j := 1; j < len(nr); j++ {
			if s[i+j] != nr[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func indexRune(s []rune, start int, target rune) int {
	for i := start; i < len(s); i++ {
		if s[i] == target {
			return i
		}
	}
	return -1
}

func textOf(html []rune) string {
	var plain strings.Builder
	plain.Grow(len(html))
	i := 0
	for i < len(html) {
		if hasPrefixRunes(html, i, "<!--") {
			end := indexRunes(html, i+4, "-->")
			if end < 0 {
				i = len(html)
			} else {
				i = end + 3
			}
			continue
		}
		if html[i] == '<' {
			end := indexRune(html, i, '>')
			if end < 0 {
				break
			}
			if hasPrefixRunes(html, i, "<br") || hasPrefixRunes(html, i, "</p>") || hasPrefixRunes(html, i, "</div") {
				plain.WriteRune(' ')
			}
			i = end + 1
			continue
		}
		plain.WriteRune(html[i])
		i++
	}

	decoded := decodeEntities(plain.String())
	var collapsed strings.Builder
	collapsed.Grow(len(decoded))
	pendingSpace := false
	for _, r := range decoded {
		if isHTMLSpace(r) {
			pendingSpace = collapsed.Len() > 0
			continue
		}
		if pendingSpace {
			collapsed.WriteRune(' ')
			pendingSpace = false
		}
		collapsed.WriteRune(r)
	}
	return trimString(collapsed.String())
}

type tagInfo struct {
	name        string
	closing     bool
	selfClosing bool
	tagEnd      int
}

type elementRange struct {
	contentStart int
	contentEnd   int
	afterEnd     int
}

func isTagNameChar(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
		(r >= '0' && r <= '9') || r == '-' || r == ':'
}

func isNameBoundary(r rune) bool {
	return isHTMLSpace(r) || r == '>' || r == '/'
}

func isVoidTag(name string) bool {
	switch name {
	case "area", "base", "br", "col", "embed", "hr", "img",
		"input", "link", "meta", "param", "source", "track", "wbr":
		return true
	}
	return false
}

func readTagAt(html []rune, pos int) (tagInfo, bool) {
	var tag tagInfo
	if pos >= len(html) || html[pos] != '<' {
		return tag, false
	}
	idx := pos + 1
	if idx < len(html) && html[idx] == '/' {
		tag.closing = true
		idx++
	}
	nameStart := idx
	for idx < len(html) && isTagNameChar(html[idx]) {
		idx++
	}
	if idx == nameStart || idx >= len(html) || !isNameBoundary(html[idx]) {
		return tag, false
	}
	tag.name = string(html[nameStart:idx])
	end := indexRune(html, idx, '>')
	if end < 0 {
		return tag, false
	}
	tag.tagEnd = end
	tag.selfClosing = end > pos && html[end-1] == '/'
	return tag, true
}

func findElementEnd(html []rune, open tagInfo) (int, bool) {
	depth := 1
	pos := open.tagEnd + 1
	for pos < len(html) {
		next := indexRune(html, pos, '<')
		if next < 0 {
			return 0, false
		}
		if hasPrefixRunes(html, next, "<!--") {
			commentEnd := indexRunes(html, next+4, "-->")
			if commentEnd < 0 {
				return 0, false
			}
			pos = commentEnd + 3
			continue
		}
		tag, ok := readTagAt(html, next)
		if !ok {
			pos = next + 1
			continue
		}
		if tag.name == open.name {
			if tag.closing {
				depth--
				if depth == 0 {
					return tag.tagEnd + 1, true
				}
			} else if !tag.selfClosing {
				depth++
			}
		}
		pos = tag.tagEnd + 1
	}
	return 0, false
}

func skipIgnorable(html []rune, pos *int, limit int) {
	for *pos < limit {
		r := html[*pos]
		if isHTMLSpace(r) || isBidiMark(r) {
			*pos++
			continue
		}
		if hasPrefixRunes(html, *pos, "<!--") {
			end := indexRunes(html, *pos+4, "-->")
			if end < 0 || end >= limit {
				*pos = limit
			} else {
				*pos = end + 3
			}
			continue
		}
		break
	}
}

func nextSiblingElement(html []rune, pos int, name string, limit int) (elementRange, bool) {
	var rng elementRange
	for {
		skipIgnorable(html, &pos, limit)
		if pos >= limit || html[pos] != '<' {
			return rng, false
		}
		tag, ok := readTagAt(html, pos)
		if !ok || tag.closing {
			return rng, false
		}
		elementEnd := tag.tagEnd + 1
		if !tag.selfClosing && !isVoidTag(tag.name) {
			var found bool
			elementEnd, found = findElementEnd(html, tag)
			if !found {
				return rng, false
			}
		}
		if tag.name == name {
			rng.contentStart = tag.tagEnd + 1
			if tag.selfClosing || isVoidTag(tag.name) {
				rng.contentEnd = tag.tagEnd + 1
			} else {
				rng.contentEnd = elementEnd - len([]rune(tag.name)) - 3
			}
			rng.afterEnd = elementEnd
			return rng, true
		}
		pos = elementEnd
	}
}

func comparisonKey(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	pendingSpace := false
	for _, r := range text {
		if r == 0x200C {
			continue
		}
		if isHTMLSpace(r) || isBidiMark(r) {
			pendingSpace = b.Len() > 0
			continue
		}
		if pendingSpace {
			b.WriteRune(' ')
			pendingSpace = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

func findElementWithText(html []rune, name, label string) (int, bool) {
	key := comparisonKey(label)
	open := "<" + name
	openLen := len([]rune(open))
	pos := 0
	for {
		pos = indexRunes(html, pos, open)
		if pos < 0 {
			return 0, false
		}
		nameEnd := pos + openLen
		if nameEnd < len(html) && isNameBoundary(html[nameEnd]) {
			if tag, ok := readTagAt(html, pos); ok && !tag.closing {
				if elementEnd, ok := findElementEnd(html, tag); ok {
					tagNameLen := len([]rune(tag.name))
					if elementEnd >= tag.tagEnd+1+tagNameLen+3 {
						contentEnd := elementEnd - (tagNameLen + 3)
						txt := textOf(html[tag.tagEnd+1 : contentEnd])
						if comparisonKey(txt) == key {
							return elementEnd, true
						}
					}
				}
			}
		}
		pos = nameEnd
	}
}

func parseThreeNumbers(text string) (int, int, int, bool) {
	var values [3]int
	count := 0
	current := -1
	for _, r := range text {
		if d, ok := digitValue(r); ok {
			if current < 0 {
				current = d
			} else {
				current = current*10 + d
			}
			if current > 99999 {
				return 0, 0, 0, false
			}
			continue
		}
		if current >= 0 {
			if count >= 3 {
				return 0, 0, 0, false
			}
			values[count] = current
			count++
			current = -1
		}
	}
	if current >= 0 && count < 3 {
		values[count] = current
		count++
	}
	if count != 3 {
		return 0, 0, 0, false
	}
	return values[0], values[1], values[2], true
}

func monthNameFromLine(line string) string {
	tail := line
	if dash := strings.LastIndex(line, "-"); dash >= 0 {
		tail = line[dash+1:]
	}
	var name strings.Builder
	var token strings.Builder
	flush := func() {
		if token.Len() == 0 {
			return
		}
		s := token.String()
		numeric := false
		for _, r := range s {
			if _, ok := digitValue(r); ok {
				numeric = true
				break
			}
		}
		if !numeric {
			if name.Len() > 0 {
				name.WriteRune(' ')
			}
			name.WriteString(s)
		}
		token.Reset()
	}
	for _, r := range tail {
		if isHTMLSpace(r) || isBidiMark(r) {
			flush()
			continue
		}
		token.WriteRune(r)
	}
	flush()
	return name.String()
}

func stripTrailingBracket(text string) string {
	rs := trimRunes([]rune(text))
	if len(rs) < 2 || rs[len(rs)-1] != ']' {
		return string(rs)
	}
	depth := 0
	open := -1
	for i := len(rs) - 1; i >= 0; i-- {
		if rs[i] == ']' {
			depth++
		} else if rs[i] == '[' {
			depth--
			if depth == 0 {
				open = i
				break
			}
		}
	}
	if open < 0 {
		return string(rs)
	}
	return string(trimRunes(rs[:open]))
}

func hrefOf(tag string) string {
	hrefIdx := strings.Index(tag, `href="`)
	if hrefIdx < 0 {
		return ""
	}
	rest := tag[hrefIdx+6:]
	end := strings.IndexByte(rest, '"')
	if end < 0 {
		return ""
	}
	path := decodeEntities(rest[:end])
	if path == "" {
		return ""
	}
	if strings.HasPrefix(path, "https://") || strings.HasPrefix(path, "http://") {
		return path
	}
	return siteBase + path
}

func titleOf(html []rune, pos, limit int) string {
	skipIgnorable(html, &pos, limit)
	if pos >= limit {
		return ""
	}
	tag, ok := readTagAt(html, pos)
	if !ok || tag.closing || tag.name != "div" || tag.selfClosing {
		return ""
	}
	elementEnd, ok := findElementEnd(html, tag)
	if !ok {
		return ""
	}
	contentStart := tag.tagEnd + 1
	contentEnd := elementEnd - (len([]rune(tag.name)) + 3)
	textEnd := indexRune(html, contentStart, '<')
	if textEnd < 0 || textEnd > contentEnd {
		textEnd = contentEnd
	}
	txt := textOf(html[contentStart:textEnd])
	if txt != "" {
		return txt
	}
	return stripTrailingBracket(textOf(html[contentStart:contentEnd]))
}

func parseOccasions(html []rune) []Occasion {
	afterHeading, ok := findElementWithText(html, "h2", "مناسبت\u200Cهای امروز")
	if !ok {
		return nil
	}
	list, ok := nextSiblingElement(html, afterHeading, "div", len(html))
	if !ok {
		return nil
	}

	var holidays []Occasion
	var regular []Occasion
	pos := list.contentStart
	for pos < list.contentEnd {
		skipIgnorable(html, &pos, list.contentEnd)
		if pos >= list.contentEnd {
			break
		}
		if html[pos] != '<' {
			pos++
			continue
		}
		tag, ok := readTagAt(html, pos)
		if !ok {
			pos++
			continue
		}
		if tag.closing {
			break
		}
		elementEnd := tag.tagEnd + 1
		if !tag.selfClosing && !isVoidTag(tag.name) {
			var found bool
			elementEnd, found = findElementEnd(html, tag)
			if !found || elementEnd > list.contentEnd {
				break
			}
		}
		if tag.name == "div" || tag.name == "a" {
			openingTag := string(html[pos : tag.tagEnd+1])
			var occ Occasion
			occ.Holiday = strings.Contains(openingTag, "__holiday")
			if tag.name == "a" {
				occ.URL = hrefOf(openingTag)
			}
			occ.Text = titleOf(html, tag.tagEnd+1, elementEnd)
			if occ.Text != "" {
				if occ.Holiday {
					holidays = append(holidays, occ)
				} else {
					regular = append(regular, occ)
				}
			}
		}
		pos = elementEnd
	}
	if len(holidays) == 0 && len(regular) == 0 {
		return nil
	}
	out := make([]Occasion, 0, len(holidays)+len(regular))
	out = append(out, holidays...)
	out = append(out, regular...)
	return out
}

func parseThreeDates(html []rune, label string) (Date, string) {
	afterLabel, ok := findElementWithText(html, "p", label)
	if !ok {
		return Date{}, ""
	}
	numbers, ok := nextSiblingElement(html, afterLabel, "p", len(html))
	if !ok {
		return Date{}, ""
	}
	dateText := textOf(html[numbers.contentStart:numbers.contentEnd])
	var date Date
	if first, second, third, ok := parseThreeNumbers(dateText); ok &&
		first > 0 && second >= 1 && second <= 12 && third >= 1 && third <= 31 {
		date = Date{Year: first, Month: second, Day: third}
	}
	var monthName string
	if longLine, ok := nextSiblingElement(html, numbers.afterEnd, "p", len(html)); ok {
		monthName = monthNameFromLine(textOf(html[longLine.contentStart:longLine.contentEnd]))
	}
	return date, monthName
}

// ParseTodayPage parses the HTML of https://www.time.ir/today into a Snapshot.
func ParseTodayPage(htmlStr string, requested Date) (Snapshot, bool) {
	html := []rune(htmlStr)
	var snap Snapshot
	snap.Jalali, snap.JalaliMonthName = parseThreeDates(html, "تاریخ خورشیدی")
	snap.Gregorian, _ = parseThreeDates(html, "تاریخ میلادی")
	snap.Hijri, snap.HijriMonthName = parseThreeDates(html, "تاریخ قمری")

	if snap.Jalali.Year == 0 {
		snap.Jalali = requested
	}
	if snap.Gregorian.Year == 0 {
		return Snapshot{}, false
	}
	snap.Occasions = parseOccasions(html)
	snap.Holiday = strings.Contains(htmlStr, "__holiday")
	snap.Valid = true
	return snap, true
}

func fetchToday(requested Date) (Snapshot, bool) {
	body, ok := win32.WinHTTPGetHTTPS("www.time.ir", "/today", userAgent, headers, maxBodyBytes)
	if !ok || !utf8.Valid(body) {
		return Snapshot{}, false
	}
	return ParseTodayPage(string(body), requested)
}

func plausibleDate(d Date) bool {
	return d.Year > 0 && d.Month >= 1 && d.Month <= 12 && d.Day >= 1 && d.Day <= 31
}

func appendJSONString(b *strings.Builder, s string) {
	const hexDigits = "0123456789abcdef"
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 {
				b.WriteString(`\u00`)
				b.WriteByte(hexDigits[c>>4])
				b.WriteByte(hexDigits[c&0x0F])
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
}

func appendJSONDate(b *strings.Builder, d Date) {
	b.WriteString(`{"year": `)
	b.WriteString(strconv.Itoa(d.Year))
	b.WriteString(`, "month": `)
	b.WriteString(strconv.Itoa(d.Month))
	b.WriteString(`, "day": `)
	b.WriteString(strconv.Itoa(d.Day))
	b.WriteByte('}')
}

func encodeSnapshotJSON(s Snapshot) ([]byte, error) {
	var b strings.Builder
	b.Grow(512 + len(s.Occasions)*160)
	b.WriteString("{\n  \"version\": 1,\n  \"jalali\": ")
	appendJSONDate(&b, s.Jalali)
	b.WriteString(",\n  \"gregorian\": ")
	appendJSONDate(&b, s.Gregorian)
	b.WriteString(",\n  \"hijri\": ")
	appendJSONDate(&b, s.Hijri)
	b.WriteString(",\n  \"jalaliMonthName\": ")
	appendJSONString(&b, s.JalaliMonthName)
	b.WriteString(",\n  \"hijriMonthName\": ")
	appendJSONString(&b, s.HijriMonthName)
	b.WriteString(",\n  \"holiday\": ")
	if s.Holiday {
		b.WriteString("true")
	} else {
		b.WriteString("false")
	}
	b.WriteString(",\n  \"occasions\": [")
	for i, occ := range s.Occasions {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString("\n    {\"text\": ")
		appendJSONString(&b, occ.Text)
		b.WriteString(", \"url\": ")
		appendJSONString(&b, occ.URL)
		if occ.Holiday {
			b.WriteString(", \"holiday\": true")
		}
		b.WriteByte('}')
	}
	if len(s.Occasions) > 0 {
		b.WriteString("\n  ")
	}
	b.WriteString("]\n}\n")
	return []byte(b.String()), nil
}

type jsonReader struct {
	data []byte
	pos  int
}

func (r *jsonReader) skipSpace() {
	for r.pos < len(r.data) {
		switch r.data[r.pos] {
		case ' ', '\t', '\r', '\n':
			r.pos++
		default:
			return
		}
	}
}

func (r *jsonReader) expect(ch byte) bool {
	r.skipSpace()
	if r.pos >= len(r.data) || r.data[r.pos] != ch {
		return false
	}
	r.pos++
	return true
}

func (r *jsonReader) readHex4() (rune, bool) {
	if len(r.data)-r.pos < 4 {
		return 0, false
	}
	var v rune
	for i := 0; i < 4; i++ {
		c := r.data[r.pos]
		r.pos++
		var nib rune
		switch {
		case c >= '0' && c <= '9':
			nib = rune(c - '0')
		case c >= 'a' && c <= 'f':
			nib = rune(c-'a') + 10
		case c >= 'A' && c <= 'F':
			nib = rune(c-'A') + 10
		default:
			return 0, false
		}
		v = v*16 + nib
	}
	return v, true
}

func (r *jsonReader) readString() (string, bool) {
	if !r.expect('"') {
		return "", false
	}
	var b strings.Builder
	for r.pos < len(r.data) {
		c := r.data[r.pos]
		if c == '"' {
			r.pos++
			return b.String(), true
		}
		if c == '\\' {
			r.pos++
			if r.pos >= len(r.data) {
				return "", false
			}
			esc := r.data[r.pos]
			r.pos++
			switch esc {
			case '"', '\\', '/':
				b.WriteByte(esc)
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case 'u':
				cp, ok := r.readHex4()
				if !ok {
					return "", false
				}
				if utf16.IsSurrogate(cp) && len(r.data)-r.pos >= 6 && r.data[r.pos] == '\\' && r.data[r.pos+1] == 'u' {
					r.pos += 2
					low, ok := r.readHex4()
					if !ok {
						return "", false
					}
					cp = utf16.DecodeRune(cp, low)
				}
				b.WriteRune(cp)
			default:
				return "", false
			}
			continue
		}
		if c < 0x20 {
			return "", false
		}
		ru, sz := utf8.DecodeRune(r.data[r.pos:])
		if ru == utf8.RuneError && sz == 1 {
			return "", false
		}
		b.WriteRune(ru)
		r.pos += sz
	}
	return "", false
}

func (r *jsonReader) readInt() (int, bool) {
	r.skipSpace()
	neg := false
	if r.pos < len(r.data) && r.data[r.pos] == '-' {
		neg = true
		r.pos++
	}
	start := r.pos
	val := 0
	for r.pos < len(r.data) && r.data[r.pos] >= '0' && r.data[r.pos] <= '9' {
		val = val*10 + int(r.data[r.pos]-'0')
		if val > 100000000 {
			return 0, false
		}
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

func (r *jsonReader) readBool() (bool, bool) {
	r.skipSpace()
	if strings.HasPrefix(string(r.data[r.pos:]), "true") {
		r.pos += 4
		return true, true
	}
	if strings.HasPrefix(string(r.data[r.pos:]), "false") {
		r.pos += 5
		return false, true
	}
	return false, false
}

func (r *jsonReader) skipValue(depth int) bool {
	if depth > 8 {
		return false
	}
	r.skipSpace()
	if r.pos >= len(r.data) {
		return false
	}
	switch r.data[r.pos] {
	case '"':
		_, ok := r.readString()
		return ok
	case 't', 'f':
		_, ok := r.readBool()
		return ok
	case 'n':
		if strings.HasPrefix(string(r.data[r.pos:]), "null") {
			r.pos += 4
			return true
		}
		return false
	case '{':
		r.pos++
		r.skipSpace()
		if r.pos < len(r.data) && r.data[r.pos] == '}' {
			r.pos++
			return true
		}
		for {
			if _, ok := r.readString(); !ok || !r.expect(':') || !r.skipValue(depth+1) {
				return false
			}
			r.skipSpace()
			if r.pos >= len(r.data) {
				return false
			}
			if r.data[r.pos] == ',' {
				r.pos++
				continue
			}
			if r.data[r.pos] == '}' {
				r.pos++
				return true
			}
			return false
		}
	case '[':
		r.pos++
		r.skipSpace()
		if r.pos < len(r.data) && r.data[r.pos] == ']' {
			r.pos++
			return true
		}
		for {
			if !r.skipValue(depth + 1) {
				return false
			}
			r.skipSpace()
			if r.pos >= len(r.data) {
				return false
			}
			if r.data[r.pos] == ',' {
				r.pos++
				continue
			}
			if r.data[r.pos] == ']' {
				r.pos++
				return true
			}
			return false
		}
	default:
		_, ok := r.readInt()
		return ok
	}
}

func (r *jsonReader) readDate() (Date, bool) {
	if !r.expect('{') {
		return Date{}, false
	}
	var d Date
	var gotY, gotM, gotD bool
	r.skipSpace()
	if r.pos < len(r.data) && r.data[r.pos] == '}' {
		r.pos++
		return d, false
	}
	for {
		key, ok := r.readString()
		if !ok || !r.expect(':') {
			return Date{}, false
		}
		switch key {
		case "year":
			d.Year, ok = r.readInt()
			gotY = ok
		case "month":
			d.Month, ok = r.readInt()
			gotM = ok
		case "day":
			d.Day, ok = r.readInt()
			gotD = ok
		default:
			ok = r.skipValue(1)
		}
		if !ok {
			return Date{}, false
		}
		r.skipSpace()
		if r.pos >= len(r.data) {
			return Date{}, false
		}
		if r.data[r.pos] == ',' {
			r.pos++
			continue
		}
		if r.data[r.pos] == '}' {
			r.pos++
			return d, gotY && gotM && gotD
		}
		return Date{}, false
	}
}

func (r *jsonReader) readOccasions() ([]Occasion, bool) {
	if !r.expect('[') {
		return nil, false
	}
	r.skipSpace()
	if r.pos < len(r.data) && r.data[r.pos] == ']' {
		r.pos++
		return nil, true
	}
	var out []Occasion
	for {
		if !r.expect('{') {
			return nil, false
		}
		var occ Occasion
		var gotText, gotURL bool
		r.skipSpace()
		if r.pos < len(r.data) && r.data[r.pos] == '}' {
			return nil, false
		}
		for {
			key, ok := r.readString()
			if !ok || !r.expect(':') {
				return nil, false
			}
			switch key {
			case "text":
				occ.Text, ok = r.readString()
				gotText = ok
			case "url":
				occ.URL, ok = r.readString()
				gotURL = ok
			case "holiday":
				occ.Holiday, ok = r.readBool()
			default:
				ok = r.skipValue(1)
			}
			if !ok {
				return nil, false
			}
			r.skipSpace()
			if r.pos >= len(r.data) {
				return nil, false
			}
			if r.data[r.pos] == ',' {
				r.pos++
				continue
			}
			if r.data[r.pos] == '}' {
				r.pos++
				break
			}
			return nil, false
		}
		if !gotText || !gotURL {
			return nil, false
		}
		out = append(out, occ)
		r.skipSpace()
		if r.pos >= len(r.data) {
			return nil, false
		}
		if r.data[r.pos] == ',' {
			r.pos++
			continue
		}
		if r.data[r.pos] == ']' {
			r.pos++
			return out, true
		}
		return nil, false
	}
}

func decodeSnapshotJSON(data []byte) (Snapshot, bool) {
	r := jsonReader{data: data}
	if !r.expect('{') {
		return Snapshot{}, false
	}
	var snap Snapshot
	var gotJalali, gotGreg, gotHijri, gotJName, gotHName, gotHoliday, gotOccs bool
	r.skipSpace()
	if r.pos < len(r.data) && r.data[r.pos] == '}' {
		return Snapshot{}, false
	}
	for {
		key, ok := r.readString()
		if !ok || !r.expect(':') {
			return Snapshot{}, false
		}
		switch key {
		case "jalali":
			snap.Jalali, ok = r.readDate()
			gotJalali = ok
		case "gregorian":
			snap.Gregorian, ok = r.readDate()
			gotGreg = ok
		case "hijri":
			snap.Hijri, ok = r.readDate()
			gotHijri = ok
		case "jalaliMonthName":
			snap.JalaliMonthName, ok = r.readString()
			gotJName = ok
		case "hijriMonthName":
			snap.HijriMonthName, ok = r.readString()
			gotHName = ok
		case "holiday":
			snap.Holiday, ok = r.readBool()
			gotHoliday = ok
		case "occasions":
			snap.Occasions, ok = r.readOccasions()
			gotOccs = ok
		default:
			ok = r.skipValue(1)
		}
		if !ok {
			return Snapshot{}, false
		}
		r.skipSpace()
		if r.pos >= len(r.data) {
			return Snapshot{}, false
		}
		if r.data[r.pos] == ',' {
			r.pos++
			continue
		}
		if r.data[r.pos] == '}' {
			r.pos++
			break
		}
		return Snapshot{}, false
	}
	r.skipSpace()
	if r.pos != len(r.data) {
		return Snapshot{}, false
	}
	if !gotJalali || !gotGreg || !gotHijri || !gotJName || !gotHName || !gotHoliday || !gotOccs ||
		!plausibleDate(snap.Gregorian) {
		return Snapshot{}, false
	}
	snap.Valid = true
	return snap, true
}

func cacheFilePath() string {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" {
		return ""
	}
	dir := filepath.Join(localAppData, "Sezij")
	_ = os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, "today.json")
}

func writeCachedSnapshot(s Snapshot) {
	if !s.Valid {
		return
	}
	path := cacheFilePath()
	if path == "" {
		return
	}
	data, err := encodeSnapshotJSON(s)
	if err != nil || len(data) == 0 {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		_ = os.Remove(tmp)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}

// Service scrapes https://www.time.ir/today on a background goroutine for the
// three dates and the day's events, caching today's parsed result to disk.
type Service struct {
	mu          sync.Mutex
	cond        *sync.Cond
	wg          sync.WaitGroup
	started     bool
	stop        bool
	pending     bool
	busy        bool
	failures    int
	pendingDate Date
	lastAttempt uint64
	snapshot    Snapshot
}

func NewService() *Service {
	s := &Service{}
	s.cond = sync.NewCond(&s.mu)
	return s
}

func (s *Service) Start() {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.stop = false
	s.loadCachedDayLocked()
	s.wg.Add(1)
	s.mu.Unlock()

	go s.run()
}

func (s *Service) Stop() {
	s.mu.Lock()
	if !s.started || s.stop {
		s.mu.Unlock()
		return
	}
	s.stop = true
	s.cond.Broadcast()
	s.mu.Unlock()

	s.wg.Wait()

	s.mu.Lock()
	s.started = false
	s.mu.Unlock()
}

func (s *Service) loadCachedDayLocked() {
	gregorian := LocalGregorian()
	today := GregorianToJalali(gregorian.Year, gregorian.Month, gregorian.Day)
	if today.Year == 0 {
		return
	}
	path := cacheFilePath()
	if path == "" {
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() <= 0 || info.Size() > maxBodyBytes {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return
	}
	result, ok := decodeSnapshotJSON(data)
	if !ok {
		return
	}
	if !SameDate(result.Gregorian, gregorian) || !SameDate(result.Jalali, today) {
		return
	}
	s.snapshot = result
}

func (s *Service) run() {
	defer s.wg.Done()
	for {
		s.mu.Lock()
		for !s.stop && !s.pending {
			s.cond.Wait()
		}
		if s.stop {
			s.mu.Unlock()
			return
		}
		date := s.pendingDate
		s.pending = false
		s.busy = true
		s.lastAttempt = win32.GetTickCount64()
		s.mu.Unlock()

		result, ok := fetchToday(date)
		if ok {
			writeCachedSnapshot(result)
		}

		s.mu.Lock()
		s.busy = false
		if s.stop {
			s.mu.Unlock()
			return
		}
		if ok {
			s.snapshot = result
			s.failures = 0
		} else {
			s.failures++
		}
		s.mu.Unlock()
	}
}

func (s *Service) RequestToday() {
	gregorian := LocalGregorian()
	today := GregorianToJalali(gregorian.Year, gregorian.Month, gregorian.Day)
	if today.Year == 0 {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started || s.stop {
		return
	}
	if s.snapshot.Valid && SameDate(s.snapshot.Jalali, today) {
		return
	}
	if (s.pending || s.busy) && SameDate(s.pendingDate, today) {
		return
	}
	now := win32.GetTickCount64()
	retryDelayMs := uint64(60 * 1000)
	if s.failures > 0 {
		shift := s.failures - 1
		if shift > 5 {
			shift = 5
		}
		backoff := uint64(2000) << uint(shift)
		if backoff < retryDelayMs {
			retryDelayMs = backoff
		}
	}
	if s.lastAttempt != 0 && now-s.lastAttempt < retryDelayMs {
		return
	}
	s.pendingDate = today
	s.pending = true
	s.cond.Signal()
}

func (s *Service) ForceRefresh() {
	gregorian := LocalGregorian()
	today := GregorianToJalali(gregorian.Year, gregorian.Month, gregorian.Day)
	if today.Year == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started || s.stop {
		return
	}
	if (s.pending || s.busy) && SameDate(s.pendingDate, today) {
		return
	}
	s.pendingDate = today
	s.pending = true
	s.cond.Signal()
}

func (s *Service) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := s.snapshot
	if len(snap.Occasions) > 0 {
		snap.Occasions = append([]Occasion(nil), snap.Occasions...)
	}
	return snap
}

func (s *Service) IsPending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pending || s.busy
}
