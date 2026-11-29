package calendar

import "sezij/internal/win32"

type Occasion struct {
	Text    string `json:"text"`
	URL     string `json:"url"`
	Holiday bool   `json:"holiday,omitempty"`
}

type Snapshot struct {
	Valid           bool
	Jalali          Date
	Gregorian       Date
	Hijri           Date
	JalaliMonthName string
	HijriMonthName  string
	Occasions       []Occasion
	Holiday         bool
}

type PopoverContent struct {
	Jalali             Date
	Gregorian          Date
	Hijri              Date
	HasHijri           bool
	JalaliMonthName    string
	GregorianMonthName string
	HijriMonthName     string
	Weekday            string
	Occasions          []Occasion
	Holiday            bool
	HolidayKnown       bool
	FromAPI            bool
	Loading            bool
}

var (
	jalaliMonthNames = [12]string{
		"فروردین", "اردیبهشت", "خرداد", "تیر", "مرداد", "شهریور",
		"مهر", "آبان", "آذر", "دی", "بهمن", "اسفند",
	}
	gregorianMonthNames = [12]string{
		"ژانویه", "فوریه", "مارس", "آوریل", "مه", "ژوئن",
		"ژوئیه", "اوت", "سپتامبر", "اکتبر", "نوامبر", "دسامبر",
	}
	hijriMonthNames = [12]string{
		"محرم",
		"صفر",
		"ربیع\u200Cالاول",
		"ربیع\u200Cالثانی",
		"جمادی\u200Cالاول",
		"جمادی\u200Cالثانی",
		"رجب",
		"شعبان",
		"رمضان",
		"شوال",
		"ذی\u200Cالقعده",
		"ذی\u200Cالحجه",
	}
	weekdayNames = [7]string{
		"یک\u200Cشنبه",
		"دوشنبه",
		"سه\u200Cشنبه",
		"چهارشنبه",
		"پنج\u200Cشنبه",
		"جمعه",
		"شنبه",
	}
)

func JalaliMonthName(month int) string {
	if month < 1 || month > 12 {
		return ""
	}
	return jalaliMonthNames[month-1]
}

func GregorianMonthName(month int) string {
	if month < 1 || month > 12 {
		return ""
	}
	return gregorianMonthNames[month-1]
}

func HijriMonthName(month int) string {
	if month < 1 || month > 12 {
		return ""
	}
	return hijriMonthNames[month-1]
}

// Sakamoto's day-of-week; 0 is Sunday.
func dayOfWeek(date Date) int {
	if date.Month < 1 || date.Month > 12 || date.Day < 1 || date.Day > 31 {
		return -1
	}
	monthOffsets := [12]int{0, 3, 2, 5, 0, 3, 5, 1, 4, 6, 2, 4}
	year := date.Year
	if date.Month < 3 {
		year--
	}
	return (year + (year / 4) - (year / 100) + (year / 400) + monthOffsets[date.Month-1] + date.Day) % 7
}

func WeekdayName(date Date) string {
	idx := dayOfWeek(date)
	if idx < 0 || idx > 6 {
		return ""
	}
	return weekdayNames[idx]
}

func LocalGregorian() Date {
	st := win32.GetLocalTime()
	return Date{
		Year:  int(st.Year),
		Month: int(st.Month),
		Day:   int(st.Day),
	}
}

func SameDate(a, b Date) bool {
	return a.Year == b.Year && a.Month == b.Month && a.Day == b.Day
}

func SameOccasions(a, b []Occasion) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func SameSnapshot(a, b Snapshot) bool {
	return a.Valid == b.Valid &&
		SameDate(a.Jalali, b.Jalali) &&
		SameDate(a.Gregorian, b.Gregorian) &&
		SameDate(a.Hijri, b.Hijri) &&
		a.JalaliMonthName == b.JalaliMonthName &&
		a.HijriMonthName == b.HijriMonthName &&
		a.Holiday == b.Holiday &&
		SameOccasions(a.Occasions, b.Occasions)
}

func SameContent(a, b PopoverContent) bool {
	return a.HasHijri == b.HasHijri &&
		a.Holiday == b.Holiday &&
		a.HolidayKnown == b.HolidayKnown &&
		a.FromAPI == b.FromAPI &&
		a.Loading == b.Loading &&
		SameOccasions(a.Occasions, b.Occasions) &&
		SameDate(a.Jalali, b.Jalali) &&
		SameDate(a.Gregorian, b.Gregorian) &&
		SameDate(a.Hijri, b.Hijri) &&
		a.JalaliMonthName == b.JalaliMonthName &&
		a.GregorianMonthName == b.GregorianMonthName &&
		a.HijriMonthName == b.HijriMonthName &&
		a.Weekday == b.Weekday
}

func MakeLocalPopoverContent() PopoverContent {
	var content PopoverContent
	content.Gregorian = LocalGregorian()
	content.Jalali = GregorianToJalali(content.Gregorian.Year, content.Gregorian.Month, content.Gregorian.Day)
	content.JalaliMonthName = JalaliMonthName(content.Jalali.Month)
	content.GregorianMonthName = GregorianMonthName(content.Gregorian.Month)
	content.Weekday = WeekdayName(content.Gregorian)
	content.Hijri = GregorianToHijri(content.Gregorian.Year, content.Gregorian.Month, content.Gregorian.Day)
	content.HasHijri = content.Hijri.Year > 0
	content.HijriMonthName = HijriMonthName(content.Hijri.Month)
	return content
}

func MakePopoverContent(snapshot Snapshot) PopoverContent {
	content := MakeLocalPopoverContent()
	if !snapshot.Valid || !SameDate(snapshot.Gregorian, content.Gregorian) {
		return content
	}
	content.Jalali = snapshot.Jalali
	content.Gregorian = snapshot.Gregorian
	if snapshot.JalaliMonthName != "" {
		content.JalaliMonthName = snapshot.JalaliMonthName
	} else {
		content.JalaliMonthName = JalaliMonthName(snapshot.Jalali.Month)
	}
	content.GregorianMonthName = GregorianMonthName(snapshot.Gregorian.Month)
	if snapshot.Hijri.Year > 0 {
		content.Hijri = snapshot.Hijri
		content.HasHijri = true
		if snapshot.HijriMonthName != "" {
			content.HijriMonthName = snapshot.HijriMonthName
		} else {
			content.HijriMonthName = HijriMonthName(snapshot.Hijri.Month)
		}
	}
	content.Weekday = WeekdayName(content.Gregorian)
	if len(snapshot.Occasions) > 0 {
		content.Occasions = append([]Occasion(nil), snapshot.Occasions...)
	}
	content.Holiday = snapshot.Holiday
	content.HolidayKnown = true
	content.FromAPI = true
	return content
}
