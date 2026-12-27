package ticketclassifier

import (
	"fmt"
	"strings"

	"ticket_classifier/categories"
	"ticket_classifier/classifier"
)

// ExampleOptions управляет загрузкой обучающих примеров из xlsx.
type ExampleOptions struct {
	// CategoryColumn — имя колонки с готовыми метками. Пустая строка означает
	// разметку текущими правилами categories.toml.
	//
	// В исходных выгрузках OTRS уже есть колонка «Категория» с другой
	// таксономией (Инцидент/Запрос), поэтому по умолчанию она игнорируется.
	// Если в файле две колонки с одним именем (отчёт добавил свою в конец),
	// берётся последняя.
	CategoryColumn string
	// DescriptionColumn — колонка с текстом заявки; по умолчанию «Описание».
	DescriptionColumn string
	// ContextColumns — дополнительные колонки, которые добавляются к тексту
	// примера (например, очередь). Они должны существовать в файле.
	ContextColumns []string
}

// LoadTrainingExamples читает xlsx и размечает заявки текущими правилами cfg.
func LoadTrainingExamples(path string, cfg *categories.Config) ([]classifier.Example, error) {
	return LoadTrainingExamplesWithOptions(path, cfg, ExampleOptions{})
}

// LoadTrainingExamplesWithOptions читает xlsx и возвращает обучающие примеры.
//
// При пустой CategoryColumn метка берётся из правил cfg. При заданной
// колонке берётся её значение; пустые метки и «Не классифицировано»
// размечаются правилами, если cfg передан. Строки без метки пропускаются.
func LoadTrainingExamplesWithOptions(
	path string,
	cfg *categories.Config,
	opts ExampleOptions,
) ([]classifier.Example, error) {
	headers, rows, err := readTicketSheet(path)
	if err != nil {
		return nil, err
	}
	descriptionColumn := strings.TrimSpace(opts.DescriptionColumn)
	if descriptionColumn == "" {
		descriptionColumn = "Описание"
	}
	descIdx := findColumnByName(headers, descriptionColumn)
	if descIdx < 0 {
		return nil, columnNotFoundWithHeaders(path, descriptionColumn, headers)
	}

	contextIdxs := make([]int, 0, len(opts.ContextColumns))
	for _, name := range opts.ContextColumns {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		index := findColumnByName(headers, name)
		if index < 0 {
			return nil, columnNotFoundWithHeaders(path, name, headers)
		}
		contextIdxs = append(contextIdxs, index)
	}

	categoryIdx := -1
	if opts.CategoryColumn != "" {
		categoryIdx = findLastColumn(headers, opts.CategoryColumn)
		if categoryIdx < 0 {
			return nil, columnNotFound(path, opts.CategoryColumn)
		}
	}

	var matcher *categories.Matcher
	if cfg != nil {
		matcher = cfg.Matcher()
	}

	examples := make([]classifier.Example, 0, len(rows))
	for _, cells := range rows {
		description := cells[descIdx]
		if strings.TrimSpace(description) == "" {
			continue
		}
		context := joinContextCells(cells, contextIdxs)
		label := exampleLabel(description, context, cells, categoryIdx, matcher)
		if label == "" {
			continue
		}
		examples = append(examples, classifier.Example{
			Text:  combineClassificationText(description, context),
			Label: label,
		})
	}
	if len(examples) == 0 {
		return nil, &AppError{
			Kind:    ErrorBadWorkbook,
			Message: fmt.Sprintf("в файле %s нет размеченных заявок", path),
		}
	}
	return examples, nil
}

// exampleLabel выбирает явную метку из колонки, а при её отсутствии
// классифицирует описание правилами.
func exampleLabel(
	description, context string,
	cells []string,
	categoryIdx int,
	matcher *categories.Matcher,
) string {
	label := ""
	if categoryIdx >= 0 {
		label = strings.TrimSpace(cells[categoryIdx])
	}
	if label != "" && label != categories.Unclassified {
		return label
	}
	if matcher == nil {
		return ""
	}
	label = classifyRules(matcher, description, context)
	if label == categories.Unclassified {
		return ""
	}
	return label
}
