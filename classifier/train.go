package classifier

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"

	"ticket_classifier/categories"
)

// Example — размеченная заявка для обучения.
type Example struct {
	Text  string
	Label string
}

// TrainOptions настраивает векторизатор и обучение.
//
// Нулевые поля заменяются значениями DefaultTrainOptions(), кроме
// ClassWeightAlpha: 0 отключает балансировку классов, поэтому для значения
// по умолчанию (0.5) используйте DefaultTrainOptions().
type TrainOptions struct {
	// HashBits — log2 размера пространства хешированных признаков.
	HashBits uint8
	// Epochs — число проходов по обучающей выборке.
	Epochs int
	// LearningRate — шаг AdaGrad.
	LearningRate float64
	// L2 — коэффициент L2-регуляризации.
	L2 float64
	// ClassWeightAlpha — сглаживание весов классов: 0 — без балансировки,
	// 1 — полная обратная частота. Обычно достаточно 0.5.
	ClassWeightAlpha float64
	// MaxClassWeight ограничивает вес редкого класса.
	MaxClassWeight float64
	// MaxTokens — максимум токенов описания, которые попадают в признаки.
	MaxTokens int
	// CharMin и CharMax — длина символьных n-грамм внутри слов.
	CharMin int
	CharMax int
	// Seed — seed перемешивания примеров; детерминирует обучение.
	Seed int64
}

// DefaultTrainOptions возвращает параметры модели по умолчанию.
func DefaultTrainOptions() TrainOptions {
	return TrainOptions{
		HashBits:         16,
		Epochs:           10,
		LearningRate:     0.2,
		L2:               1e-4,
		ClassWeightAlpha: 0.5,
		MaxClassWeight:   4,
		MaxTokens:        200,
		CharMin:          4,
		CharMax:          5,
		Seed:             1,
	}
}

func normalizeTrainOptions(opts TrainOptions) TrainOptions {
	defaults := DefaultTrainOptions()
	if opts.HashBits == 0 {
		opts.HashBits = defaults.HashBits
	}
	if opts.Epochs <= 0 {
		opts.Epochs = defaults.Epochs
	}
	if opts.LearningRate <= 0 {
		opts.LearningRate = defaults.LearningRate
	}
	if opts.L2 <= 0 {
		opts.L2 = defaults.L2
	}
	if opts.MaxClassWeight <= 0 {
		opts.MaxClassWeight = defaults.MaxClassWeight
	}
	if opts.MaxTokens <= 0 {
		opts.MaxTokens = defaults.MaxTokens
	}
	if opts.CharMin <= 0 {
		opts.CharMin = defaults.CharMin
	}
	if opts.CharMax <= 0 {
		opts.CharMax = defaults.CharMax
	}
	if opts.Seed == 0 {
		opts.Seed = defaults.Seed
	}
	return opts
}

func validateTrainOptions(opts TrainOptions) error {
	if opts.HashBits < 4 || opts.HashBits > maxHashBits {
		return fmt.Errorf("hash-bits должен быть в диапазоне 4..%d, получено %d", maxHashBits, opts.HashBits)
	}
	if opts.Epochs < 1 {
		return fmt.Errorf("число эпох должно быть положительным")
	}
	if opts.LearningRate <= 0 {
		return fmt.Errorf("learning-rate должен быть положительным")
	}
	if opts.L2 < 0 {
		return fmt.Errorf("L2 не может быть отрицательным")
	}
	if opts.ClassWeightAlpha < 0 {
		return fmt.Errorf("class-weight-alpha не может быть отрицательным")
	}
	if opts.MaxTokens < 1 {
		return fmt.Errorf("max-tokens должен быть положительным")
	}
	if opts.CharMin < 1 || opts.CharMax < opts.CharMin || opts.CharMax > 8 {
		return fmt.Errorf("некорректный диапазон символьных n-грамм: %d..%d", opts.CharMin, opts.CharMax)
	}
	return nil
}

