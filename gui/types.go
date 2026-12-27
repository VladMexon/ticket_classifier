package main

import "ticket_classifier/categories"

// FileSummary — краткая сводка по одному обработанному файлу.
type FileSummary struct {
	SourceName    string         `json:"source_name"`
	Total         int            `json:"total"`
	CategoryCount map[string]int `json:"category_count"`
	DateColumn    *string        `json:"date_column"`
	// DateFrom/DateTo — границы периода в формате 2026-07-01.
	DateFrom  *string `json:"date_from"`
	DateTo    *string `json:"date_to"`
	DatedRows int     `json:"dated_rows"`
	// Mode — "hybrid" или "rules".
	Mode string `json:"mode"`
	// Sources — распределение решений: rule, model, unclassified.
	Sources  map[string]int `json:"sources"`
	Warnings []string       `json:"warnings"`
}

// TimelinePoint — точка динамики по периоду.
type TimelinePoint struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// DatasetResponse — данные вкладки «Графики» с учётом отбора по датам.
type DatasetResponse struct {
	FileName      string          `json:"file_name"`
	TotalFile     int             `json:"total_file"`
	TotalFiltered int             `json:"total_filtered"`
	DatedRows     int             `json:"dated_rows"`
	DateColumn    *string         `json:"date_column"`
	DateFrom      *string         `json:"date_from"`
	DateTo        *string         `json:"date_to"`
	GroupBy       string          `json:"group_by"`
	CategoryCount map[string]int  `json:"category_count"`
	Timeline      []TimelinePoint `json:"timeline"`
}

// DataPageResponse — постраничный ответ для вкладки «Данные».
//
// Rows содержит пары [ячейки строки, категория]. RowMeta идёт параллельно
// Rows и содержит источник решения и уверенность модели для гибридного режима.
type DataPageResponse struct {
	FileName        string    `json:"file_name"`
	Headers         []string  `json:"headers"`
	Rows            [][]any   `json:"rows"`
	RowMeta         []RowMeta `json:"row_meta"`
	TotalFiltered   int       `json:"total_filtered"`
	TotalFile       int       `json:"total_file"`
	Page            int       `json:"page"`
	PageSize        int       `json:"page_size"`
	TotalPages      int       `json:"total_pages"`
	Categories      []string  `json:"categories"`
	Files           []string  `json:"files"`
	RowsWithoutDate int       `json:"rows_without_date"`
	DateColumn      *string   `json:"date_column"`
}

// RowMeta — источник решения и уверенность модели для строки страницы.
type RowMeta struct {
	Source     string  `json:"source"`
	Confidence float32 `json:"confidence"`
}

// ResetOutcome — результат сброса категорий к стандартным.
type ResetOutcome struct {
	Config categories.Config `json:"config"`
	// Source: "user" — пользовательский эталон, "factory" — встроенные правила.
	Source string `json:"source"`
}

// ProgressEvent — прогресс классификации нескольких файлов.
type ProgressEvent struct {
	Processed   int    `json:"processed"`
	Total       int    `json:"total"`
	CurrentFile string `json:"current_file"`
}

// FilesDroppedEvent — пути файлов, перетащенных в окно.
type FilesDroppedEvent struct {
	Files []string `json:"files"`
}
