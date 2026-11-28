package calendar

import (
	"sort"
	"strconv"
	"strings"

	"sezji/internal/win32"
)

type CalendarSystem uint8

const (
	CalendarSystemUnknown CalendarSystem = iota
	CalendarSystemGregorian
	CalendarSystemJalali
)

// IsJalaliLeap returns true if the given Jalali year is a leap year under the
// arithmetic 33-year cycle used by GregorianToJalali.
func IsJalaliLeap(year int) bool {
	if year < 1 {
		return false
	}
	g := JalaliToGregorian(year, 12, 30)
	if g.Year == 0 {
		return false
	}
	back := GregorianToJalali(g.Year, g.Month, g.Day)
	return back.Year == year && back.Month == 12 && back.Day == 30
}

func DaysInGregorianMonth(year, month int) int {
	if month < 1 || month > 12 {
		return 0
	}
	if month == 2 && isGregorianLeap(year) {
		return 29
	}
	return gregorianMonthDays[month-1]
}

func DaysInJalaliMonth(year, month int) int {
	if month < 1 || month > 12 {
		return 0
	}
	if month <= 6 {
		return 31
	}
	if month <= 11 {
		return 30
	}
	if IsJalaliLeap(year) {
		return 30
	}
	return 29
}

// JalaliToGregorian converts a Jalali (Solar Hijri) date to Gregorian.
func JalaliToGregorian(year, month, day int) Date {
	if year < 979 || year > 3178 || month < 1 || month > 12 || day < 1 || day > 31 {
		return Date{}
	}
	jy := year - 979
	jm := month - 1
	jd := day - 1

	jDayNo := 365*jy + (jy/33)*8 + ((jy%33)+3)/4
	for i := 0; i < jm; i++ {
		jDayNo += jalaliMonthDays[i]
	}
	jDayNo += jd

	gDayNo := jDayNo + 79
	gy := 1600 + 400*(gDayNo/146097)
	gDayNo %= 146097

	leap := true
	if gDayNo >= 36525 {
		gDayNo--
		gy += 100 * (gDayNo / 36524)
		gDayNo %= 36524
		if gDayNo >= 365 {
			gDayNo++
		} else {
			leap = false
		}
	}
	gy += 4 * (gDayNo / 1461)
	gDayNo %= 1461
	if gDayNo >= 366 {
		leap = false
		gDayNo--
		gy += gDayNo / 365
		gDayNo %= 365
	}

	gm := 0
	for {
		md := gregorianMonthDays[gm]
		if gm == 1 && leap {
			md = 29
		}
		if gDayNo < md {
			break
		}
		gDayNo -= md
		gm++
	}
	return Date{Year: gy, Month: gm + 1, Day: gDayNo + 1}
}

func prevMonth(year, month int) (int, int) {
	if month <= 1 {
		return year - 1, 12
	}
	return year, month - 1
}

func nextMonth(year, month int) (int, int) {
	if month >= 12 {
		return year + 1, 1
	}
	return year, month + 1
}

var englishMonthNames = [12]string{
	"january", "february", "march", "april", "may", "june",
	"july", "august", "september", "october", "november", "december",
}

var englishShortMonths = [12]string{
	"Jan", "Feb", "Mar", "Apr", "May", "Jun",
	"Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
}

func parseHeaderNumber(text string) (int, bool) {
	cur := -1
	best := 0
	for _, r := range text {
		if d, ok := digitValue(r); ok {
			if cur < 0 {
				cur = d
			} else {
				cur = cur*10 + d
			}
		} else if cur >= 0 {
			if cur >= 1000 && cur <= 9999 {
				best = cur
			}
			cur = -1
		}
	}
	if cur >= 1000 && cur <= 9999 {
		best = cur
	}
	return best, best >= 1000
}

// ParseCalendarHeader parses the Windows CalendarView HeaderButton text
// (e.g. "November 2026", "نوامبر 2026", "آذر ۱۴۰۵") into its calendar system,
// year, and 1-based month.
func ParseCalendarHeader(header string) (CalendarSystem, int, int, bool) {
	year, ok := parseHeaderNumber(header)
	if !ok {
		return CalendarSystemUnknown, 0, 0, false
	}
	lower := strings.ToLower(header)
	key := comparisonKey(header)

	for i, name := range englishMonthNames {
		if strings.Contains(lower, name) {
			return CalendarSystemGregorian, year, i + 1, true
		}
	}
	for i, name := range gregorianMonthNames {
		if strings.Contains(key, comparisonKey(name)) {
			return CalendarSystemGregorian, year, i + 1, true
		}
	}
	for i, name := range jalaliMonthNames {
		if strings.Contains(key, comparisonKey(name)) {
			return CalendarSystemJalali, year, i + 1, true
		}
	}
	return CalendarSystemUnknown, 0, 0, false
}

// RawFlyoutCell represents a single visible CalendarViewDayItem from UIA.
type RawFlyoutCell struct {
	Rect win32.RECT
	Name string
}