// Train обучает многоклассовый линейный классификатор на размеченных заявках.
// Примеры с пустой меткой и меткой Unclassified пропускаются.
func Train(examples []Example, opts TrainOptions) (*Model, error) {
	opts = normalizeTrainOptions(opts)
	if err := validateTrainOptions(opts); err != nil {
		return nil, err
	}

	examples = usableExamples(examples)
	if len(examples) == 0 {
		return nil, fmt.Errorf("нет размеченных примеров для обучения")
	}
	labels := collectLabels(examples)
	if len(labels) < 2 {
		return nil, fmt.Errorf("для обучения нужно минимум две категории, получено %d", len(labels))
	}

	spec := vectorizerSpec{
		hashBits:  opts.HashBits,
		maxTokens: opts.MaxTokens,
		charMin:   opts.CharMin,
		charMax:   opts.CharMax,
	}
	extractor := newFeatureExtractor(spec)
	idf := buildIDF(examples, extractor, spec.dim())

	labelIndex := make(map[string]int, len(labels))
	for i, label := range labels {
		labelIndex[label] = i
	}
	docs, targets, classCounts := buildTrainingDocuments(
		examples, labelIndex, len(labels), idf, extractor,
	)
	classWeights := computeClassWeights(
		classCounts, len(examples), opts.ClassWeightAlpha, opts.MaxClassWeight,
	)

	trainer := newTrainer(opts, docs, targets, classWeights)
	trainer.fit()
	return &Model{
		formatVersion: modelFormatVersion,
		spec:          spec,
		labels:        labels,
		idf:           idf,
		weights:       trainer.weights,
		bias:          trainer.bias,
	}, nil
}

func usableExamples(examples []Example) []Example {
	filtered := make([]Example, 0, len(examples))
	for _, example := range examples {
		if strings.TrimSpace(example.Text) == "" ||
			strings.TrimSpace(example.Label) == "" ||
			example.Label == categories.Unclassified {
			continue
		}
		filtered = append(filtered, example)
	}
	return filtered
}

func collectLabels(examples []Example) []string {
	seen := make(map[string]struct{})
	for _, example := range examples {
		seen[example.Label] = struct{}{}
	}
	labels := make([]string, 0, len(seen))
	for label := range seen {
		labels = append(labels, label)
	}
	sort.Strings(labels)
	return labels
}

func buildIDF(examples []Example, extractor *featureExtractor, dimension int) []float32 {
	docFreq := make([]uint32, dimension)
	rawBuf := make([]rawFeature, 0, 256)
	for _, example := range examples {
		rawBuf = extractor.extract(example.Text, rawBuf)
		for _, item := range rawBuf {
			docFreq[item.index]++
		}
	}

	total := float64(len(examples))
	idf := make([]float32, dimension)
	for bucket, freq := range docFreq {
		if freq == 0 {
			continue
		}
		idf[bucket] = float32(math.Log((total+1)/float64(freq+1)) + 1)
	}
	return idf
}

func buildTrainingDocuments(
	examples []Example,
	labelIndex map[string]int,
	classCount int,
	idf []float32,
	extractor *featureExtractor,
) (docs [][]feature, targets []int, classCounts []int) {
	docs = make([][]feature, len(examples))
	targets = make([]int, len(examples))
	classCounts = make([]int, classCount)
	rawBuf := make([]rawFeature, 0, 256)

	for i, example := range examples {
		rawBuf = extractor.extract(example.Text, rawBuf)
		vector, _ := tfidfVector(rawBuf, idf, make([]feature, 0, len(rawBuf)))
		docs[i] = vector

		target := labelIndex[example.Label]
		targets[i] = target
		classCounts[target]++
	}
	return docs, targets, classCounts
}

