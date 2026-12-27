package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"ticket_classifier/categories"
	"ticket_classifier/classifier"
)

func writeGUIColumnsWorkbook(t *testing.T, headers []string, rows [][]any) string {
	t.Helper()
	workbook := excelize.NewFile()
	sheet := workbook.GetSheetName(0)
	allRows := make([][]any, 0, len(rows)+1)
	headerRow := make([]any, len(headers))
	for i, header := range headers {
		headerRow[i] = header
	}
	allRows = append(allRows, headerRow)
	allRows = append(allRows, rows...)
	for rowIdx, row := range allRows {
		cell, err := excelize.CoordinatesToCellName(1, rowIdx+1)
		if err != nil {
			t.Fatal(err)
		}
		if err := workbook.SetSheetRow(sheet, cell, &row); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "columns.xlsx")
	if err := workbook.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSettingsPersistenceValidationAndReset(t *testing.T) {
	service, configPath, _ := newTestService(t, testCategoriesConfig())
	settingsPath := filepath.Join(filepath.Dir(configPath), "settings.json")

	initial := service.GetSettings()
	if initial.Settings.DescriptionColumn != "Описание" {
		t.Fatalf("описание по умолчанию: %q", initial.Settings.DescriptionColumn)
	}
	if initial.Settings.QueueColumn != "Рабочая группа исполнителя" {
		t.Fatalf("колонка очереди по умолчанию: %q", initial.Settings.QueueColumn)
	}
	if initial.Settings.Threshold != 0.6 {
		t.Fatalf("порог уверенности по умолчанию: %v", initial.Settings.Threshold)
	}
	if initial.Settings.HybridEnabled {
		t.Fatal("без файла модели гибридный режим по умолчанию должен быть выключен")
	}

	custom := initial.Settings
	custom.DescriptionColumn = "Текст заявки"
	custom.UseQueue = true
	custom.QueueColumn = "Очередь"
	custom.ContextColumns = []string{"Услуга", " Услуга ", "Тип события"}
	custom.ModelPath = "custom.model"
	custom.Threshold = 0.8
	custom.Margin = 0.2
	custom.TrainEpochs = 5
	custom.TrainHoldout = 0.1
	state, err := service.SetSettings(custom)
	if err != nil {
		t.Fatalf("SetSettings: %v", err)
	}
	if state.Settings.DescriptionColumn != "Текст заявки" ||
		!state.Settings.UseQueue ||
		len(state.Settings.ContextColumns) != 2 ||
		state.Settings.Threshold != 0.8 {
		t.Fatalf("настройки не применились: %+v", state.Settings)
	}
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("settings.json не создан: %v", err)
	}
	if !strings.Contains(string(raw), `"description_column": "Текст заявки"`) ||
		!strings.Contains(string(raw), `"queue_column": "Очередь"`) {
		t.Errorf("содержимое settings.json: %s", raw)
	}

	invalidCases := []struct {
		name   string
		mutate func(*AppSettings)
	}{
		{"пустое описание", func(s *AppSettings) { s.DescriptionColumn = " " }},
		{"пустая очередь", func(s *AppSettings) { s.QueueColumn = " " }},
		{"порог 0", func(s *AppSettings) { s.Threshold = 0 }},
		{"порог > 1", func(s *AppSettings) { s.Threshold = 1.1 }},
		{"margin < 0", func(s *AppSettings) { s.Margin = -0.1 }},
		{"margin > 1", func(s *AppSettings) { s.Margin = 1.1 }},
		{"путь модели пуст при гибриде", func(s *AppSettings) {
			s.HybridEnabled = true
			s.ModelPath = " "
		}},
		{"эпох 0", func(s *AppSettings) { s.TrainEpochs = 0 }},
		{"holdout 1", func(s *AppSettings) { s.TrainHoldout = 1 }},
	}
	for _, tc := range invalidCases {
		bad := state.Settings
		tc.mutate(&bad)
		if _, err := service.SetSettings(bad); err == nil {
			t.Errorf("%s: ожидалась ошибка валидации", tc.name)
		}
	}
	if got := service.GetSettings().Settings.DescriptionColumn; got != "Текст заявки" {
		t.Errorf("невалидное сохранение не должно менять состояние: %q", got)
	}

	reset, err := service.ResetSettings()
	if err != nil {
		t.Fatalf("ResetSettings: %v", err)
	}
	if reset.Settings.DescriptionColumn != "Описание" || reset.Settings.UseQueue {
		t.Fatalf("сброс настроек: %+v", reset.Settings)
	}
}

