package calendar

import "strings"

type Date struct {
	Year  int `json:"year"`
	Month int `json:"month"`
	Day   int `json:"day"`
}

var (
	gregorianMonthDays = [12]int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	jalaliMonthDays    = [12]int{31, 31, 31, 31, 31, 31, 30, 30, 30, 30, 30, 29}
	persianDigits      = [10]rune{'۰', '۱', '۲', '۳', '۴', '۵', '۶', '۷', '۸', '۹'}
)

func isGregorianLeap(year int) bool {
	return (year%4 == 0 && year%100 != 0) || (year%400 == 0)
}

func isValidGregorianDate(year, month, day int) bool {
	if year < 1600 || year > 9999 || month < 1 || month > 12 || day < 1 {
		return false
	}
	maxDay := gregorianMonthDays[month-1]
	if month == 2 && isGregorianLeap(year) {
		maxDay = 29
	}
	return day <= maxDay
}

// GregorianToJalali converts a Gregorian date to the arithmetic Jalali (Solar
// Hijri) calendar. Returns zero Date for invalid input.
func GregorianToJalali(year, month, day int) Date {
	if !isValidGregorianDate(year, month, day) {
		return Date{}
	}

	gy := year - 1600
	gm := month - 1
	gd := day - 1

	gregorianDayNumber := (365 * gy) + ((gy + 3) / 4) - ((gy + 99) / 100) + ((gy + 399) / 400)
	for i := 0; i < gm; i++ {
		gregorianDayNumber += gregorianMonthDays[i]
	}
	if gm > 1 && isGregorianLeap(year) {
		gregorianDayNumber++
	}
	gregorianDayNumber += gd

	jalaliDayNumber := gregorianDayNumber - 79
	cycle := jalaliDayNumber / 12053
	jalaliDayNumber %= 12053

	jalaliYear := 979 + (33 * cycle) + (4 * (jalaliDayNumber / 1461))
	jalaliDayNumber %= 1461
	if jalaliDayNumber >= 366 {
		jalaliYear += (jalaliDayNumber - 1) / 365
		jalaliDayNumber = (jalaliDayNumber - 1) % 365
	}

	jalaliMonth := 0
	for jalaliMonth < 11 && jalaliDayNumber >= jalaliMonthDays[jalaliMonth] {
		jalaliDayNumber -= jalaliMonthDays[jalaliMonth]
		jalaliMonth++
	}

	return Date{Year: jalaliYear, Month: jalaliMonth + 1, Day: jalaliDayNumber + 1}
}

// GregorianToHijri converts a Gregorian date to the tabular (arithmetic) Hijri
// calendar. Returns zero Date for invalid input.
func GregorianToHijri(year, month, day int) Date {
	if !isValidGregorianDate(year, month, day) {
		return Date{}
	}

	a := int64((14 - month) / 12)
	y := int64(year) + 4800 - a
	m := int64(month) + (12 * a) - 3
	julianDay := int64(day) + (((153 * m) + 2) / 5) + (365 * y) + (y / 4) - (y / 100) + (y / 400) - 32045

	l := julianDay - 1948440 + 10632
	n := (l - 1) / 10631
	l = l - (10631 * n) + 354
	j := (((10985 - l) / 5316) * ((50 * l) / 17719)) + ((l / 5670) * ((43 * l) / 15238))
	l = l - (((30 - j) / 15) * ((17719 * j) / 50)) - ((j / 16) * ((15238 * j) / 43)) + 29

	hijriMonth := (24 * l) / 709
	hijriDay := l - ((709 * hijriMonth) / 24)
	hijriYear := (30 * n) + j - 30
	if hijriYear <= 0 || hijriMonth < 1 || hijriMonth > 12 || hijriDay < 1 || hijriDay > 30 {
		return Date{}
	}
	return Date{Year: int(hijriYear), Month: int(hijriMonth), Day: int(hijriDay)}
}

// FormatDate formats a date as yyyy/MM/dd with ASCII digits.
func FormatDate(date Date) string {
	var buf [10]byte
	y := date.Year
	if y < 0 {
		y = 0
	}
	m := date.Month
	if m < 0 {
		m = 0
	}
	d := date.Day
	if d < 0 {
		d = 0
	}
	buf[0] = byte('0' + (y/1000)%10)
	buf[1] = byte('0' + (y/100)%10)
	buf[2] = byte('0' + (y/10)%10)
	buf[3] = byte('0' + y%10)
	buf[4] = '/'
	buf[5] = byte('0' + (m/10)%10)
	buf[6] = byte('0' + m%10)
	buf[7] = '/'
	buf[8] = byte('0' + (d/10)%10)
	buf[9] = byte('0' + d%10)
	return string(buf[:])
}

// ToPersianDigits replaces ASCII digits with Persian digits.
func ToPersianDigits(text string) string {
	var b strings.Builder
	b.Grow(len(text) * 2)
	for _, r := range text {
		if r >= '0' && r <= '9' {
			b.WriteRune(persianDigits[r-'0'])
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
