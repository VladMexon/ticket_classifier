// Package dates разбирает даты из выгрузок Excel и группирует заявки по периодам.
package dates

import (
	"fmt"
	"strings"
	"time"
)

// DateColumnCandidates — колонки с датой заявки в порядке предпочтения.
// Основная — «Время создания»: по ней пользователи отбирают заявки за период.
var DateColumnCandidates = []string{
	"Время создания",
	"Дата создания",
	"Время создания в OTRS",
	"Дата регистрации",
	"Создано",
}

var dateHeaderMarkers = []string{"дата", "время", "срок", "date", "time", "created"}

// GroupBy — единица группировки заявок по времени.
type GroupBy int

const (
	// GroupMonth — календарный месяц.
	GroupMonth GroupBy = iota
	// GroupWeek — календарная неделя ISO, с понедельника.
	GroupWeek
)

// ParseGroupBy разбирает значение из интерфейса: month или week.
func ParseGroupBy(value string) GroupBy {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "week", "неделя", "недели":
		return GroupWeek
	default:
		return GroupMonth
	}
}

// String возвращает представление для интерфейса: month или week.
func (g GroupBy) String() string {
	if g == GroupWeek {
		return "week"
	}
	return "month"
}

// KeyPeriod возвращает ключ периода для сортировки: 2026-07 или 2026-W27.
func (g GroupBy) KeyPeriod(dt time.Time) string {
	if g == GroupWeek {
		year, week := dt.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", year, week)
	}
	return fmt.Sprintf("%04d-%02d", dt.Year(), int(dt.Month()))
}

// Label возвращает подпись периода для интерфейса и отчёта.
func (g GroupBy) Label(dt time.Time) string {
	if g == GroupWeek {
		return WeekLabel(dt)
	}
	return MonthLabel(dt)
}

// DateFilter — диапазон дат, включительно по обеим границам.
type DateFilter struct {
	From *time.Time
	To   *time.Time
}

// IsEmpty сообщает, что диапазон не задан и фильтровать нечего.
func (f DateFilter) IsEmpty() bool {
	return f.From == nil && f.To == nil
}

// Accepts проверяет, подходит ли заявка под диапазон.
//
// Заявки без распознанной даты при заданном диапазоне не проходят: иначе
// в отчёт попадали бы строки, период которых проверить нельзя.
func (f DateFilter) Accepts(dt *time.Time) bool {
	if f.IsEmpty() {
		return true
	}
	if dt == nil {
		return false
	}
	value := dateOrdinal(*dt)
	if f.From != nil && value < dateOrdinal(*f.From) {
		return false
	}
	if f.To != nil && value > dateOrdinal(*f.To) {
		return false
	}
	return true
}

func dateOrdinal(dt time.Time) int {
	return dt.Year()*10000 + int(dt.Month())*100 + dt.Day()
}

// FindDateColumn ищет колонку с датой заявки среди заголовков.
func FindDateColumn(headers []string) (int, bool) {
	for _, candidate := range DateColumnCandidates {
		for i, header := range headers {
			if strings.EqualFold(strings.TrimSpace(header), candidate) {
				return i, true
			}
		}
	}
	for i, header := range headers {
		if LooksLikeDateHeader(header) {
			return i, true
		}
	}
	return 0, false
}

// LooksLikeDateHeader сообщает, похож ли заголовок на дату: по этому признаку
// значения колонки форматируются в отчёте как дата.
func LooksLikeDateHeader(header string) bool {
	lower := strings.ToLower(header)
	for _, marker := range dateHeaderMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