func TestSettingsExplicitZeroMarginSurvivesReload(t *testing.T) {
	service, configPath, _ := newTestService(t, testCategoriesConfig())
	settingsPath := filepath.Join(filepath.Dir(configPath), "settings.json")
	if err := os.WriteFile(settingsPath, []byte(`{"description_column":"Описание","margin":0,"hybrid_enabled":false}`), 0o644); err != nil {
		t.Fatal(err)
	}

	restarted := newAppService(configPath, configPath+".default", testCategoriesConfig())
	state := restarted.GetSettings()
	if state.Settings.Margin != 0 {
		t.Fatalf("явный margin=0 потерялся при загрузке: %v", state.Settings.Margin)
	}
	if state.LoadError != "" {
		t.Fatalf("неожиданная ошибка загрузки: %s", state.LoadError)
	}
	_ = service
}

func TestCustomColumnsQueueFallbackAndWarnings(t *testing.T) {
	path := writeGUIColumnsWorkbook(t,
		[]string{"Текст заявки", "Очередь", "Время создания"},
		[][]any{
			{"wi-fi не работает", "ИРИС-НСИ", "12.07.2026 10:00:00"},
			{"непонятная ситуация", "ИРИС-НСИ", "13.07.2026 10:00:00"},
			{"шум", "Другая очередь", "14.07.2026 10:00:00"},
		},
	)
	cfg := &categories.Config{
		Version: 1,
		Categories: []categories.Rule{
			{Name: "Связь", Include: []string{"wi-fi"}, Weight: 1, Priority: 10},
			{Name: "НСИ", Include: []string{"нси"}, Weight: 1, Priority: 20},
		},
	}
	service, _, _ := newTestService(t, cfg)

	inspections := service.InspectFiles([]string{path})
	if len(inspections) != 1 || inspections[0].Error != "" {
		t.Fatalf("InspectFiles: %+v", inspections)
	}
	if len(inspections[0].Headers) != 3 || inspections[0].Headers[0] != "Текст заявки" {
		t.Errorf("заголовки: %v", inspections[0].Headers)
	}
	if inspections[0].DateColumn == nil || *inspections[0].DateColumn != "Время создания" {
		t.Errorf("колонка даты: %v", inspections[0].DateColumn)
	}

	settings := service.GetSettings().Settings
	settings.DescriptionColumn = "Текст заявки"
	settings.UseQueue = true
	settings.QueueColumn = "Очередь"
	settings.HybridEnabled = false
	if _, err := service.SetSettings(settings); err != nil {
		t.Fatalf("SetSettings: %v", err)
	}

	summaries, err := service.ClassifyFiles([]string{path})
	if err != nil {
		t.Fatalf("ClassifyFiles: %v", err)
	}
	summary := summaries[0]
	if summary.Mode != "rules" {
		t.Errorf("режим: %q", summary.Mode)
	}
	if summary.CategoryCount["Связь"] != 1 || summary.CategoryCount["НСИ"] != 1 ||
		summary.CategoryCount[categories.Unclassified] != 1 {
		t.Errorf("категории: %+v", summary.CategoryCount)
	}
	if summary.Sources["rule"] != 2 || summary.Sources["unclassified"] != 1 {
		t.Errorf("источники: %+v", summary.Sources)
	}
	if len(summary.Warnings) != 0 {
		t.Errorf("предупреждения: %v", summary.Warnings)
	}

	page := service.GetClassifiedPage(0, 1, 50, "", "", "", "")
	if len(page.Rows) != 3 || len(page.RowMeta) != 3 {
		t.Fatalf("страница: rows=%d meta=%d", len(page.Rows), len(page.RowMeta))
	}
	if page.RowMeta[0].Source != classifier.SourceRule || page.RowMeta[1].Source != classifier.SourceRule {
		t.Errorf("row_meta: %+v", page.RowMeta)
	}

	// Смена настроек сбрасывает старые результаты
	settings.ContextColumns = []string{"Услуга"}
	if _, err := service.SetSettings(settings); err != nil {
		t.Fatalf("SetSettings(context): %v", err)
	}
	if old := service.GetClassifiedPage(0, 1, 50, "", "", "", ""); old.TotalFile != 0 {
		t.Errorf("после смены настроек старые результаты должны сбрасываться: %+v", old)
	}

	summaries, err = service.ClassifyFiles([]string{path})
	if err != nil {
		t.Fatalf("ClassifyFiles(missing context): %v", err)
	}
	if len(summaries[0].Warnings) != 1 ||
		!strings.Contains(summaries[0].Warnings[0], "Услуга") {
		t.Errorf("ожидалось предупреждение о колонке контекста: %v", summaries[0].Warnings)
	}

	settings.DescriptionColumn = "Нет такой колонки"
	if _, err := service.SetSettings(settings); err != nil {
		t.Fatalf("SetSettings(bad description): %v", err)
	}
	if _, err := service.ClassifyFiles([]string{path}); err == nil ||
		!strings.Contains(err.Error(), "Доступные колонки") {
		t.Errorf("ошибка должна перечислять доступные колонки: %v", err)
	}
}

