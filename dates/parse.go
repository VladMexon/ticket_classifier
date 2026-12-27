package dates

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

var dateTimeLayouts = []string{
	"02.01.2006 15:04:05",
	"02.01.2006 15:04",
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04",
	"02/01/2006 15:04:05",
}

var dateLayouts = []string{
	"02.01.2006",
	"2006-01-02",
	"02/01/2006",
}

// ParseText разбирает дату, записанную текстом или числом в виде строки.
func ParseText(value string) (time.Time, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return time.Time{}, false
	}

	if dt, ok := parseWithLayouts(trimmed, dateTimeLayouts); ok {
		return dt, true
	}
	if date, ok := parseWithLayouts(trimmed, dateLayouts); ok {
		return date, true
	}

	// Число, записанное текстом (например, «46204.000474537»).
	serial, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return time.Time{}, false
	}
	return SerialToDateTime(serial)
}

func parseWithLayouts(value string, layouts []string) (time.Time, bool) {
	for _, layout := range layouts {
		if dt, err := time.Parse(layout, value); err == nil {
			return dt.UTC(), true
		}
	}
	return time.Time{}, false
}

// SerialToDateTime переводит серию Excel (дни с 30.12.1899) в дату и время.
//
// Для дат до 01.03.1900 учитывается «ошибка високосного года» Excel:
// серия 1 — это 1900-01-01, а не 1899-12-31.
func SerialToDateTime(serial float64) (time.Time, bool) {
	if math.IsNaN(serial) || math.IsInf(serial, 0) || serial < 1.0 || serial > 2_958_465.0 {
		return time.Time{}, false // вне диапазона 1900-01-01 … 9999-12-31
	}
	days := int64(math.Trunc(serial))
	if days < 60 {
		days++ // компенсация несуществующего 29.02.1900
	}
	seconds := int64(math.Round((serial - math.Trunc(serial)) * 86_400.0))
	epoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	out := epoch.AddDate(0, 0, int(days)).Add(time.Duration(seconds) * time.Second)
	if out.Year() > 9999 {
		return time.Time{}, false
	}
	return out, true
}

// FormatDateTime форматирует дату для отчёта: 01.07.2026 00:00:41.
func FormatDateTime(dt time.Time) string {
	return dt.Format("02.01.2006 15:04:05")
}

// ParseISO разбирает дату из поля ввода интерфейса (2026-07-01).
func ParseISO(value string) (time.Time, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return time.Time{}, false
	}
	date, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return time.Time{}, false
	}
	return date.UTC(), true
}

// ToISO форматирует дату для интерфейса (2026-07-01).
func ToISO(date time.Time) string {
	return date.Format("2006-01-02")
}

// FilterFromISO собирает фильтр из значений полей ввода: пустая строка —
// граница не задана.
func FilterFromISO(from, to string) DateFilter {
	var filter DateFilter
	if date, ok := ParseISO(from); ok {
		filter.From = &date
	}
	if date, ok := ParseISO(to); ok {
		filter.To = &date
	}
	return filter
}

// FormatDateValue форматирует значение колонки-даты, если оно распознаётся
// как дата.
func FormatDateValue(value string) (string, bool) {
	dt, ok := ParseText(value)
	if !ok {
		return "", false
	}
	return FormatDateTime(dt), true
}

var monthNames = [...]string{
	"январь",
	"февраль",
	"март",
	"апрель",
	"май",
	"июнь",
	"июль",
	"август",
	"сентябрь",
	"октябрь",
	"ноябрь",
	"декабрь",
}

// MonthLabel возвращает подпись месяца: июль 2026.
func MonthLabel(date time.Time) string {
	index := int(date.Month()) - 1
	if index < 0 || index >= len(monthNames) {
		index = 0
	}
	return fmt.Sprintf("%s %d", monthNames[index], date.Year())
}

// WeekLabel возвращает подпись недели по её границам: 29.06–05.07.2026.
func WeekLabel(date time.Time) string {
	offset := (int(date.Weekday()) + 6) % 7 // понедельник — начало недели
	start := date.AddDate(0, 0, -offset)
	end := start.AddDate(0, 0, 6)
	return fmt.Sprintf(
		"%02d.%02d–%02d.%02d.%04d",
		start.Day(), int(start.Month()),
		end.Day(), int(end.Month()),
		end.Year(),
	)
}
