package classifier

import (
	"fmt"

	"ticket_classifier/categories"
)

// Источники решения гибридного классификатора.
const (
	SourceRule         = "rule"
	SourceModel        = "model"
	SourceUnclassified = "unclassified"
)

// HybridOptions задаёт пороги, при которых модель допускается к решению.
type HybridOptions struct {
	// Threshold — минимальная вероятность лучшего класса модели.
	Threshold float64
	// Margin — минимальный отрыв вероятности лучшего класса от второго.
	Margin float64
}

// DefaultHybridOptions возвращает консервативные пороги по умолчанию.
func DefaultHybridOptions() HybridOptions {
	return HybridOptions{
		Threshold: 0.60,
		Margin:    0.10,
	}
}

// HybridResult — результат гибридной классификации с указанием источника.
type HybridResult struct {
	Category   string
	Source     string
	Confidence float32
	Margin     float32
}

// Hybrid объединяет правила categories.toml и статистическую модель:
//   - уверенное совпадение правил всегда сохраняется за правилами;
//   - при ничьей нескольких правил слово получает модель, если она уверена
//     и выбирает один из лидирующих классов;
//   - заявка без совпадений правил классифицируется моделью только при
//     уверенности не ниже порога и достаточном отрыве от второго класса;
//   - иначе заявка остаётся «Не классифицировано» и уходит на ручной разбор.
type Hybrid struct {
	matcher         *categories.Matcher
	model           *Model
	threshold       float64
	margin          float64
	knownCategories map[string]struct{}
}

// NewHybrid создаёт гибридный классификатор. model может быть nil — тогда
// классификатор работает только по правилам.
func NewHybrid(cfg *categories.Config, model *Model, opts HybridOptions) (*Hybrid, error) {
	if cfg == nil {
		return nil, fmt.Errorf("не заданы правила категорий")
	}
	if opts.Threshold <= 0 || opts.Threshold > 1 {
		return nil, fmt.Errorf("порог уверенности должен быть в (0, 1], получено %v", opts.Threshold)
	}
	if opts.Margin < 0 || opts.Margin > 1 {
		return nil, fmt.Errorf("margin должен быть в [0, 1], получено %v", opts.Margin)
	}

	known := make(map[string]struct{}, len(cfg.Categories))
	for _, category := range cfg.Categories {
		known[category.Name] = struct{}{}
	}
	return &Hybrid{
		matcher:         cfg.Matcher(),
		model:           model,
		threshold:       opts.Threshold,
		margin:          opts.Margin,
		knownCategories: known,
	}, nil
}

// Classify возвращает итоговую категорию, источник решения и уверенность.
func (h *Hybrid) Classify(text string) HybridResult {
	return h.ClassifyContext(text, "")
}

// ClassifyContext классифицирует описание с дополнительным контекстом
// (например, названием очереди). Правила сначала проверяют только описание;
// контекст используется, если описание не дало совпадения. Модель получает
// описание вместе с контекстом.
func (h *Hybrid) ClassifyContext(description, context string) HybridResult {
	combined := description
	if context != "" {
		combined = description + " " + context
	}

	matches := h.matcher.Matches(description)
	if len(matches) == 0 && context != "" {
		matches = h.matcher.Matches(combined)
	}
	if len(matches) == 0 {
		return h.classifyByModel(combined)
	}

	best, topScore, tied := pickBestRule(matches)
	if !tied || h.model == nil {
		return ruleResult(best.Category)
	}

	// Ничья правил: модель может выбрать одного из лидеров, если она
	// достаточно уверена и не нарушает исключения этой категории.
	prediction := h.model.Predict(combined)
	if !h.accepts(combined, prediction) ||
		!containsLeadingCategory(matches, topScore, prediction.Category) {
		return ruleResult(best.Category)
	}
	if prediction.Category == best.Category {
		return ruleResult(best.Category)
	}
	return modelResult(prediction)
}

func (h *Hybrid) classifyByModel(text string) HybridResult {
	if h.model != nil {
		prediction := h.model.Predict(text)
		if h.accepts(text, prediction) {
			return modelResult(prediction)
		}
	}
	return HybridResult{
		Category: categories.Unclassified,
		Source:   SourceUnclassified,
	}
}

func (h *Hybrid) accepts(text string, pred Prediction) bool {
	if pred.Category == "" ||
		float64(pred.Confidence) < h.threshold ||
		float64(pred.Margin) < h.margin {
		return false
	}
	if _, ok := h.knownCategories[pred.Category]; !ok {
		return false
	}
	// Исключения правил — доменные ограничения: если модели нельзя доверять
	// категории с данным исключением, заявка остаётся на ручной разбор.
	return !h.matcher.Excludes(text, pred.Category)
}

func ruleResult(category string) HybridResult {
	return HybridResult{Category: category, Source: SourceRule}
}

func modelResult(pred Prediction) HybridResult {
	return HybridResult{
		Category:   pred.Category,
		Source:     SourceModel,
		Confidence: pred.Confidence,
		Margin:     pred.Margin,
	}
}

// pickBestRule выбирает победителя по весу, а при равенстве — по priority.
// Флаг tied сообщает, что максимальный вес набрали несколько правил.
func pickBestRule(matches []categories.RuleMatch) (best categories.RuleMatch, topScore float32, tied bool) {
	best = matches[0]
	for _, match := range matches[1:] {
		if match.Score > best.Score ||
			(match.Score == best.Score && match.Priority < best.Priority) {
			best = match
		}
	}

	topCount := 0
	for _, match := range matches {
		if match.Score == best.Score {
			topCount++
		}
	}
	return best, best.Score, topCount > 1
}

func containsLeadingCategory(
	matches []categories.RuleMatch,
	topScore float32,
	category string,
) bool {
	for _, match := range matches {
		if match.Score == topScore && match.Category == category {
			return true
		}
	}
	return false
}
