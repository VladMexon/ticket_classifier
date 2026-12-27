package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"ticket_classifier"
	"ticket_classifier/categories"
)

func TestClassifyFilesSummariesAndPageFiltering(t *testing.T) {
	path := writeTicketWorkbook(t, [][]any{
		{"wi-fi не работает", "12.07.2026 10:00:00", "1"},
		{"не печатает касса", "15.08.2026 11:30:00", "2"},
		{"wi-fi касса одновременно", "01.09.2026 09:00:00", "3"},
		{"непонятная заявка", "не дата", "4"},
		{"проверить wi-fi", "20.07.2026 12:00:00", "5"},
	})

	cfg := testCategoriesConfig()
	service, _, _ := newTestService(t, cfg)

	summaries, err := service.ClassifyFiles([]string{path})
	if err != nil {
		t.Fatalf("ClassifyFiles: %v", err)
	}
	if len(summaries) != 1 {
		t.Fatalf("сводок: %d, ожидалась 1", len(summaries))
	}
	summary := summaries[0]
	if summary.SourceName != filepath.Base(path) || summary.Total != 5 {
		t.Fatalf("неожиданная сводка: %+v", summary)
	}
	if summary.DatedRows != 4 {
		t.Errorf("распознанных дат: %d, ожидалось 4", summary.DatedRows)
	}
	if summary.DateColumn == nil || *summary.DateColumn != "Время создания" {
		t.Errorf("колонка даты: %v", summary.DateColumn)
	}
	if summary.DateFrom == nil || *summary.DateFrom != "2026-07-12" ||
		summary.DateTo == nil || *summary.DateTo != "2026-09-01" {
		t.Errorf("границы периода: %v — %v", summary.DateFrom, summary.DateTo)
	}
	if summary.CategoryCount["Связь"] != 3 || summary.CategoryCount["КАСУ"] != 1 ||
		summary.CategoryCount[categories.Unclassified] != 1 {
		t.Errorf("распределение категорий: %+v", summary.CategoryCount)
	}

	page := service.GetClassifiedPage(0, 1, 2, "", "", "", "")
	if page.TotalFile != 5 || page.TotalFiltered != 5 || page.TotalPages != 3 || page.Page != 1 {
		t.Fatalf("неожиданная пагинация: %+v", page)
	}
	if len(page.Rows) != 2 {
		t.Fatalf("строк на странице: %d, ожидалось 2", len(page.Rows))
	}
	cells, ok := page.Rows[0][0].([]string)
	if !ok || len(cells) != 3 || cells[0] != "wi-fi не работает" {
		t.Fatalf("строка должна быть парой [ячейки, категория]: %#v", page.Rows[0])
	}
	if page.Rows[0][1] != "Связь" {
		t.Errorf("категория первой строки: %v", page.Rows[0][1])
	}
	if strings.Join(page.Categories, ",") != "КАСУ,Не классифицировано,Связь" {
		t.Errorf("категории не отсортированы: %v", page.Categories)
	}

	lastPage := service.GetClassifiedPage(0, 99, 2, "", "", "", "")
	if lastPage.Page != 3 || len(lastPage.Rows) != 1 {
		t.Fatalf("последняя страница: %+v", lastPage)
	}

	matching := service.GetClassifiedPage(0, 1, 50, "wi-fi", "Связь", "2026-07-01", "2026-07-31")
	if matching.TotalFiltered != 2 || len(matching.Rows) != 2 {
		t.Fatalf("фильтр поиск+категория+период: %+v", matching)
	}
	if matching.RowsWithoutDate != 1 {
		t.Errorf("строк без даты при заданном периоде: %d, ожидалась 1", matching.RowsWithoutDate)
	}
}

func TestDatasetFilteringAndGrouping(t *testing.T) {
	path := writeTicketWorkbook(t, [][]any{
		{"wi-fi не работает", "12.07.2026 10:00:00", "1"},
		{"не печатает касса", "15.08.2026 11:30:00", "2"},
		{"wi-fi касса одновременно", "01.09.2026 09:00:00", "3"},
		{"непонятная заявка", "не дата", "4"},
		{"проверить wi-fi", "20.07.2026 12:00:00", "5"},
	})
	service, _, _ := newTestService(t, testCategoriesConfig())
	if _, err := service.ClassifyFiles([]string{path}); err != nil {
		t.Fatalf("ClassifyFiles: %v", err)
	}

	dataset := service.GetDataset(0, "", "", "month")
	if dataset.TotalFile != 5 || dataset.TotalFiltered != 5 || dataset.DatedRows != 4 {
		t.Fatalf("неожиданные итоги dataset: %+v", dataset)
	}
	if dataset.DateFrom == nil || *dataset.DateFrom != "2026-07-12" ||
		dataset.DateTo == nil || *dataset.DateTo != "2026-09-01" {
		t.Errorf("границы периода: %v — %v", dataset.DateFrom, dataset.DateTo)
	}
	if len(dataset.Timeline) != 3 {
		t.Fatalf("точек по месяцам: %d, ожидалось 3: %+v", len(dataset.Timeline), dataset.Timeline)
	}
	if dataset.Timeline[0].Key != "2026-07" || dataset.Timeline[0].Count != 2 {
		t.Errorf("первая точка динамики: %+v", dataset.Timeline[0])
	}

	filtered := service.GetDataset(0, "2026-08-01", "2026-08-31", "month")
	if filtered.TotalFiltered != 1 || len(filtered.Timeline) != 1 ||
		filtered.CategoryCount["КАСУ"] != 1 {
		t.Fatalf("dataset за август: %+v", filtered)
	}

	weekly := service.GetDataset(0, "", "", "week")
	if weekly.GroupBy != "week" || len(weekly.Timeline) == 0 {
		t.Fatalf("недельная группировка: %+v", weekly)
	}
	weeklyCount := 0
	for _, point := range weekly.Timeline {
		weeklyCount += point.Count
	}
	if weeklyCount != 4 {
		t.Errorf("сумма по неделям: %d, ожидалось 4", weeklyCount)
	}
}

