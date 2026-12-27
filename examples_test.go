package ticketclassifier

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"ticket_classifier/categories"
	"ticket_classifier/classifier"
)

func writeExampleWorkbook(t *testing.T, headers []interface{}, rows [][]interface{}) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "examples.xlsx")
	workbook := excelize.NewFile()
	defer workbook.Close()
	sheet := workbook.GetSheetName(0)
	if err := workbook.SetSheetRow(sheet, "A1", &headers); err != nil {
		t.Fatal(err)
	}
	for i, row := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		if err := workbook.SetSheetRow(sheet, cell, &row); err != nil {
			t.Fatal(err)
		}
	}
	if err := workbook.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadTrainingExamplesIgnoresSourceCategoryColumn(t *testing.T) {
	path := writeExampleWorkbook(t,
		[]interface{}{"Описание", "Категория"},
		[][]interface{}{
			{"wi-fi не работает", "Инцидент"},
			{"непонятный текст", "Инцидент"},
		},
	)
	examples, err := LoadTrainingExamples(path, DefaultConfig())
	if err != nil {
		t.Fatalf("LoadTrainingExamples: %v", err)
	}
	if len(examples) != 1 {
		t.Fatalf("примеров: %d, ожидалось 1: %+v", len(examples), examples)
	}
	if examples[0].Label != "Связь" {
		t.Errorf("исходная колонка «Категория» не должна перекрывать правила: %+v", examples[0])
	}
}

func TestLoadTrainingExamplesUsesExplicitLastCategoryColumn(t *testing.T) {
	path := writeExampleWorkbook(t,
		[]interface{}{"Описание", "Категория", "Категория"},
		[][]interface{}{
			{"wi-fi не работает", "Инцидент", "Ручная"},
			{"wi-fi не работает", "Инцидент", "Не классифицировано"},
			{"непонятный текст", "Инцидент", ""},
			{"непонятный текст", "Инцидент", "Ручная2"},
		},
	)
	examples, err := LoadTrainingExamplesWithOptions(path, DefaultConfig(), ExampleOptions{CategoryColumn: "Категория"})
	if err != nil {
		t.Fatalf("LoadTrainingExamplesWithOptions: %v", err)
	}
	if len(examples) != 3 {
		t.Fatalf("примеров: %d, ожидалось 3: %+v", len(examples), examples)
	}
	if examples[0].Label != "Ручная" {
		t.Errorf("последняя колонка категории не выбрана: %+v", examples[0])
	}
	if examples[1].Label != "Связь" {
		t.Errorf("пустая/неклассифицированная метка не заполнена правилами: %+v", examples[1])
	}
	if examples[2].Label != "Ручная2" {
		t.Errorf("явная ручная метка потеряна: %+v", examples[2])
	}
}

func TestLoadTrainingExamplesWithoutCategoryColumn(t *testing.T) {
	path := writeExampleWorkbook(t,
		[]interface{}{"Описание"},
		[][]interface{}{
			{"wi-fi не работает"},
			{"непонятный текст"},
		},
	)
	examples, err := LoadTrainingExamples(path, DefaultConfig())
	if err != nil {
		t.Fatalf("LoadTrainingExamples: %v", err)
	}
	if len(examples) != 1 || examples[0].Label != "Связь" {
		t.Fatalf("ожидалась одна размеченная заявка «Связь», получено %+v", examples)
	}
}