// ResolvedFlyoutCell is a day cell with both Gregorian and Jalali dates resolved.
type ResolvedFlyoutCell struct {
	Rect         win32.RECT
	Gregorian    Date
	Jalali       Date
	PrimaryLabel string // Secondary number to draw in the cell corner
	IsMainMonth  bool
	IsFriday     bool
	IsMonthStart bool
}

// ResolvedCalendarFlyout holds everything the companion monthly calendar card
// needs to dock beside Windows 11's Calendar Flyout and render both Jalali and
// Gregorian dates for the displayed month.
type ResolvedCalendarFlyout struct {
	FlyoutRect   win32.RECT
	CalendarRect win32.RECT
	MonitorRect  win32.RECT
	HeaderRect   win32.RECT
	System       CalendarSystem
	Year         int
	Month        int
	HeaderTitle  string // Primary Jalali month/year header (e.g. "آبان – آذر ۱۴۰۵")
	HeaderSub    string // Gregorian month/year subtitle (e.g. "November 2026")
	DPI          uint32
	Cells        []ResolvedFlyoutCell
}

// BuildMonthlyCalendarCells generates the full 7-column Persian week grid
// (Saturday..Friday) for the Jalali month containing the midpoint of the
// displayed Windows calendar month, or directly for (year, month) when Jalali.
func BuildMonthlyCalendarCells(sys CalendarSystem, year, month int) (jalYear, jalMonth int, headerTitle, headerSub string, cells []ResolvedFlyoutCell) {
	if sys == CalendarSystemJalali {
		jalYear, jalMonth = year, month
	} else {
		// Pick the Jalali month of the displayed Gregorian month's 15th day (or today if same month).
		refDay := 15
		today := LocalGregorian()
		if today.Year == year && today.Month == month {
			refDay = today.Day
		}
		j := GregorianToJalali(year, month, refDay)
		if j.Year == 0 {
			return 0, 0, "", "", nil
		}
		jalYear, jalMonth = j.Year, j.Month
	}

	daysInMonth := DaysInJalaliMonth(jalYear, jalMonth)
	if daysInMonth == 0 {
		return 0, 0, "", "", nil
	}

	firstGreg := JalaliToGregorian(jalYear, jalMonth, 1)
	// Persian week starts on Saturday (Sakamoto dayOfWeek == 6 -> col 0; Sunday 0 -> col 1; ... Friday 5 -> col 6).
	firstCol := (dayOfWeek(firstGreg) + 1) % 7

	prevY, prevM := prevMonth(jalYear, jalMonth)
	prevDays := DaysInJalaliMonth(prevY, prevM)
	nextY, nextM := nextMonth(jalYear, jalMonth)

	totalSlots := firstCol + daysInMonth
	rows := (totalSlots + 6) / 7
	totalCells := rows * 7

	out := make([]ResolvedFlyoutCell, 0, totalCells)
	for i := 0; i < totalCells; i++ {
		var jy, jm, jd int
		isMain := true
		if i < firstCol {
			jy, jm, jd = prevY, prevM, prevDays-(firstCol-1-i)
			isMain = false
		} else if i-firstCol < daysInMonth {
			jy, jm, jd = jalYear, jalMonth, i-firstCol+1
		} else {
			jy, jm, jd = nextY, nextM, i-firstCol-daysInMonth+1
			isMain = false
		}
		g := JalaliToGregorian(jy, jm, jd)
		out = append(out, ResolvedFlyoutCell{
			Gregorian:    g,
			Jalali:       Date{Year: jy, Month: jm, Day: jd},
			PrimaryLabel: ToPersianDigits(strconv.Itoa(jd)),
			IsMainMonth:  isMain,
			IsFriday:     dayOfWeek(g) == 5,
			IsMonthStart: g.Day == 1,
		})
	}

	headerTitle = JalaliMonthName(jalMonth) + " " + ToPersianDigits(strconv.Itoa(jalYear))
	headerSub = FormatSecondaryMonthHeader(CalendarSystemJalali, jalYear, jalMonth)
	return jalYear, jalMonth, headerTitle, headerSub, out
}