func TestHybridClassificationInService(t *testing.T) {
	cfg := &categories.Config{
		Version: 1,
		Categories: []categories.Rule{
			{Name: "Связь", Include: []string{"wi-fi"}, Weight: 1, Priority: 10},
			{Name: "КАСУ", Include: []string{"касс"}, Weight: 1, Priority: 20},
		},
	}
	service, _, _ := newTestService(t, cfg)
	modelPath := filepath.Join(filepath.Dir(service.settingsPath), "tiny.model")
	trainTinyModel(t, modelPath)

	settings := service.GetSettings().Settings
	settings.HybridEnabled = true
	settings.ModelPath = "tiny.model"
	settings.Threshold = 0.5
	settings.Margin = 0.05
	if _, err := service.SetSettings(settings); err != nil {
		t.Fatalf("SetSettings: %v", err)
	}
	state := service.GetSettings()
	if !state.Model.Exists || !state.Model.Loaded || len(state.Model.Classes) != 2 {
		t.Fatalf("модель должна загружаться: %+v", state.Model)
	}

	path := writeTicketWorkbook(t, [][]any{{"антенна роутер сигнал", "12.07.2026 10:00:00"}})
	summaries, err := service.ClassifyFiles([]string{path})
	if err != nil {
		t.Fatalf("ClassifyFiles: %v", err)
	}
	if summaries[0].Mode != "hybrid" || summaries[0].Sources[classifier.SourceModel] != 1 {
		t.Fatalf("неожиданная сводка гибрида: %+v", summaries[0])
	}
	page := service.GetClassifiedPage(0, 1, 50, "", "", "", "")
	if len(page.RowMeta) != 1 || page.RowMeta[0].Source != classifier.SourceModel ||
		page.RowMeta[0].Confidence < 0.5 {
		t.Errorf("row_meta гибрида: %+v", page.RowMeta)
	}
	if page.Rows[0][1] != "Связь" {
		t.Errorf("категория модели: %v", page.Rows[0][1])
	}

	settings.ModelPath = "missing.model"
	if _, err := service.SetSettings(settings); err != nil {
		t.Fatalf("SetSettings(missing): %v", err)
	}
	if _, err := service.ClassifyFiles([]string{path}); err == nil ||
		!strings.Contains(err.Error(), "модель недоступна") {
		t.Errorf("ожидалась понятная ошибка о недоступной модели: %v", err)
	}
}

func TestTrainModelFromGUI(t *testing.T) {
	service, _, _ := newTestService(t, testCategoriesConfig())
	settings := service.GetSettings().Settings
	settings.ModelPath = "trained.model"
	settings.HybridEnabled = false
	settings.TrainEpochs = 3
	settings.TrainHoldout = 0.25
	if _, err := service.SetSettings(settings); err != nil {
		t.Fatalf("SetSettings: %v", err)
	}

	rows := make([][]any, 0, 24)
	for i := range 12 {
		rows = append(rows,
			[]any{fmt.Sprintf("wi-fi не работает, вариант %d", i), "12.07.2026 10:00:00"},
			[]any{fmt.Sprintf("не печатает касса, вариант %d", i), "13.07.2026 10:00:00"},
		)
	}
	path := writeTicketWorkbook(t, rows)
	report, err := service.TrainModel([]string{path})
	if err != nil {
		t.Fatalf("TrainModel: %v", err)
	}
	if report.Examples != 24 || report.Classes != 2 {
		t.Errorf("отчёт обучения: %+v", report)
	}
	if report.Holdout == nil {
		t.Error("для выборки из 24 заявок ожидалась оценка holdout")
	}
	if _, err := os.Stat(report.ModelPath); err != nil {
		t.Fatalf("файл модели не создан: %v", err)
	}
	state := service.GetSettings()
	if !state.Settings.HybridEnabled || !state.Model.Loaded || len(state.Model.Classes) != 2 {
		t.Fatalf("после обучения гибрид должен быть включён: %+v", state)
	}
	if summaries, err := service.ClassifyFiles([]string{path}); err != nil || summaries[0].Mode != "hybrid" {
		t.Fatalf("классификация после обучения: %v, %+v", err, summaries)
	}
	if _, err := service.TrainModel(nil); err != nil {
		// lastPaths уже сохранён после классификации — обучение повторно допустимо
		t.Fatalf("TrainModel по последним путям: %v", err)
	}
}

func trainTinyModel(t *testing.T, path string) {
	t.Helper()
	examples := make([]classifier.Example, 0, 40)
	for range 20 {
		examples = append(examples,
			classifier.Example{Text: "антенна роутер сигнал мачта", Label: "Связь"},
			classifier.Example{Text: "чек касса фискальный документ", Label: "КАСУ"},
		)
	}
	opts := classifier.DefaultTrainOptions()
	opts.Epochs = 40
	opts.HashBits = 12
	opts.MaxTokens = 50
	model, err := classifier.Train(examples, opts)
	if err != nil {
		t.Fatalf("Train tiny model: %v", err)
	}
	if err := model.Save(path); err != nil {
		t.Fatalf("Save tiny model: %v", err)
	}
}