func TestEmptyServiceResponsesHaveEmptyCollections(t *testing.T) {
	service, _, _ := newTestService(t, testCategoriesConfig())

	page := service.GetClassifiedPage(0, 0, 0, "", "", "", "")
	if page.Page != 1 || page.PageSize != 1 || page.TotalPages != 0 {
		t.Fatalf("пустая страница: %+v", page)
	}
	if page.Headers == nil || page.Rows == nil || page.Categories == nil || page.Files == nil {
		t.Fatalf("коллекции пустого ответа не должны быть nil: %+v", page)
	}

	dataset := service.GetDataset(0, "", "", "")
	if dataset.GroupBy != "month" || dataset.CategoryCount == nil || dataset.Timeline == nil {
		t.Fatalf("пустой dataset: %+v", dataset)
	}
}

func TestCategoryEditorPersistenceAndReset(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "categories.toml")
	defaultPath := filepath.Join(dir, "categories.default.toml")
	service := newAppService(configPath, defaultPath, testCategoriesConfig())

	updated := `version = 2

[[category]]
name = "Обновлённая"
priority = 5
weight = 2
include = ["слово"]
exclude = ["исключение"]
`
	if err := service.SetCategories(updated); err != nil {
		t.Fatalf("SetCategories: %v", err)
	}
	saved, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("чтение сохранённого конфига: %v", err)
	}
	if string(saved) != updated {
		t.Errorf("файл конфига не совпал с сохранённым TOML: %q", saved)
	}
	if got := service.GetCategories(); len(got.Categories) != 1 || got.Categories[0].Name != "Обновлённая" {
		t.Fatalf("состояние после SetCategories: %+v", got)
	}
	if err := service.SetCategories("not = [valid"); err == nil {
		t.Fatal("невалидный TOML должен возвращать ошибку")
	}
	if got := service.GetCategories(); got.Categories[0].Name != "Обновлённая" {
		t.Fatalf("невалидный TOML не должен менять состояние: %+v", got)
	}

	if err := service.SetDefaultCategories(updated); err != nil {
		t.Fatalf("SetDefaultCategories: %v", err)
	}
	if _, err := os.Stat(defaultPath); err != nil {
		t.Fatalf("эталон не создан: %v", err)
	}
	if err := service.SetCategories(testSimpleTOML("Другая")); err != nil {
		t.Fatalf("SetCategories перед сбросом: %v", err)
	}

	outcome, err := service.ResetCategories()
	if err != nil {
		t.Fatalf("ResetCategories(user): %v", err)
	}
	if outcome.Source != "user" || len(outcome.Config.Categories) != 1 ||
		outcome.Config.Categories[0].Name != "Обновлённая" {
		t.Fatalf("сброс к пользовательскому эталону: %+v", outcome)
	}
	if got := service.GetCategories(); got.Categories[0].Name != "Обновлённая" {
		t.Fatalf("состояние после пользовательского сброса: %+v", got)
	}

	if err := os.Remove(defaultPath); err != nil {
		t.Fatalf("удаление эталона: %v", err)
	}
	outcome, err = service.ResetCategories()
	if err != nil {
		t.Fatalf("ResetCategories(factory): %v", err)
	}
	if outcome.Source != "factory" || len(outcome.Config.Categories) == 0 {
		t.Fatalf("сброс к встроенным правилам: %+v", outcome)
	}
	written, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("чтение конфига после factory-сброса: %v", err)
	}
	if string(written) != ticketclassifier.DefaultCategoriesTOML() {
		t.Error("после factory-сброса в configPath должен лежать встроенный categories.toml")
	}
}

