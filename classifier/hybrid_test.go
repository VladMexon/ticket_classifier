package classifier

import (
	"testing"

	"ticket_classifier/categories"
)

func testHybridModel() *Model {
	const hashBits = 8
	dim := 1 << hashBits
	betaBucket := hashWord("beta") & uint32(dim-1)
	model := &Model{
		formatVersion: modelFormatVersion,
		spec: vectorizerSpec{
			hashBits:  hashBits,
			maxTokens: 50,
			charMin:   4,
			charMax:   4,
		},
		labels:  []string{"A", "B"},
		idf:     make([]float32, dim),
		weights: make([]float32, dim*2),
		bias:    make([]float32, 2),
	}
	model.idf[betaBucket] = 1
	model.weights[int(betaBucket)*2+1] = 2 // beta -> B, confidence ≈ 0.88
	return model
}

func hybridTestConfig() *categories.Config {
	return &categories.Config{
		Version: 2,
		Categories: []categories.Rule{
			{Name: "A", Include: []string{"alpha"}, Weight: 1, Priority: 1},
			{Name: "B", Include: []string{"gamma"}, Weight: 1, Priority: 2},
		},
	}
}

func TestHybridRulesTakePriority(t *testing.T) {
	hybrid, err := NewHybrid(hybridTestConfig(), testHybridModel(), DefaultHybridOptions())
	if err != nil {
		t.Fatalf("NewHybrid: %v", err)
	}
	result := hybrid.Classify("alpha неизвестное")
	if result.Category != "A" || result.Source != SourceRule {
		t.Fatalf("ожидалось правило A, получено %+v", result)
	}
	result = hybrid.Classify("нет правил и признаков")
	if result.Category != categories.Unclassified || result.Source != SourceUnclassified {
		t.Fatalf("ожидалось не классифицировано, получено %+v", result)
	}
}

func TestHybridModelClassifiesResidualWithThreshold(t *testing.T) {
	hybrid, err := NewHybrid(hybridTestConfig(), testHybridModel(), DefaultHybridOptions())
	if err != nil {
		t.Fatalf("NewHybrid: %v", err)
	}
	result := hybrid.Classify("beta")
	if result.Category != "B" || result.Source != SourceModel {
		t.Fatalf("ожидалась модель B, получено %+v", result)
	}
	if result.Confidence < 0.8 || result.Confidence > 0.95 {
		t.Errorf("неожиданная уверенность: %v", result.Confidence)
	}

	strict, err := NewHybrid(hybridTestConfig(), testHybridModel(), HybridOptions{Threshold: 0.95, Margin: 0})
	if err != nil {
		t.Fatalf("NewHybrid strict: %v", err)
	}
	if got := strict.Classify("beta"); got.Category != categories.Unclassified || got.Source != SourceUnclassified {
		t.Fatalf("низкая уверенность должна оставлять заявку неклассифицированной: %+v", got)
	}

	wideMargin, err := NewHybrid(hybridTestConfig(), testHybridModel(), HybridOptions{Threshold: 0.5, Margin: 0.9})
	if err != nil {
		t.Fatalf("NewHybrid margin: %v", err)
	}
	if got := wideMargin.Classify("beta"); got.Category != categories.Unclassified {
		t.Fatalf("маленький margin должен оставлять заявку неклассифицированной: %+v", got)
	}
}

func TestHybridTieUsesModelOrPriority(t *testing.T) {
	cfg := &categories.Config{
		Version: 2,
		Categories: []categories.Rule{
			{Name: "A", Include: []string{"общий"}, Weight: 1, Priority: 1},
			{Name: "B", Include: []string{"общий"}, Weight: 1, Priority: 2},
		},
	}
	hybrid, err := NewHybrid(cfg, testHybridModel(), DefaultHybridOptions())
	if err != nil {
		t.Fatalf("NewHybrid: %v", err)
	}
	result := hybrid.Classify("общий beta")
	if result.Category != "B" || result.Source != SourceModel {
		t.Fatalf("ничья должна разрешаться уверенной моделью: %+v", result)
	}

	withoutModel, err := NewHybrid(cfg, nil, DefaultHybridOptions())
	if err != nil {
		t.Fatalf("NewHybrid без модели: %v", err)
	}
	result = withoutModel.Classify("общий beta")
	if result.Category != "A" || result.Source != SourceRule {
		t.Fatalf("без модели ничья должна решаться приоритетом: %+v", result)
	}

	agreedCfg := &categories.Config{
		Version: 2,
		Categories: []categories.Rule{
			{Name: "A", Include: []string{"общий"}, Weight: 1, Priority: 2},
			{Name: "B", Include: []string{"общий"}, Weight: 1, Priority: 1},
		},
	}
	agreed, err := NewHybrid(agreedCfg, testHybridModel(), DefaultHybridOptions())
	if err != nil {
		t.Fatalf("NewHybrid agreed: %v", err)
	}
	result = agreed.Classify("общий beta")
	if result.Category != "B" || result.Source != SourceRule {
		t.Fatalf("если модель подтверждает правило, источник должен остаться rule: %+v", result)
	}
}

func TestHybridModelRespectsRuleExclusions(t *testing.T) {
	cfg := &categories.Config{
		Version: 2,
		Categories: []categories.Rule{
			{Name: "A", Include: []string{"alpha"}, Weight: 1, Priority: 1},
			{Name: "B", Include: []string{"gamma"}, Exclude: []string{"beta"}, Weight: 1, Priority: 2},
		},
	}
	hybrid, err := NewHybrid(cfg, testHybridModel(), DefaultHybridOptions())
	if err != nil {
		t.Fatalf("NewHybrid: %v", err)
	}
	result := hybrid.Classify("beta")
	if result.Category != categories.Unclassified || result.Source != SourceUnclassified {
		t.Fatalf("исключение категории B должно блокировать предсказание модели: %+v", result)
	}
}

func TestNewHybridValidation(t *testing.T) {
	cfg := hybridTestConfig()
	if _, err := NewHybrid(nil, nil, DefaultHybridOptions()); err == nil {
		t.Fatal("ожидалась ошибка для nil cfg")
	}
	if _, err := NewHybrid(cfg, nil, HybridOptions{Threshold: 0, Margin: 0}); err == nil {
		t.Fatal("ожидалась ошибка для нулевого threshold")
	}
	if _, err := NewHybrid(cfg, nil, HybridOptions{Threshold: 0.5, Margin: 1.5}); err == nil {
		t.Fatal("ожидалась ошибка для margin > 1")
	}
}
