package classifier

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ticket_classifier/categories"
)

func sampleTrainingExamples() []Example {
	return []Example{
		{Text: "wi fi не работает интернет", Label: "Связь"},
		{Text: "нет интернета wi fi", Label: "Связь"},
		{Text: "пропала связь интернет", Label: "Связь"},
		{Text: "роутер wi fi не отвечает", Label: "Связь"},
		{Text: "принтер не печатает документы", Label: "Печать"},
		{Text: "мфу не печатает", Label: "Печать"},
		{Text: "ошибка печати принтер", Label: "Печать"},
		{Text: "не печатает принтер", Label: "Печать"},
		{Text: "убрать цену 92 с стелы", Label: "Стелы"},
		{Text: "добавить строку 95 стела", Label: "Стелы"},
		{Text: "не отображается цена на стеле", Label: "Стелы"},
		{Text: "включить цену 100", Label: "Стелы"},
	}
}

func testTrainOptions() TrainOptions {
	opts := DefaultTrainOptions()
	opts.HashBits = 12
	opts.Epochs = 25
	opts.LearningRate = 0.3
	return opts
}

func TestTrainAndPredict(t *testing.T) {
	model, err := Train(sampleTrainingExamples(), testTrainOptions())
	if err != nil {
		t.Fatalf("Train: %v", err)
	}
	if len(model.Classes()) != 3 {
		t.Fatalf("классов: %d, ожидалось 3", len(model.Classes()))
	}

	cases := []struct {
		text string
		want string
	}{
		{"wi fi не работает интернет", "Связь"},
		{"принтер не печатает", "Печать"},
		{"убрать цену 92 с стелы", "Стелы"},
	}
	for _, tc := range cases {
		pred := model.Predict(tc.text)
		if pred.Category != tc.want {
			t.Errorf("Predict(%q) = %q (conf=%.3f), ожидалось %q", tc.text, pred.Category, pred.Confidence, tc.want)
		}
		if pred.Confidence <= 0 || pred.Confidence > 1 {
			t.Errorf("некорректная уверенность для %q: %v", tc.text, pred.Confidence)
		}
		if pred.Margin < 0 {
			t.Errorf("отрицательный margin для %q: %v", tc.text, pred.Margin)
		}
	}
}

func TestPredictWithoutFeatures(t *testing.T) {
	model, err := Train(sampleTrainingExamples(), testTrainOptions())
	if err != nil {
		t.Fatalf("Train: %v", err)
	}
	if pred := model.Predict(""); pred.Category != "" || pred.Confidence != 0 {
		t.Fatalf("пустой текст должен быть без признаков, получено %+v", pred)
	}
	if pred := model.Predict("   ---   "); pred.Category != "" || pred.Confidence != 0 {
		t.Fatalf("пунктуация должна быть без признаков, получено %+v", pred)
	}

	manual := &Model{
		formatVersion: modelFormatVersion,
		spec: vectorizerSpec{
			hashBits:  6,
			maxTokens: 20,
			charMin:   4,
			charMax:   4,
		},
		labels:  []string{"A", "B"},
		idf:     make([]float32, 1<<6),
		weights: make([]float32, (1<<6)*2),
		bias:    make([]float32, 2),
	}
	if pred := manual.Predict("совсем неизвестные слова"); pred.Category != "" || pred.Confidence != 0 {
		t.Fatalf("неизвестные признаки должны игнорироваться, получено %+v", pred)
	}
}

func TestTrainValidation(t *testing.T) {
	if _, err := Train(nil, testTrainOptions()); err == nil {
		t.Fatal("ожидалась ошибка для пустой выборки")
	}
	if _, err := Train([]Example{{Text: "один", Label: "A"}}, testTrainOptions()); err == nil || !strings.Contains(err.Error(), "минимум две") {
		t.Fatalf("ожидалась ошибка про две категории, получено %v", err)
	}
	if _, err := Train(sampleTrainingExamples(), TrainOptions{HashBits: 3}); err == nil {
		t.Fatal("ожидалась ошибка для слишком маленького hash-bits")
	}
}

