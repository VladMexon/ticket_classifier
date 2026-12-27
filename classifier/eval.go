package classifier

import (
	"math"
	"sort"

	"ticket_classifier/categories"
)

// GroupSplit делит примеры на train/validation по хешу нормализованного
// текста. Одинаковые и почти одинаковые (после Normalize) описания попадают
// в одну часть, поэтому дубликаты не утекают из обучения в проверку.
func GroupSplit(examples []Example, holdout float64) (train, validation []Example) {
	if holdout <= 0 {
		return append([]Example(nil), examples...), nil
	}
	if holdout >= 1 {
		return nil, append([]Example(nil), examples...)
	}

	cutoff := uint64(holdout * 10000)
	if cutoff == 0 {
		cutoff = 1
	}
	train = make([]Example, 0, len(examples))
	validation = make([]Example, 0, len(examples)/10)
	for _, ex := range examples {
		key := categories.Normalize(ex.Text)
		if fnv1a64(key)%10000 < cutoff {
			validation = append(validation, ex)
		} else {
			train = append(train, ex)
		}
	}
	return train, validation
}

func fnv1a64(value string) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	hash := uint64(offset64)
	for i := 0; i < len(value); i++ {
		hash ^= uint64(value[i])
		hash *= prime64
	}
	return hash
}

// ClassMetrics — качество модели по одной категории.
type ClassMetrics struct {
	Category  string
	Support   int
	Predicted int
	Correct   int
	Precision float64
	Recall    float64
	F1        float64
}

// ConfidenceBucket — точность модели в диапазоне уверенности.
type ConfidenceBucket struct {
	Lower    float64
	Upper    float64
	Count    int
	Correct  int
	Accuracy float64
}

// Evaluation — итог проверки модели на размеченной выборке.
type Evaluation struct {
	Total          int
	Correct        int
	NoFeatures     int
	Accuracy       float64
	MacroPrecision float64
	MacroRecall    float64
	MacroF1        float64
	Classes        []ClassMetrics
	Confidence     []ConfidenceBucket
}

type classCounts struct {
	support   int
	predicted int
	correct   int
}

var confidenceBounds = []struct {
	lower float64
	upper float64
}{
	{0.0, 0.5},
	{0.5, 0.6},
	{0.6, 0.7},
	{0.7, 0.8},
	{0.8, 0.9},
	{0.9, 1.0001},
}

// Evaluate прогоняет модель по размеченным примерам и считает accuracy,
// macro-метрики, метрики по классам и точность по корзинам уверенности.
func Evaluate(model *Model, examples []Example) Evaluation {
	result := Evaluation{
		Confidence: make([]ConfidenceBucket, len(confidenceBounds)),
	}
	for i, bound := range confidenceBounds {
		result.Confidence[i] = ConfidenceBucket{Lower: bound.lower, Upper: bound.upper}
	}
	if model == nil {
		return result
	}

	stats := make(map[string]*classCounts)
	getStats := func(label string) *classCounts {
		item, ok := stats[label]
		if !ok {
			item = &classCounts{}
			stats[label] = item
		}
		return item
	}

	for _, ex := range examples {
		if ex.Label == "" || ex.Label == categories.Unclassified {
			continue
		}
		result.Total++
		actual := ex.Label
		getStats(actual).support++

		pred := model.Predict(ex.Text)
		if pred.Category == "" {
			result.NoFeatures++
		} else {
			getStats(pred.Category).predicted++
		}

		correct := pred.Category == actual
		if correct {
			result.Correct++
			item := getStats(actual)
			item.correct++
		}

		bucket := pickConfidenceBucket(pred.Confidence)
		result.Confidence[bucket].Count++
		if correct {
			result.Confidence[bucket].Correct++
		}
	}

	if result.Total > 0 {
		result.Accuracy = float64(result.Correct) / float64(result.Total)
	}
	for i := range result.Confidence {
		bucket := &result.Confidence[i]
		if bucket.Count > 0 {
			bucket.Accuracy = float64(bucket.Correct) / float64(bucket.Count)
		}
	}

	actualCount := 0
	var sumPrecision, sumRecall, sumF1 float64
	for label, item := range stats {
		precision := 0.0
		if item.predicted > 0 {
			precision = float64(item.correct) / float64(item.predicted)
		}
		recall := 0.0
		if item.support > 0 {
			recall = float64(item.correct) / float64(item.support)
		}
		f1 := 0.0
		if precision+recall > 0 {
			f1 = 2 * precision * recall / (precision + recall)
		}
		result.Classes = append(result.Classes, ClassMetrics{
			Category:  label,
			Support:   item.support,
			Predicted: item.predicted,
			Correct:   item.correct,
			Precision: precision,
			Recall:    recall,
			F1:        f1,
		})
		if item.support > 0 {
			actualCount++
			sumPrecision += precision
			sumRecall += recall
			sumF1 += f1
		}
	}
	if actualCount > 0 {
		result.MacroPrecision = sumPrecision / float64(actualCount)
		result.MacroRecall = sumRecall / float64(actualCount)
		result.MacroF1 = sumF1 / float64(actualCount)
	}

	sort.Slice(result.Classes, func(i, j int) bool {
		if result.Classes[i].Support != result.Classes[j].Support {
			return result.Classes[i].Support > result.Classes[j].Support
		}
		return result.Classes[i].Category < result.Classes[j].Category
	})
	return result
}

func pickConfidenceBucket(confidence float32) int {
	value := float64(confidence)
	if math.IsNaN(value) {
		return 0
	}
	for i, bound := range confidenceBounds {
		if value < bound.upper || i == len(confidenceBounds)-1 {
			return i
		}
	}
	return len(confidenceBounds) - 1
}