func extractDayFromCellName(name string) (int, bool) {
	// Extract all numeric runs; pick the first run in [1..31] (ignoring 4-digit years).
	cur := -1
	for _, r := range name {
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

// FormatSecondaryMonthHeader formats the corresponding secondary calendar month
// and year span for the displayed primary month (e.g. "آبان – آذر ۱۴۰۵" when
// Windows displays "November 2026", or "Nov – Dec 2026" when Windows displays "آذر ۱۴۰۵").
func FormatSecondaryMonthHeader(sys CalendarSystem, year, month int) string {
	switch sys {
	case CalendarSystemGregorian:
		days := DaysInGregorianMonth(year, month)
		if days == 0 {
			return ""
		}
		startJ := GregorianToJalali(year, month, 1)
		endJ := GregorianToJalali(year, month, days)
		if startJ.Year == 0 || endJ.Year == 0 {
			return ""
		}
		m1 := JalaliMonthName(startJ.Month)
		m2 := JalaliMonthName(endJ.Month)
		y1 := ToPersianDigits(strconv.Itoa(startJ.Year))
		y2 := ToPersianDigits(strconv.Itoa(endJ.Year))
		if startJ.Year == endJ.Year {
			if startJ.Month == endJ.Month {
				return m1 + " " + y1
			}
			return m1 + " – " + m2 + " " + y1
		}
		return m1 + " " + y1 + " – " + m2 + " " + y2

	case CalendarSystemJalali:
		days := DaysInJalaliMonth(year, month)
		if days == 0 {
			return ""
		}
		startG := JalaliToGregorian(year, month, 1)
		endG := JalaliToGregorian(year, month, days)
		if startG.Year == 0 || endG.Year == 0 {
			return ""
		}
		m1 := englishShortMonths[startG.Month-1]
		m2 := englishShortMonths[endG.Month-1]
		y1 := strconv.Itoa(startG.Year)
		y2 := strconv.Itoa(endG.Year)
		if startG.Year == endG.Year {
			if startG.Month == endG.Month {
				return m1 + " " + y1
			}
			return m1 + " – " + m2 + " " + y1
		}
		return m1 + " " + y1 + " – " + m2 + " " + y2
	}
	return ""
}

// ResolveFlyoutGrid maps visible Windows CalendarView day cells to their exact
// Gregorian & Jalali dates based on the displayed header month/year.
func ResolveFlyoutGrid(sys CalendarSystem, year, month int, raw []RawFlyoutCell) []ResolvedFlyoutCell {
	if sys == CalendarSystemUnknown || len(raw) == 0 {
		return nil
	}

	type parsedCell struct {
		rect win32.RECT
		day  int
	}
	cells := make([]parsedCell, 0, len(raw))
	for _, r := range raw {
		d, ok := extractDayFromCellName(r.Name)
		if !ok {
			continue
		}
		cells = append(cells, parsedCell{rect: r.Rect, day: d})
	}
	if len(cells) == 0 {
		return nil
	}

	// Sort in reading order: row by row (tolerance 12px), then left-to-right.
	sort.Slice(cells, func(i, j int) bool {
		dy := cells[i].rect.Top - cells[j].rect.Top
		if dy < -12 || dy > 12 {
			return cells[i].rect.Top < cells[j].rect.Top
		}
		return cells[i].rect.Left < cells[j].rect.Left
	})

	// Find the index where day 1 of the displayed month starts (first '1' in first 14 cells).
	firstOneIdx := -1
	searchLimit := len(cells)
	if searchLimit > 14 {
		searchLimit = 14
	}
	for i := 0; i < searchLimit; i++ {
		if cells[i].day == 1 {
			firstOneIdx = i
			break
		}
	}

	// Find the index where the next month starts (first '1' after firstOneIdx).
	secondOneIdx := len(cells)
	if firstOneIdx >= 0 {
		for i := firstOneIdx + 1; i < len(cells); i++ {
			if cells[i].day == 1 {
				secondOneIdx = i
				break
			}
		}
	} else {
		// Fallback if scrolled so day 1 isn't visible: treat monotonic runs.
		for i := 1; i < len(cells); i++ {
			if cells[i].day < cells[i-1].day {
				secondOneIdx = i
				break
			}
		}
	}

	prevY, prevM := prevMonth(year, month)
	nextY, nextM := nextMonth(year, month)

	out := make([]ResolvedFlyoutCell, 0, len(cells))
	for i, c := range cells {
		cy, cm := year, month
		isMain := true
		if firstOneIdx > 0 && i < firstOneIdx {
			cy, cm = prevY, prevM
			isMain = false
		} else if i >= secondOneIdx {
			cy, cm = nextY, nextM
			isMain = false
		}

		var greg, jal Date
		var label string
		var isMonthStart bool
		if sys == CalendarSystemGregorian {
			greg = Date{Year: cy, Month: cm, Day: c.day}
			jal = GregorianToJalali(greg.Year, greg.Month, greg.Day)
			if jal.Year == 0 {
				continue
			}
			label = ToPersianDigits(strconv.Itoa(jal.Day))
			isMonthStart = jal.Day == 1
		} else {
			jal = Date{Year: cy, Month: cm, Day: c.day}
			greg = JalaliToGregorian(jal.Year, jal.Month, jal.Day)
			if greg.Year == 0 {
				continue
			}
			label = strconv.Itoa(greg.Day)
			isMonthStart = greg.Day == 1
		}

		out = append(out, ResolvedFlyoutCell{
			Rect:         c.rect,
			Gregorian:    greg,
			Jalali:       jal,
			PrimaryLabel: label,
			IsMainMonth:  isMain,
			IsFriday:     dayOfWeek(greg) == 5,
			IsMonthStart: isMonthStart,
		})
	}
	return out
}