func computeClassWeights(classCounts []int, total int, alpha, maxWeight float64) []float32 {
	weights := make([]float32, len(classCounts))
	totalFloat := float64(total)
	weightedTotal := 0.0

	for class, count := range classCounts {
		raw := math.Pow(totalFloat/float64(len(classCounts)*count), alpha)
		if raw > maxWeight {
			raw = maxWeight
		}
		if raw <= 0 || math.IsNaN(raw) || math.IsInf(raw, 0) {
			raw = 1
		}
		weights[class] = float32(raw)
		weightedTotal += raw * float64(count)
	}

	if weightedTotal > 0 {
		scale := totalFloat / weightedTotal
		for class := range weights {
			weights[class] *= float32(scale)
		}
	}
	return weights
}

const adagradEpsilon = 1e-6

// trainer обучает линейные веса SGD с адаптивным шагом AdaGrad.
// Все большие буферы создаются один раз в newTrainer и переиспользуются
// между примерами и эпохами.
type trainer struct {
	opts         TrainOptions
	classCount   int
	docs         [][]feature
	targets      []int
	classWeights []float32

	weights       []float32
	weightSquares []float32
	bias          []float32
	biasSquares   []float32

	logits []float64
	probs  []float64
	deltas []float64
	order  []int
}

func newTrainer(opts TrainOptions, docs [][]feature, targets []int, classWeights []float32) *trainer {
	classCount := len(classWeights)
	paramCount := (1 << opts.HashBits) * classCount
	order := make([]int, len(docs))
	for i := range order {
		order[i] = i
	}
	return &trainer{
		opts:          opts,
		classCount:    classCount,
		docs:          docs,
		targets:       targets,
		classWeights:  classWeights,
		weights:       make([]float32, paramCount),
		weightSquares: make([]float32, paramCount),
		bias:          make([]float32, classCount),
		biasSquares:   make([]float32, classCount),
		logits:        make([]float64, classCount),
		probs:         make([]float64, classCount),
		deltas:        make([]float64, classCount),
		order:         order,
	}
}

// fit выполняет эпохи обучения, перемешивая примеры перед каждой эпохой.
func (t *trainer) fit() {
	rng := newTrainingRNG(t.opts.Seed)
	for range t.opts.Epochs {
		rng.Shuffle(len(t.order), func(i, j int) {
			t.order[i], t.order[j] = t.order[j], t.order[i]
		})
		for _, exampleIndex := range t.order {
			t.update(exampleIndex)
		}
	}
}

func newTrainingRNG(seed int64) *rand.Rand {
	value := uint64(seed)
	return rand.New(rand.NewPCG(value, value^0x9e3779b97f4a7c15))
}

func (t *trainer) update(exampleIndex int) {
	vector := t.docs[exampleIndex]
	actual := t.targets[exampleIndex]

	accumulateLogits(t.weights, t.bias, vector, t.classCount, t.logits)
	if !softmaxProbabilities(t.logits, t.probs) {
		return
	}

	sampleWeight := float64(t.classWeights[actual])
	for class := range t.classCount {
		target := 0.0
		if class == actual {
			target = 1
		}
		delta := sampleWeight * (t.probs[class] - target)
		t.deltas[class] = delta
		adagradUpdate(&t.bias[class], &t.biasSquares[class], delta, t.opts.LearningRate)
	}

	for _, f := range vector {
		base := int(f.index) * t.classCount
		value := float64(f.value)
		for class := range t.classCount {
			position := base + class
			current := float64(t.weights[position])
			gradient := t.deltas[class]*value + t.opts.L2*current
			adagradUpdate(
				&t.weights[position],
				&t.weightSquares[position],
				gradient,
				t.opts.LearningRate,
			)
		}
	}
}

// adagradUpdate делает один шаг AdaGrad для одного параметра.
func adagradUpdate(value, squaredGradient *float32, gradient, learningRate float64) {
	sumSquares := float64(*squaredGradient) + gradient*gradient
	*squaredGradient = float32(sumSquares)
	*value -= float32(learningRate * gradient / math.Sqrt(sumSquares+adagradEpsilon))
}
