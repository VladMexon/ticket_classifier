package ticketclassifier

import (
	"sort"
	"time"

	"ticket_classifier/dates"
)

// FilteredRows — часть результата классификации, прошедшая отбор по датам.
type FilteredRows struct {
	// Rows — отобранные строки в порядке файла.
	Rows []Row
	// Dates — даты отобранных строк.
	Dates []*time.Time
	// CategoryCount — количество заявок по категориям внутри отбора.
	CategoryCount map[string]int
}

// FilterRows отбирает строки результата по диапазону дат.
func FilterRows(result *ClassificationResult, filter dates.DateFilter) FilteredRows {
	filtered := FilteredRows{
		Rows:          make([]Row, 0, len(result.Rows)),
		Dates:         make([]*time.Time, 0, len(result.Rows)),
		CategoryCount: make(map[string]int),
	}

	for index, row := range result.Rows {
		var date *time.Time
		if index < len(result.Dates) {
			date = result.Dates[index]
		}
		if !filter.Accepts(date) {
			continue
		}
		filtered.CategoryCount[row.Category]++
		filtered.Rows = append(filtered.Rows, row)
		filtered.Dates = append(filtered.Dates, date)
	}

	return filtered
}

// PeriodCount — точка динамики: сколько заявок пришлось на период.
type PeriodCount struct {
	// Key — ключ периода для сортировки: 2026-07 или 2026-W27.
	Key string `json:"key"`
	// Label — подпись периода: июль 2026 или 29.06–05.07.2026.
	Label string `json:"label"`
	Count int    `json:"count"`
}

// PeriodCounts считает заявки по периодам внутри отбора в хронологическом порядке.
func PeriodCounts(filtered *FilteredRows, groupBy dates.GroupBy) []PeriodCount {
	buckets := make(map[string]PeriodCount)
	for _, date := range filtered.Dates {
		if date == nil {
			continue
		}
		key := groupBy.KeyPeriod(*date)
		bucket, exists := buckets[key]
		if !exists {
			bucket = PeriodCount{Key: key, Label: groupBy.Label(*date)}
		}
		bucket.Count++
		buckets[key] = bucket
	}

	keys := make([]string, 0, len(buckets))
	for key := range buckets {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	periods := make([]PeriodCount, 0, len(keys))
	for _, key := range keys {
		periods = append(periods, buckets[key])
	}
	return periods
}