func TestModelSaveLoadRoundTrip(t *testing.T) {
	model, err := Train(sampleTrainingExamples(), testTrainOptions())
	if err != nil {
		t.Fatalf("Train: %v", err)
	}
	path := filepath.Join(t.TempDir(), "nested", "classifier.model")
	if err := model.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := LoadModel(path)
	if err != nil {
		t.Fatalf("LoadModel: %v", err)
	}
	if strings.Join(loaded.Classes(), ",") != strings.Join(model.Classes(), ",") {
		t.Fatalf("классы после загрузки: %v", loaded.Classes())
	}
	for _, text := range []string{"wi fi не работает интернет", "принтер не печатает", "убрать цену 92 с стелы"} {
		before := model.Predict(text)
		after := loaded.Predict(text)
		if before.Category != after.Category || before.Confidence != after.Confidence {
			t.Errorf("предсказание изменилось для %q: %+v != %+v", text, before, after)
		}
	}
}

func TestLoadModelRejectsBrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.model")
	if err := os.WriteFile(path, []byte("not a model"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadModel(path); err == nil {
		t.Fatal("ожидалась ошибка для битого файла модели")
	}
}

func TestGroupSplitKeepsNormalizedDuplicatesTogether(t *testing.T) {
	examples := make([]Example, 0, 202)
	for i := 0; i < 200; i++ {
		examples = append(examples, Example{
			Text:  "уникальная заявка " + strings.Repeat("а", i%7+1) + " " + string(rune('а'+(i%30))),
			Label: "Класс",
		})
	}
	examples = append(examples,
		Example{Text: "Не работает Wi-Fi", Label: "Связь"},
		Example{Text: "не работает wi-fi", Label: "Связь"},
	)
	train, validation := GroupSplit(examples, 0.5)
	if len(train)+len(validation) != len(examples) {
		t.Fatalf("части потеряли примеры: %d + %d != %d", len(train), len(validation), len(examples))
	}
	inTrain := 0
	for _, ex := range train {
		if strings.Contains(strings.ToLower(ex.Text), "wi-fi") {
			inTrain++
		}
	}
	inValidation := 0
	for _, ex := range validation {
		if strings.Contains(strings.ToLower(ex.Text), "wi-fi") {
			inValidation++
		}
	}
	if inTrain != 0 && inTrain != 2 || inValidation != 0 && inValidation != 2 {
		t.Fatalf("дубликаты разъехались по частям: train=%d validation=%d", inTrain, inValidation)
	}
	if inTrain+inValidation != 2 {
		t.Fatalf("один из дубликатов потерян: train=%d validation=%d", inTrain, inValidation)
	}
	if _, validation := GroupSplit(examples, 0); len(validation) != 0 {
		t.Fatal("holdout=0 должен давать пустую validation")
	}
}

func TestEvaluateMetricsAndConfidence(t *testing.T) {
	labels := []string{"A", "B"}
	dim := 1 << 8
	betaBucket := hashWord("beta") & uint32(dim-1)
	model := &Model{
		formatVersion: modelFormatVersion,
		spec: vectorizerSpec{
			hashBits:  8,
			maxTokens: 50,
			charMin:   4,
			charMax:   4,
		},
		labels:  labels,
		idf:     make([]float32, dim),
		weights: make([]float32, dim*2),
		bias:    make([]float32, 2),
	}
	model.idf[betaBucket] = 1
	model.weights[int(betaBucket)*2+0] = 1.5 // beta -> A

	examples := []Example{
		{Text: "beta", Label: "A"},          // верно
		{Text: "beta", Label: "B"},          // неверно
		{Text: "нет признаков", Label: "B"}, // неверно, без признаков
		{Text: "beta", Label: categories.Unclassified},
	}
	ev := Evaluate(model, examples)
	if ev.Total != 3 || ev.Correct != 1 || ev.NoFeatures != 1 {
		t.Fatalf("неожиданные итоги: %+v", ev)
	}
	if ev.Confidence[0].Count != 1 || ev.Confidence[0].Correct != 0 {
		t.Errorf("корзина уверенности без признаков: %+v", ev.Confidence[0])
	}
	totalBucketCount := 0
	for _, bucket := range ev.Confidence {
		totalBucketCount += bucket.Count
	}
	if totalBucketCount != 3 {
		t.Errorf("сумма корзин уверенности = %d, ожидалось 3", totalBucketCount)
	}
	if len(ev.Classes) != 2 {
		t.Fatalf("классов в оценке: %d", len(ev.Classes))
	}
}
