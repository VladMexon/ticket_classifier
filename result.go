package ticketclassifier

import "time"

// Row — одна классифицированная строка заявки.
type Row struct {
	Cells      []string `json:"cells"`
	Category   string   `json:"category"`
	Source     string   `json:"source,omitempty"`
	Confidence float32  `json:"confidence,omitempty"`
}

// ClassificationResult — результат классификации одного файла.
type ClassificationResult struct {
	// Headers — заголовки колонок исходного файла.
	Headers []string `json:"headers"`
	// Rows — строки данных с присвоенной категорией.
	Rows []Row `json:"rows"`
	// Dates — дата заявки по каждой строке (параллельно Rows); nil — не распознана.
	Dates []*time.Time `json:"dates"`
	// DateColumn — имя колонки, из которой взяты даты; nil — колонка не найдена.
	DateColumn *string `json:"date_column"`
	// CategoryCount — количество заявок по категориям.
	CategoryCount map[string]int `json:"category_count"`
	// SourceName — имя обработанного файла.
	SourceName string `json:"source_name"`
	// Warnings — предупреждения, не прерывающие классификацию.
	Warnings []string `json:"warnings,omitempty"`
}

// Total возвращает общее число классифицированных строк.
func (r *ClassificationResult) Total() int {
	return len(r.Rows)
}

// DateBounds возвращает минимальную и максимальную распознанные даты.
func (r *ClassificationResult) DateBounds() (from, to *time.Time) {
	var minValue, maxValue time.Time
	found := false
	for _, date := range r.Dates {
		if date == nil {
			continue
		}
		if !found {
			minValue, maxValue = *date, *date
			found = true
			continue
		}
		if date.Before(minValue) {
			minValue = *date
		}
		if date.After(maxValue) {
			maxValue = *date
		}
	}
	if !found {
		return nil, nil
	}
	return &minValue, &maxValue
}

// HasDates сообщает, есть ли в файле распознанные даты.
func (r *ClassificationResult) HasDates() bool {
	for _, date := range r.Dates {
		if date != nil {
			return true
		}
	}
	return false
}