func TestReloadCategoriesFromDisk(t *testing.T) {
	service, configPath, _ := newTestService(t, testCategoriesConfig())
	if err := os.WriteFile(configPath, []byte(testSimpleTOML("С диска")), 0o644); err != nil {
		t.Fatal(err)
	}
	reloaded, err := service.ReloadCategories()
	if err != nil {
		t.Fatalf("ReloadCategories: %v", err)
	}
	if len(reloaded.Categories) != 1 || reloaded.Categories[0].Name != "С диска" {
		t.Fatalf("перечитанные правила: %+v", reloaded.Categories)
	}
	if got := service.GetCategories(); got.Categories[0].Name != "С диска" {
		t.Fatalf("состояние сервиса: %+v", got.Categories)
	}

	if err := os.WriteFile(configPath, []byte("not = [valid"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ReloadCategories(); err == nil {
		t.Fatal("невалидный файл должен возвращать ошибку")
	}
	if got := service.GetCategories(); got.Categories[0].Name != "С диска" {
		t.Fatalf("ошибка чтения не должна менять текущие правила: %+v", got.Categories)
	}
}

func TestSaveReportFileUsesCacheAndClassifiesOnDemand(t *testing.T) {
	inputPath := writeTicketWorkbook(t, [][]any{
		{"wi-fi не работает", "12.07.2026 10:00:00"},
		{"не печатает касса", "15.08.2026 11:30:00"},
	})
	service, _, _ := newTestService(t, testCategoriesConfig())
	if _, err := service.ClassifyFiles([]string{inputPath}); err != nil {
		t.Fatalf("ClassifyFiles: %v", err)
	}

	outputPath := filepath.Join(t.TempDir(), "report.xlsx")
	resultPath, err := service.SaveReportFile(inputPath, outputPath, "2026-07-01", "2026-07-31", "month")
	if err != nil {
		t.Fatalf("SaveReportFile(cached): %v", err)
	}
	if resultPath != outputPath {
		t.Errorf("возвращённый путь: %q", resultPath)
	}
	assertReportSheets(t, outputPath)

	uncachedOutput := filepath.Join(t.TempDir(), "report-uncached.xlsx")
	if _, err := service.SaveReportFile(inputPath, uncachedOutput, "", "", "month"); err != nil {
		t.Fatalf("SaveReportFile(on demand): %v", err)
	}
	assertReportSheets(t, uncachedOutput)
}

func TestDialogMethodsRequireRunningApplication(t *testing.T) {
	service, _, _ := newTestService(t, testCategoriesConfig())
	if _, err := service.PickInputFiles(); err == nil {
		t.Error("PickInputFiles без приложения должна возвращать ошибку")
	}
	if _, err := service.PickSavePath("report.xlsx"); err == nil {
		t.Error("PickSavePath без приложения должна возвращать ошибку")
	}
}

func TestUserDefaultConfigPath(t *testing.T) {
	dir := t.TempDir()
	if got, want := userDefaultConfigPath(filepath.Join(dir, "categories.toml")),
		filepath.Join(dir, "categories.default.toml"); got != want {
		t.Errorf("userDefaultConfigPath(%q) = %q, ожидалось %q", filepath.Join(dir, "categories.toml"), got, want)
	}
	if got := userDefaultConfigPath("categories.toml"); got != "categories.default.toml" {
		t.Errorf("userDefaultConfigPath(relative) = %q", got)
	}
}

func newTestService(t *testing.T, cfg *categories.Config) (*AppService, string, string) {
	t.Helper()
	dir := t.TempDir()
	configPath := filepath.Join(dir, "categories.toml")
	defaultPath := filepath.Join(dir, "categories.default.toml")
	return newAppService(configPath, defaultPath, cfg), configPath, defaultPath
}

func testCategoriesConfig() *categories.Config {
	return &categories.Config{
		Version: 2,
		Categories: []categories.Rule{
			{Name: "Связь", Include: []string{"wi-fi"}, Weight: 1, Priority: 10},
			{Name: "КАСУ", Include: []string{"касс"}, Weight: 1, Priority: 20},
		},
	}
}

func testSimpleTOML(name string) string {
	return "version = 2\n\n[[category]]\nname = \"" + name + "\"\ninclude = [\"x\"]\n"
}

func writeTicketWorkbook(t *testing.T, rows [][]any) string {
	t.Helper()
	workbook := excelize.NewFile()
	sheet := workbook.GetSheetName(0)
	allRows := append([][]any{{"Описание", "Время создания", "Номер"}}, rows...)
	for rowIdx, row := range allRows {
		cell, err := excelize.CoordinatesToCellName(1, rowIdx+1)
		if err != nil {
			t.Fatalf("координата ячейки: %v", err)
		}
		if err := workbook.SetSheetRow(sheet, cell, &row); err != nil {
			t.Fatalf("запись строки: %v", err)
		}
	}
	path := filepath.Join(t.TempDir(), "tickets.xlsx")
	if err := workbook.SaveAs(path); err != nil {
		t.Fatalf("сохранение xlsx: %v", err)
	}
	return path
}

func assertReportSheets(t *testing.T, path string) {
	t.Helper()
	workbook, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("открытие отчёта %s: %v", path, err)
	}
	defer workbook.Close()
	sheets := workbook.GetSheetList()
	if len(sheets) != 2 || sheets[0] != "Данные" || sheets[1] != "Статистика" {
		t.Fatalf("листы отчёта: %v", sheets)
	}
}
