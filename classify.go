package ticketclassifier

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"ticket_classifier/categories"
	"ticket_classifier/classifier"
	"ticket_classifier/dates"
)

// ClassifyOptions задаёт колонки входного файла, которые участвуют в
// классификации.
type ClassifyOptions struct {
	// DescriptionColumn — колонка с основным текстом заявки. По умолчанию
	// «Описание»; можно указать другое имя, если в выгрузке оно изменилось.
	DescriptionColumn string
	// ContextColumns — дополнительные колонки-контекст, например очередь.
	// Их значения добавляются к описанию только как вспомогательный признак:
	// правила сначала проверяют описание, а контекст — если описание не дало
	// совпадения. Модель получает описание вместе с контекстом.
	ContextColumns []string
}

// DefaultClassifyOptions возвращает стандартные настройки классификации.
func DefaultClassifyOptions() ClassifyOptions {
	return ClassifyOptions{DescriptionColumn: "Описание"}
}

func (o ClassifyOptions) normalized() ClassifyOptions {
	o.DescriptionColumn = strings.TrimSpace(o.DescriptionColumn)
	if o.DescriptionColumn == "" {
		o.DescriptionColumn = "Описание"
	}
	contexts := make([]string, 0, len(o.ContextColumns))
	seen := make(map[string]struct{}, len(o.ContextColumns))
	for _, column := range o.ContextColumns {
		name := strings.TrimSpace(column)
		if name == "" {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		contexts = append(contexts, name)
	}
	o.ContextColumns = contexts
	return o
}

// rowClassification — итог классификации одной заявки внутри ядра.
type rowClassification struct {
	category   string
	source     string
	confidence float32
}

// rowClassifier — функция, присваивающая категорию описанию заявки.
type rowClassifier func(description, context string) rowClassification

// ReadHeaders возвращает заголовки колонок первого листа xlsx.
func ReadHeaders(path string) ([]string, error) {
	headers, _, err := readTicketSheet(path)
	if err != nil {
		return nil, err
	}
	return headers, nil
}

// ClassifyFile классифицирует один Excel-файл по правилам categories.toml
// с колонкой «Описание» по умолчанию.
func ClassifyFile(path string, cfg *categories.Config) (*ClassificationResult, error) {
	return ClassifyFileWithOptions(path, cfg, DefaultClassifyOptions())
}

// ClassifyFileWithOptions классифицирует один Excel-файл по правилам
// categories.toml с настраиваемыми колонками.
func ClassifyFileWithOptions(
	path string,
	cfg *categories.Config,
	opts ClassifyOptions,
) (*ClassificationResult, error) {
	if cfg == nil {
		return nil, badConfig("не заданы правила категорий")
	}
	matcher := cfg.Matcher()
	return classifyFile(path, opts, func(description, context string) rowClassification {
		category := classifyRules(matcher, description, context)
		source := classifier.SourceRule
		if category == categories.Unclassified {
			source = classifier.SourceUnclassified
		}
		return rowClassification{category: category, source: source}
	})
}

// ClassifyFileHybrid классифицирует Excel-файл гибридной схемой
// «правила + статистическая модель» с колонкой «Описание» по умолчанию.
func ClassifyFileHybrid(path string, hybrid *classifier.Hybrid) (*ClassificationResult, error) {
	return ClassifyFileHybridWithOptions(path, hybrid, DefaultClassifyOptions())
}

// ClassifyFileHybridWithOptions классифицирует Excel-файл гибридной схемой
// с настраиваемыми колонками.
func ClassifyFileHybridWithOptions(
	path string,
	hybrid *classifier.Hybrid,
	opts ClassifyOptions,
) (*ClassificationResult, error) {
	if hybrid == nil {
		return nil, badConfig("не задан гибридный классификатор")
	}
	return classifyFile(path, opts, func(description, context string) rowClassification {
		result := hybrid.ClassifyContext(description, context)
		return rowClassification{
			category:   result.Category,
			source:     result.Source,
			confidence: result.Confidence,
		}
	})
}

// classifyRules применяет правила к описанию, а если оно не дало совпадения —
// к описанию вместе с контекстом (очередью и т.п.).
func classifyRules(matcher *categories.Matcher, description, context string) string {
	category := matcher.Classify(description)
	if category != categories.Unclassified || context == "" {
		return category
	}
	return matcher.Classify(combineClassificationText(description, context))
}

func combineClassificationText(description, context string) string {
	if strings.TrimSpace(context) == "" {
		return description
	}
	return description + " " + context
}

func classifyFile(
	path string,
	opts ClassifyOptions,
	classify rowClassifier,
) (*ClassificationResult, error) {
	opts = opts.normalized()
	headers, dataRows, err := readTicketSheet(path)
	if err != nil {
		return nil, err
	}
	descIdx := findColumnByName(headers, opts.DescriptionColumn)
	if descIdx < 0 {
		return nil, columnNotFoundWithHeaders(path, opts.DescriptionColumn, headers)
	}

	var warnings []string
	contextIdxs := make([]int, 0, len(opts.ContextColumns))
	for _, name := range opts.ContextColumns {
		index := findColumnByName(headers, name)
		if index < 0 {
			warnings = append(warnings, fmt.Sprintf(
				"колонка контекста «%s» не найдена в файле %s — она не учитывалась",
				name, filepath.Base(path),
			))
			continue
		}
		contextIdxs = append(contextIdxs, index)
	}

	dateIdx, hasDateColumn := dates.FindDateColumn(headers)
	var dateColumn *string
	if hasDateColumn {
		name := headers[dateIdx]
		dateColumn = &name
	}

	result := &ClassificationResult{
		Headers:       headers,
		Rows:          make([]Row, 0, len(dataRows)),
		Dates:         make([]*time.Time, 0, len(dataRows)),
		DateColumn:    dateColumn,
		CategoryCount: make(map[string]int),
		SourceName:    filepath.Base(path),
		Warnings:      warnings,
	}

	for _, cells := range dataRows {
		description := cells[descIdx]
		context := joinContextCells(cells, contextIdxs)
		classified := classify(description, context)
		result.CategoryCount[classified.category]++
		result.Rows = append(result.Rows, Row{
			Cells:      cells,
			Category:   classified.category,
			Source:     classified.source,
			Confidence: classified.confidence,
		})
		result.Dates = append(result.Dates, parseRowDate(cells, dateIdx, hasDateColumn))
	}

	return result, nil
}

func joinContextCells(cells []string, indexes []int) string {
	if len(indexes) == 0 {
		return ""
	}
	parts := make([]string, 0, len(indexes))
	for _, index := range indexes {
		if index >= 0 && index < len(cells) {
			if value := strings.TrimSpace(cells[index]); value != "" {
				parts = append(parts, value)
			}
		}
	}
	return strings.Join(parts, " ")
}

func parseRowDate(cells []string, dateIdx int, hasDateColumn bool) *time.Time {
	if !hasDateColumn {
		return nil
	}
	parsed, ok := dates.ParseText(cells[dateIdx])
	if !ok {
		return nil
	}
	return &parsed
}