func TestLoadTrainingExamplesErrors(t *testing.T) {
	path := writeExampleWorkbook(t, []interface{}{"Номер"}, [][]interface{}{{"1"}})
	if _, err := LoadTrainingExamples(path, DefaultConfig()); err == nil || !strings.Contains(err.Error(), "Описание") {
		t.Fatalf("ожидалась ошибка про описание, получено %v", err)
	}

	empty := writeExampleWorkbook(t, []interface{}{"Описание"}, [][]interface{}{{"совсем непонятный текст"}})
	if _, err := LoadTrainingExamples(empty, DefaultConfig()); err == nil || !strings.Contains(err.Error(), "нет размеченных") {
		t.Fatalf("ожидалась ошибка про отсутствие примеров, получено %v", err)
	}
	if _, err := LoadTrainingExamplesWithOptions(empty, DefaultConfig(), ExampleOptions{CategoryColumn: "Нет такой"}); err == nil || !strings.Contains(err.Error(), "не найдена") {
		t.Fatalf("ожидалась ошибка про отсутствующую колонку меток, получено %v", err)
	}
}

func TestClassifyFileHybridWithRulesOnly(t *testing.T) {
	path := writeExampleWorkbook(t,
		[]interface{}{"Время создания", "Описание"},
		[][]interface{}{
			{"29.06.2026", "wi-fi не работает"},
			{"", "непонятный текст"},
		},
	)
	hybrid, err := classifier.NewHybrid(DefaultConfig(), nil, classifier.DefaultHybridOptions())
	if err != nil {
		t.Fatalf("NewHybrid: %v", err)
	}
	result, err := ClassifyFileHybrid(path, hybrid)
	if err != nil {
		t.Fatalf("ClassifyFileHybrid: %v", err)
	}
	if len(result.Rows) != 2 {
		t.Fatalf("строк: %d", len(result.Rows))
	}
	if result.Rows[0].Category != "Связь" || result.Rows[0].Source != classifier.SourceRule {
		t.Errorf("первая строка: %+v", result.Rows[0])
	}
	if result.Rows[1].Category != categories.Unclassified || result.Rows[1].Source != classifier.SourceUnclassified {
		t.Errorf("вторая строка: %+v", result.Rows[1])
	}
}

func TestClassifyFileHybridUsesModelForResidual(t *testing.T) {
	cfg := &categories.Config{
		Version: 2,
		Categories: []categories.Rule{
			{Name: "Только правила", Include: []string{"слово-правило"}, Weight: 1},
			{Name: "Модельная", Include: []string{"__модельная_не_встречается__"}, Weight: 1},
			{Name: "Другая", Include: []string{"__другая_не_встречается__"}, Weight: 1},
		},
	}
	opts := classifier.DefaultTrainOptions()
	opts.HashBits = 12
	opts.Epochs = 25
	opts.LearningRate = 0.3
	model, err := classifier.Train([]classifier.Example{
		{Text: "уникальная модельная фраза", Label: "Модельная"},
		{Text: "другая уникальная модельная фраза", Label: "Модельная"},
		{Text: "совершенно иной текст кассы", Label: "Другая"},
		{Text: "иной текст терминала", Label: "Другая"},
	}, opts)
	if err != nil {
		t.Fatalf("Train: %v", err)
	}
	hybrid, err := classifier.NewHybrid(cfg, model, classifier.HybridOptions{Threshold: 0.5, Margin: 0.05})
	if err != nil {
		t.Fatalf("NewHybrid: %v", err)
	}
	path := writeExampleWorkbook(t,
		[]interface{}{"Описание"},
		[][]interface{}{
			{"слово-правило"},
			{"уникальная модельная фраза"},
		},
	)
	result, err := ClassifyFileHybrid(path, hybrid)
	if err != nil {
		t.Fatalf("ClassifyFileHybrid: %v", err)
	}
	if result.Rows[0].Source != classifier.SourceRule || result.Rows[0].Category != "Только правила" {
		t.Errorf("правило должно иметь приоритет: %+v", result.Rows[0])
	}
	if result.Rows[1].Source != classifier.SourceModel || result.Rows[1].Category != "Модельная" {
		t.Errorf("остаток должен классифицировать модель: %+v", result.Rows[1])
	}
	if result.Rows[1].Confidence <= 0 {
		t.Errorf("уверенность модели не заполнена: %+v", result.Rows[1])
	}
}
