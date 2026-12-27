package ticketclassifier

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"ticket_classifier/categories"
	"ticket_classifier/dates"
)

func dateAt(year int, month time.Month, day int) *time.Time {
	value := time.Date(year, month, day, 12, 0, 0, 0, time.UTC)
	return &value
}

// sampleResult — четыре заявки: июнь, две в июле (разные недели) и одна без даты.
func sampleResult() *ClassificationResult {
	dateColumn := "Время создания"
	return &ClassificationResult{
		Headers: []string{"Время создания", "Описание"},
		Rows: []Row{
			{Cells: []string{"29.06.2026", "wi-fi не работает"}, Category: "Связь"},
			{Cells: []string{"01.07.2026", "не печатает принтер"}, Category: "ВТ"},
			{Cells: []string{"15.07.2026", "wi-fi отвалился"}, Category: "Связь"},
			{Cells: []string{"", "нет даты"}, Category: categories.Unclassified},
		},
		Dates: []*time.Time{
			dateAt(2026, time.June, 29),
			dateAt(2026, time.July, 1),
			dateAt(2026, time.July, 15),
			nil,
		},
		DateColumn: &dateColumn,
		CategoryCount: map[string]int{
			"Связь":                 2,
			"ВТ":                    1,
			categories.Unclassified: 1,
		},
		SourceName: "sample.xlsx",
	}
}

func TestFilterRowsKeepsOnlyRowsInsideRange(t *testing.T) {
	result := sampleResult()
	from := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 7, 31, 0, 0, 0, 0, time.UTC)
	filtered := FilterRows(result, dates.DateFilter{From: &from, To: &to})

	if len(filtered.Rows) != 2 {
		t.Fatalf("отобрано %d строк, ожидалось 2", len(filtered.Rows))
	}
	if got := filtered.CategoryCount["Связь"]; got != 1 {
		t.Errorf("Связь = %d, ожидалось 1", got)
	}
	if got := filtered.CategoryCount["ВТ"]; got != 1 {
		t.Errorf("ВТ = %d, ожидалось 1", got)
	}
	if _, ok := filtered.CategoryCount[categories.Unclassified]; ok {
		t.Error("строка без даты не должна попадать в отбор")
	}
}

func TestRowsWithoutDateDroppedWhenRangeIsSet(t *testing.T) {
	result := sampleResult()
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	filtered := FilterRows(result, dates.DateFilter{From: &from})

	if len(filtered.Rows) != 3 {
		t.Fatalf("отобрано %d строк, ожидалось 3", len(filtered.Rows))
	}
	for i, date := range filtered.Dates {
		if date == nil {
			t.Errorf("строка %d без даты прошла при заданном диапазоне", i)
		}
	}
}

func TestEmptyFilterKeepsEverything(t *testing.T) {
	result := sampleResult()
	filtered := FilterRows(result, dates.DateFilter{})
	if len(filtered.Rows) != 4 {
		t.Fatalf("отобрано %d строк, ожидалось 4", len(filtered.Rows))
	}
}

func TestPeriodCountsAreChronological(t *testing.T) {
	result := sampleResult()
	filtered := FilterRows(result, dates.DateFilter{})

	months := PeriodCounts(&filtered, dates.GroupMonth)
	if len(months) != 2 {
		t.Fatalf("месяцев: %d, ожидалось 2", len(months))
	}
	if months[0].Key != "2026-06" || months[0].Label != "июнь 2026" || months[0].Count != 1 {
		t.Errorf("первый месяц: %+v", months[0])
	}
	if months[1].Key != "2026-07" || months[1].Count != 2 {
		t.Errorf("второй месяц: %+v", months[1])
	}

	weeks := PeriodCounts(&filtered, dates.GroupWeek)
	if len(weeks) != 2 {
		t.Fatalf("недель: %d, ожидалось 2", len(weeks))
	}
	if weeks[0].Key != "2026-W27" || weeks[0].Count != 2 || weeks[0].Label != "29.06–05.07.2026" {
		t.Errorf("первая неделя: %+v", weeks[0])
	}
	if weeks[1].Key != "2026-W29" || weeks[1].Count != 1 {
		t.Errorf("вторая неделя: %+v", weeks[1])
	}
}

