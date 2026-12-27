package classifier

import "math"

// predictor — переиспользуемые буферы одного потока инференса.
// Экземпляры живут в sync.Pool модели, поэтому Predict не создаёт
// промежуточных слайсов на каждый вызов.
type predictor struct {
	model     *Model
	extractor *featureExtractor
	raw       []rawFeature
	vector    []feature
	logits    []float64
	probs     []float64
}

func newPredictor(model *Model) *predictor {
	return &predictor{
		model:     model,
		extractor: newFeatureExtractor(model.spec),
		raw:       make([]rawFeature, 0, 256),
		vector:    make([]feature, 0, 256),
		logits:    make([]float64, len(model.labels)),
		probs:     make([]float64, len(model.labels)),
	}
}

func (p *predictor) predict(text string) Prediction {
	raw := p.extractor.extract(text, p.raw)
	p.raw = raw
	vector, ok := tfidfVector(raw, p.model.idf, p.vector)
	p.vector = vector
	if !ok {
		return Prediction{}
	}

	classCount := len(p.model.labels)
	accumulateLogits(p.model.weights, p.model.bias, vector, classCount, p.logits)
	if !softmaxProbabilities(p.logits, p.probs) {
		return Prediction{}
	}

	bestClass, bestProb, secondProb := bestTwo(p.probs)
	return Prediction{
		Category:   p.model.labels[bestClass],
		Confidence: float32(bestProb),
		Margin:     float32(bestProb - secondProb),
	}
}

// accumulateLogits считает линейную комбинацию признаков для каждого класса.
func accumulateLogits(
	weights, bias []float32,
	vector []feature,
	classCount int,
	logits []float64,
) {
	for class := range classCount {
		logits[class] = float64(bias[class])
	}
	for _, f := range vector {
		base := int(f.index) * classCount
		value := float64(f.value)
		for class := range classCount {
			logits[class] += float64(weights[base+class]) * value
		}
	}
}

// softmaxProbabilities нормирует логиты в распределение вероятностей.
// Возвращает false, если распределение получилось некорректным.
func softmaxProbabilities(logits, probs []float64) bool {
	if len(logits) == 0 {
		return false
	}
	maxLogit := logits[0]
	for _, logit := range logits[1:] {
		if logit > maxLogit {
			maxLogit = logit
		}
	}

	sum := 0.0
	for i, logit := range logits {
		value := math.Exp(logit - maxLogit)
		probs[i] = value
		sum += value
	}
	if sum <= 0 || math.IsNaN(sum) || math.IsInf(sum, 0) {
		return false
	}

	invSum := 1 / sum
	for i := range probs {
		probs[i] *= invSum
	}
	return true
}

// bestTwo возвращает индекс лучшего класса, его вероятность и вероятность
// второго места. Отрыв от второго места служит оценкой уверенности решения.
func bestTwo(probs []float64) (bestClass int, best, second float64) {
	if len(probs) == 0 {
		return 0, 0, 0
	}
	best = probs[0]
	for i := 1; i < len(probs); i++ {
		prob := probs[i]
		if prob > best {
			second = best
			best = prob
			bestClass = i
		} else if prob > second {
			second = prob
		}
	}
	return bestClass, best, second
}
