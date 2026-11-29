package calendar

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"sezij/internal/win32"
)

type DayOccasions struct {
	Occasions []Occasion
	Holiday   bool
}

type YearEvents struct {
	Year int
	Days map[int]DayOccasions // key = month*100 + day
}

func dayKey(month, day int) int {
	return month*100 + day
}

func yearEventsCachePath(year int) string {
	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" || year <= 0 {
		return ""
	}
	dir := filepath.Join(localAppData, "Sezij")
	_ = os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, "year-"+strconv.Itoa(year)+".json")
}

func extractDayNumberFromSpan(text string) (int, bool) {
	cur := -1
	for _, r := range text {
		if d, ok := digitValue(r); ok {
			if cur < 0 {
				cur = d
			} else {
				cur = cur*10 + d
			}
		} else if cur >= 0 {
			if cur >= 1 && cur <= 31 {
				return cur, true
			}
			cur = -1
		}
	}
	if cur >= 1 && cur <= 31 {
		return cur, true
	}
	return 0, false
}

// readEscapedJSString reads a string literal inside a JS-escaped JSON payload
// (where quotes are \" and backslashes are \\) starting right after the opening
// quote. Returns the unescaped string and the index right after the closing quote.
func readEscapedJSString(s string, start int, escaped bool) (string, int, bool) {
	var b strings.Builder
	i := start
	for i < len(s) {
		if escaped {
			if i+1 < len(s) && s[i] == '\\' && s[i+1] == '"' {
				return b.String(), i + 2, true
			}
			if s[i] == '\\' && i+1 < len(s) {
				next := s[i+1]
				if next == '\\' && i+2 < len(s) {
					esc := s[i+2]
					switch esc {
					case '"', '\\', '/':
						b.WriteByte(esc)
						i += 3
						continue
					case 'n':
						b.WriteByte('\n')
						i += 3
						continue
					case 'r':
						b.WriteByte('\r')
						i += 3
						continue
					case 't':
						b.WriteByte('\t')
						i += 3
						continue
					}
				}
			}
		} else {
			if s[i] == '"' {
				return b.String(), i + 1, true
			}
			if s[i] == '\\' && i+1 < len(s) {
				esc := s[i+1]
				switch esc {
				case '"', '\\', '/':
					b.WriteByte(esc)
					i += 2
					continue
				case 'n':
					b.WriteByte('\n')
					i += 2
					continue
				case 'r':
					b.WriteByte('\r')
					i += 2
					continue
				case 't':
					b.WriteByte('\t')
					i += 2
					continue
				}
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return "", i, false
}

func scanIntField(chunk, key string) (int, bool) {
	idx := strings.Index(chunk, key)
	if idx < 0 {
		return 0, false
	}
	p := idx + len(key)
	for p < len(chunk) && (chunk[p] == ' ' || chunk[p] == '\t') {
		p++
	}
	val := 0
	digits := 0
	for p < len(chunk) && chunk[p] >= '0' && chunk[p] <= '9' {
		val = val*10 + int(chunk[p]-'0')
		digits++
		p++
	}
	if digits == 0 {
		return 0, false
	}
	return val, true
}

// extractRSCEventURLs extracts event detail URLs from Next.js RSC payloads
// embedded in time.ir/event-year when SSR HTML renders <div> instead of <a>.
func extractRSCEventURLs(htmlStr string) (byDayTitle map[string]string, byTitle map[string]string) {
	byDayTitle = make(map[string]string)
	byTitle = make(map[string]string)

	for _, escaped := range []bool{true, false} {
		idPrefix := `\"id\":`
		titlePrefix := `,\"title\":\"`
		bodyPrefix := `,\"body\":\"`
		monthKey := `\"jalali_month\":`
		dayKeyStr := `\"jalali_day\":`
		mediaKey := `\"media\":`
		objEndKey := `\"object_name\":\"event\"`
		if !escaped {
			idPrefix = `"id":`
			titlePrefix = `,"title":"`
			bodyPrefix = `,"body":"`
			monthKey = `"jalali_month":`
			dayKeyStr = `"jalali_day":`
			mediaKey = `"media":`
			objEndKey = `"object_name":"event"`
		}

		pos := 0
		for pos < len(htmlStr) {
			idx := strings.Index(htmlStr[pos:], idPrefix)
			if idx < 0 {
				break
			}
			p := pos + idx + len(idPrefix)
			id := 0
			digits := 0
			for p < len(htmlStr) && htmlStr[p] >= '0' && htmlStr[p] <= '9' {
				id = id*10 + int(htmlStr[p]-'0')
				digits++
				p++
			}
			if digits == 0 || id <= 0 || !strings.HasPrefix(htmlStr[p:], titlePrefix) {
				pos = pos + idx + len(idPrefix)
				continue
			}
			p += len(titlePrefix)
			title, nextP, ok := readEscapedJSString(htmlStr, p, escaped)
			if !ok || !strings.HasPrefix(htmlStr[nextP:], bodyPrefix) {
				pos = p
				continue
			}
			p = nextP + len(bodyPrefix)
			body, afterBody, ok := readEscapedJSString(htmlStr, p, escaped)
			if !ok {
				pos = p
				continue
			}

			tailEnd := afterBody + 900
			if tailEnd > len(htmlStr) {
				tailEnd = len(htmlStr)
			}
			tail := htmlStr[afterBody:tailEnd]
			if objEnd := strings.Index(tail, objEndKey); objEnd >= 0 {
				tail = tail[:objEnd+len(objEndKey)]
			}

			hasMedia := false
			if mIdx := strings.Index(tail, mediaKey); mIdx >= 0 {
				mRest := strings.TrimSpace(tail[mIdx+len(mediaKey):])
				if len(mRest) > 0 && mRest[0] == '{' {
					hasMedia = true
				}
			}

			hasArticle := (body != "" && !strings.HasPrefix(body, "http")) || hasMedia
			if hasArticle {
				normTitle := trimString(title)
				if normTitle != "" {
					evURL := siteBase + "/event/detail/" + strconv.Itoa(id)
					byTitle[normTitle] = evURL
					jMonth, mOk := scanIntField(tail, monthKey)
					jDay, dOk := scanIntField(tail, dayKeyStr)
					if mOk && dOk && jMonth >= 1 && jMonth <= 12 && jDay >= 1 && jDay <= 31 {
						byDayTitle[strconv.Itoa(dayKey(jMonth, jDay))+"|"+normTitle] = evURL
					}
				}
			}
			pos = afterBody
		}
	}
	return byDayTitle, byTitle
}

// ParseYearEventsPage parses https://www.time.ir/event-year into a map of
// (month*100 + day) -> DayOccasions without relying on hashed CSS class names.
func ParseYearEventsPage(htmlStr string, jalaliYear int) (YearEvents, bool) {
	rscByDayTitle, rscByTitle := extractRSCEventURLs(htmlStr)
	html := []rune(htmlStr)
	ye := YearEvents{
		Year: jalaliYear,
		Days: make(map[int]DayOccasions),
	}

	foundAnyMonth := false
	for month := 1; month <= 12; month++ {
		heading := "مناسبت\u200Cهای ماه " + JalaliMonthName(month)
		afterH2, ok := findElementWithText(html, "h2", heading)
		if !ok {
			continue
		}
		foundAnyMonth = true
		list, ok := nextSiblingElement(html, afterH2, "div", len(html))
		if !ok {
			continue
		}

		// Walk inside list.contentStart..list.contentEnd: find the container div or items directly.
		pos := list.contentStart
		// Unwrap single inner container div if present.
		var inner elementRange
		if sib, sok := nextSiblingElement(html, pos, "div", list.contentEnd); sok {
			// Check if this div contains child divs/links (container) or spans (direct item).
			if _, _, hasSpan := findTagOpen(html, sib.contentStart, sib.contentEnd, "span"); hasSpan {
				// If it has a child div, it's a wrapper container.
				if _, _, hasDiv := findTagOpen(html, sib.contentStart, sib.contentEnd, "div"); hasDiv {
					inner = sib
					pos = inner.contentStart
					list.contentEnd = inner.contentEnd
				}
			}
		}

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
				opening := string(html[pos : tag.tagEnd+1])
				isHoliday := strings.Contains(opening, "__holiday")
				url := ""
				if tag.name == "a" {
					url = hrefOf(opening)
				}

				var span1, span2 elementRange
				if s1, ok1 := nextSiblingElement(html, tag.tagEnd+1, "span", elementEnd); ok1 {
					span1 = s1
					if s2, ok2 := nextSiblingElement(html, span1.afterEnd, "span", elementEnd); ok2 {
						span2 = s2
					}
				}
				if span1.afterEnd > 0 && span2.afterEnd > 0 {
					dayText := textOf(html[span1.contentStart:span1.contentEnd])
					evText := trimString(textOf(html[span2.contentStart:span2.contentEnd]))
					if day, dok := extractDayNumberFromSpan(dayText); dok && evText != "" {
						k := dayKey(month, day)
						if url == "" {
							if u, ok := rscByDayTitle[strconv.Itoa(k)+"|"+evText]; ok {
								url = u
							} else if u, ok := rscByTitle[evText]; ok {
								url = u
							}
						}
						entry := ye.Days[k]
						if isHoliday {
							entry.Holiday = true
						}
						entry.Occasions = append(entry.Occasions, Occasion{
							Text:    evText,
							URL:     url,
							Holiday: isHoliday,
						})
						ye.Days[k] = entry
					}
				}
			}
			pos = elementEnd
		}
	}

	return ye, foundAnyMonth && len(ye.Days) > 0
}

const yearEventsCacheVersion = 2

func encodeYearEventsJSON(ye YearEvents) []byte {
	var b strings.Builder
	b.Grow(4096)
	b.WriteString("{\n  \"version\": ")
	b.WriteString(strconv.Itoa(yearEventsCacheVersion))
	b.WriteString(",\n  \"year\": ")
	b.WriteString(strconv.Itoa(ye.Year))
	b.WriteString(",\n  \"days\": [")
	first := true
	for m := 1; m <= 12; m++ {
		for d := 1; d <= 31; d++ {
			entry, ok := ye.Days[dayKey(m, d)]
			if !ok || (len(entry.Occasions) == 0 && !entry.Holiday) {
				continue
			}
			if !first {
				b.WriteByte(',')
			}
			first = false
			b.WriteString("\n    {\"m\": ")
			b.WriteString(strconv.Itoa(m))
			b.WriteString(", \"d\": ")
			b.WriteString(strconv.Itoa(d))
			b.WriteString(", \"h\": ")
			if entry.Holiday {
				b.WriteString("true")
			} else {
				b.WriteString("false")
			}
			b.WriteString(", \"o\": [")
			for i, occ := range entry.Occasions {
				if i > 0 {
					b.WriteByte(',')
				}
				b.WriteString("{\"t\": ")
				appendJSONString(&b, occ.Text)
				b.WriteString(", \"u\": ")
				appendJSONString(&b, occ.URL)
				if occ.Holiday {
					b.WriteString(", \"h\": true")
				}
				b.WriteByte('}')
			}
			b.WriteString("]}")
		}
	}
	b.WriteString("\n  ]\n}\n")
	return []byte(b.String())
}

func decodeYearEventsJSON(data []byte) (YearEvents, bool) {
	r := jsonReader{data: data}
	if !r.expect('{') {
		return YearEvents{}, false
	}
	ye := YearEvents{Days: make(map[int]DayOccasions)}
	version := 0
	r.skipSpace()
	if r.pos < len(r.data) && r.data[r.pos] == '}' {
		return YearEvents{}, false
	}
	for {
		key, ok := r.readString()
		if !ok || !r.expect(':') {
			return YearEvents{}, false
		}
		switch key {
		case "version":
			version, ok = r.readInt()
		case "year":
			ye.Year, ok = r.readInt()
		case "days":
			if !r.expect('[') {
				return YearEvents{}, false
			}
			r.skipSpace()
			if r.pos < len(r.data) && r.data[r.pos] == ']' {
				r.pos++
				ok = true
				break
			}
			for {
				if !r.expect('{') {
					return YearEvents{}, false
				}
				var m, d int
				var entry DayOccasions
				for {
					dk, dok := r.readString()
					if !dok || !r.expect(':') {
						return YearEvents{}, false
					}
					switch dk {
					case "m":
						m, dok = r.readInt()
					case "d":
						d, dok = r.readInt()
					case "h":
						entry.Holiday, dok = r.readBool()
					case "o":
						if !r.expect('[') {
							return YearEvents{}, false
						}
						r.skipSpace()
						if r.pos < len(r.data) && r.data[r.pos] == ']' {
							r.pos++
							dok = true
							break
						}
						for {
							if !r.expect('{') {
								return YearEvents{}, false
							}
							var occ Occasion
							for {
								okKey, ook := r.readString()
								if !ook || !r.expect(':') {
									return YearEvents{}, false
								}
								switch okKey {
								case "t":
									occ.Text, ook = r.readString()
								case "u":
									occ.URL, ook = r.readString()
								case "h":
									occ.Holiday, ook = r.readBool()
								default:
									ook = r.skipValue(1)
								}
								if !ook {
									return YearEvents{}, false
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
								return YearEvents{}, false
							}
							if occ.Text != "" {
								entry.Occasions = append(entry.Occasions, occ)
							}
							r.skipSpace()
							if r.pos < len(r.data) && r.data[r.pos] == ',' {
								r.pos++
								continue
							}
							if r.pos < len(r.data) && r.data[r.pos] == ']' {
								r.pos++
								dok = true
								break
							}
							return YearEvents{}, false
						}
					default:
						dok = r.skipValue(1)
					}
					if !dok {
						return YearEvents{}, false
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
					return YearEvents{}, false
				}
				if m >= 1 && m <= 12 && d >= 1 && d <= 31 {
					ye.Days[dayKey(m, d)] = entry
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
				return YearEvents{}, false
			}
		default:
			ok = r.skipValue(1)
		}
		if !ok {
			return YearEvents{}, false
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
		return YearEvents{}, false
	}
	return ye, version >= yearEventsCacheVersion && ye.Year > 0 && len(ye.Days) > 0
}

// YearEventsService manages permanent caching & background fetching of the
// Jalali year's occasions from https://www.time.ir/event-year.
type YearEventsService struct {
	mu      sync.Mutex
	years   map[int]YearEvents
	pending map[int]bool
	failed  map[int]bool
}

func NewYearEventsService() *YearEventsService {
	return &YearEventsService{
		years:   make(map[int]YearEvents),
		pending: make(map[int]bool),
		failed:  make(map[int]bool),
	}
}

func (s *YearEventsService) EnsureLoaded(jalaliYear int) {
	if jalaliYear <= 0 {
		return
	}
	s.mu.Lock()
	if _, ok := s.years[jalaliYear]; ok {
		s.mu.Unlock()
		return
	}
	if path := yearEventsCachePath(jalaliYear); path != "" {
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			if ye, dok := decodeYearEventsJSON(data); dok {
				s.years[jalaliYear] = ye
				s.mu.Unlock()
				return
			}
		}
	}
	if s.pending[jalaliYear] || s.failed[jalaliYear] {
		s.mu.Unlock()
		return
	}
	s.pending[jalaliYear] = true
	s.mu.Unlock()

	go s.fetchYear(jalaliYear)
}

func (s *YearEventsService) ForceRefresh(jalaliYear int) {
	if jalaliYear <= 0 {
		return
	}
	s.mu.Lock()
	if s.pending[jalaliYear] {
		s.mu.Unlock()
		return
	}
	s.failed[jalaliYear] = false
	s.pending[jalaliYear] = true
	s.mu.Unlock()
	go s.fetchYear(jalaliYear)
}

func (s *YearEventsService) fetchYear(jalaliYear int) {
	body, ok := win32.WinHTTPGetHTTPS("www.time.ir", "/event-year", userAgent, headers, maxBodyBytes)
	var parsed YearEvents
	var pok bool
	if ok && utf8.Valid(body) {
		parsed, pok = ParseYearEventsPage(string(body), jalaliYear)
	}
	if pok {
		if path := yearEventsCachePath(jalaliYear); path != "" {
			data := encodeYearEventsJSON(parsed)
			tmp := path + ".tmp"
			if os.WriteFile(tmp, data, 0o644) == nil {
				_ = os.Rename(tmp, path)
			} else {
				_ = os.Remove(tmp)
			}
		}
	}

	s.mu.Lock()
	s.pending[jalaliYear] = false
	if pok {
		s.years[jalaliYear] = parsed
		s.failed[jalaliYear] = false
	} else {
		s.failed[jalaliYear] = true
	}
	s.mu.Unlock()
}

func (s *YearEventsService) GetDay(jalaliDate Date) (occasions []Occasion, holiday bool, loaded bool, pending bool, failed bool) {
	if jalaliDate.Year <= 0 {
		return nil, false, false, false, false
	}
	s.EnsureLoaded(jalaliDate.Year)

	s.mu.Lock()
	defer s.mu.Unlock()
	ye, ok := s.years[jalaliDate.Year]
	if ok {
		entry := ye.Days[dayKey(jalaliDate.Month, jalaliDate.Day)]
		if len(entry.Occasions) > 0 {
			occasions = append([]Occasion(nil), entry.Occasions...)
		}
		return occasions, entry.Holiday, true, s.pending[jalaliDate.Year], false
	}
	return nil, false, false, s.pending[jalaliDate.Year], s.failed[jalaliDate.Year]
}