func TestFilteredReportContainsOnlySelectedRows(t *testing.T) {
	result := sampleResult()
	from := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 7, 31, 0, 0, 0, 0, time.UTC)
	filter := dates.DateFilter{From: &from, To: &to}
	path := filepath.Join(t.TempDir(), "report.xlsx")

	if err := SaveReportFiltered(result, path, filter, dates.GroupWeek); err != nil {
		t.Fatalf("отчёт должен сохраниться: %v", err)
	}

	workbook, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("отчёт не читается: %v", err)
	}
	defer workbook.Close()

	sheets := workbook.GetSheetList()
	if len(sheets) != 2 || sheets[0] != "Данные" || sheets[1] != "Статистика" {
		t.Fatalf("листы книги: %v", sheets)
	}

	dataRows, err := workbook.GetRows("Данные", excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatalf("чтение листа «Данные»: %v", err)
	}
	// строка заголовков + две отобранные заявки (июньская и строка без даты отсеяны)
	if len(dataRows) != 3 {
		t.Fatalf("строк в листе «Данные»: %d, ожидалось 3", len(dataRows))
	}
	if dataRows[1][0] != "01.07.2026 00:00:00" {
		t.Errorf("дата в отчёте = %q, ожидалось читаемое значение", dataRows[1][0])
	}
	if dataRows[1][2] != "ВТ" {
		t.Errorf("категория = %q, ожидалось ВТ", dataRows[1][2])
	}

	statsRows, err := workbook.GetRows("Статистика", excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatalf("чтение листа «Статистика»: %v", err)
	}
	if len(statsRows) < 2 {
		t.Fatal("лист «Статистика» пуст")
	}
	caption := statsRows[1][0]
	if !strings.Contains(caption, "01.07.2026") || !strings.Contains(caption, "по неделям") {
		t.Errorf("шапка статистики: %q", caption)
	}

	assertReportCharts(t, path, "Динамика заявок по неделям")
}

func assertReportCharts(t *testing.T, path, lineTitle string) {
	t.Helper()
	archive, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("открытие xlsx как zip: %v", err)
	}
	defer archive.Close()

	var charts []string
	for _, file := range archive.File {
		if !strings.HasPrefix(file.Name, "xl/charts/chart") || !strings.HasSuffix(file.Name, ".xml") {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			t.Fatalf("чтение %s: %v", file.Name, err)
		}
		content, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil {
			t.Fatalf("чтение %s: %v", file.Name, err)
		}
		charts = append(charts, string(content))
	}

	if len(charts) != 3 {
		t.Fatalf("диаграмм в отчёте: %d, ожидалось 3", len(charts))
	}
	joined := strings.Join(charts, "\n")
	for _, marker := range []string{"doughnutChart", "barChart", "lineChart"} {
		if !strings.Contains(joined, marker) {
			t.Errorf("в отчёте нет диаграммы %s", marker)
		}
	}
	for _, title := range []string{
		"Распределение заявок по категориям",
		"Топ-10 категорий по количеству заявок",
		lineTitle,
	} {
		if !strings.Contains(joined, title) {
			t.Errorf("в отчёте нет заголовка диаграммы «%s»", title)
		}
	}
}

func TestClassifyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tickets.xlsx")
	workbook := excelize.NewFile()
	defer workbook.Close()

	sheet := workbook.GetSheetName(0)
	headers := []interface{}{"Время создания", "Описание", "Номер"}
	if err := workbook.SetSheetRow(sheet, "A1", &headers); err != nil {
		t.Fatal(err)
	}
	rows := [][]interface{}{
		{46204.000474537, "wi-fi не работает", "1"},
		{"25.06.2026 14:35:07", "не печатает принтер", "2"},
		{"", "непонятный текст без слов", "3"},
		{"30.06.2026", "сформировано отчет", "4"},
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

	cfg := DefaultConfig()
	result, err := ClassifyFile(path, cfg)
	if err != nil {
		t.Fatalf("ClassifyFile: %v", err)
	}

	if result.Total() != 4 || len(result.Rows) != 4 {
		t.Fatalf("строк: %d", result.Total())
	}
	if len(result.Headers) != 3 || result.Headers[0] != "Время создания" || result.Headers[1] != "Описание" {
		t.Fatalf("заголовки: %v", result.Headers)
	}
	if result.DateColumn == nil || *result.DateColumn != "Время создания" {
		t.Fatalf("колонка даты: %v", result.DateColumn)
	}
	if result.SourceName != "tickets.xlsx" {
		t.Errorf("source name = %q", result.SourceName)
	}
	if got := result.CategoryCount["Связь"]; got != 1 {
		t.Errorf("Связь = %d, ожидалось 1", got)
	}
	if got := result.CategoryCount["Петроникс - Сменный отчет"]; got != 1 {
		t.Errorf("Сменный отчёт = %d, ожидалось 1", got)
	}
	if got := result.CategoryCount["ВТ"]; got != 1 {
		t.Errorf("ВТ = %d, ожидалось 1", got)
	}
	if got := result.CategoryCount[categories.Unclassified]; got != 1 {
		t.Errorf("Не классифицировано = %d, ожидалось 1", got)
	}

	if len(result.Dates) != 4 {
		t.Fatalf("дат: %d", len(result.Dates))
	}
	if result.Dates[0] == nil {
		t.Fatal("дата из серии Excel не распознана")
	}
	wantFirst := time.Date(2026, 7, 1, 0, 0, 41, 0, time.UTC)
	if !result.Dates[0].Equal(wantFirst) {
		t.Errorf("дата 0 = %v, ожидалось %v", result.Dates[0], wantFirst)
	}
	if result.Dates[1] == nil || result.Dates[1].Format("02.01.2006 15:04:05") != "25.06.2026 14:35:07" {
		t.Errorf("дата 1 = %v", result.Dates[1])
	}
	if result.Dates[2] != nil {
		t.Errorf("дата 2 должна быть nil, получено %v", result.Dates[2])
	}
	if result.Dates[3] == nil || result.Dates[3].Format("02.01.2006") != "30.06.2026" {
		t.Errorf("дата 3 = %v", result.Dates[3])
	}

	from, to := result.DateBounds()
	if from == nil || to == nil || from.Format("02.01.2006") != "25.06.2026" || to.Format("02.01.2006") != "01.07.2026" {
		t.Errorf("границы дат: %v — %v", from, to)
	}
}

func TestClassifyFileMissingDescription(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.xlsx")
	workbook := excelize.NewFile()
	defer workbook.Close()
	sheet := workbook.GetSheetName(0)
	if err := workbook.SetCellValue(sheet, "A1", "Номер"); err != nil {
		t.Fatal(err)
	}
	if err := workbook.SetCellValue(sheet, "A2", "1"); err != nil {
		t.Fatal(err)
	}
	if err := workbook.SaveAs(path); err != nil {
		t.Fatal(err)
	}

	_, err := ClassifyFile(path, &categories.Config{})
	if err == nil || !strings.Contains(err.Error(), "колонка «Описание» не найдена") {
		t.Fatalf("ожидалась ошибка про колонку «Описание», получено: %v", err)
	}
}

func TestSaveReportWholeFile(t *testing.T) {
	result := sampleResult()
	path := filepath.Join(t.TempDir(), "all.xlsx")
	if err := SaveReport(result, path); err != nil {
		t.Fatalf("SaveReport: %v", err)
	}
	workbook, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("открытие отчёта: %v", err)
	}
	defer workbook.Close()
	rows, err := workbook.GetRows("Данные")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 {
		t.Fatalf("строк в отчёте за весь файл: %d, ожидалось 5", len(rows))
	}
	assertReportCharts(t, path, "Динамика заявок по месяцам")
}

func TestWritableDirectoryProbe(t *testing.T) {
	dir := t.TempDir()
	if !isWritableDir(dir) {
		t.Fatal("временная папка должна быть доступна для записи")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".ticket_classifier-probe-") {
			t.Fatalf("проба доступности записи не удалена: %s", entry.Name())
		}
	}
}

func TestReadOnlyDirectoryIsNotWritable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("на Windows нет /proc")
	}
	if isWritableDir("/proc") {
		t.Fatal("/proc не должен считаться доступным для записи")
	}
}

func TestWriteConfigCreatesParentDirs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "dir", "categories.toml")
	if err := WriteConfig(path, "version = 2\n"); err != nil {
		t.Fatalf("WriteConfig: %v", err)
	}
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "version = 2\n" {
		t.Fatalf("содержимое конфига: %q, err=%v", content, err)
	}
}
