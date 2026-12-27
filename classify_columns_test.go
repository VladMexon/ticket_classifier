package ticketclassifier

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"ticket_classifier/categories"
)

func writeColumnWorkbook(t *testing.T, headers []string, rows [][]any) string {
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

func TestClassifyFileCustomDescriptionAndQueueContext(t *testing.T) {
	path := writeColumnWorkbook(t,
		[]string{"Текст заявки", "Очередь", "Время создания"},
		[][]any{
			{"wi-fi не работает", "ИРИС-НСИ", "12.07.2026"},
			{"непонятная ситуация", "ИРИС-НСИ", "13.07.2026"},
			{"просто шум", "Другая очередь", "14.07.2026"},
		},
	)
	cfg := &categories.Config{
		Version: 1,
		Categories: []categories.Rule{
			{Name: "Связь", Include: []string{"wi-fi"}, Weight: 1, Priority: 10},
			{Name: "НСИ", Include: []string{"нси"}, Weight: 1, Priority: 20},
		},
	}
	result, err := ClassifyFileWithOptions(path, cfg, ClassifyOptions{
		DescriptionColumn: " текст заявки ",
		ContextColumns:    []string{"Очередь"},
	})
	if err != nil {
		t.Fatalf("ClassifyFileWithOptions: %v", err)
	}
	if result.Rows[0].Category != "Связь" {
		t.Errorf("описание должно иметь приоритет над очередью: %q", result.Rows[0].Category)
	}
	if result.Rows[1].Category != "НСИ" {
		t.Errorf("очередь должна помочь при отсутствии совпадений в описании: %q", result.Rows[1].Category)
	}
	if result.Rows[2].Category != categories.Unclassified {
		t.Errorf("третья строка должна остаться неклассифицированной: %q", result.Rows[2].Category)
	}
	if len(result.Warnings) != 0 {
		t.Errorf("неожиданные предупреждения: %v", result.Warnings)
	}
}

func TestClassifyFileMissingContextColumnAddsWarning(t *testing.T) {
	path := writeColumnWorkbook(t,
		[]string{"Описание"},
		[][]any{{"wi-fi не работает"}},
	)
	cfg := &categories.Config{
		Version:    1,
		Categories: []categories.Rule{{Name: "Связь", Include: []string{"wi-fi"}, Weight: 1}},
	}
	result, err := ClassifyFileWithOptions(path, cfg, ClassifyOptions{
		DescriptionColumn: "Описание",
		ContextColumns:    []string{"Рабочая группа исполнителя"},
	})
	if err != nil {
		t.Fatalf("отсутствие контекстной колонки не должно прерывать классификацию: %v", err)
	}
	if len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "Рабочая группа исполнителя") {
		t.Errorf("ожидалось предупреждение о проблемной колонке контекста: %v", result.Warnings)
	}
	if result.Rows[0].Category != "Связь" {
		t.Errorf("классификация по описанию: %q", result.Rows[0].Category)
	}
}

func TestClassifyFileMissingDescriptionColumnListsHeaders(t *testing.T) {
	path := writeColumnWorkbook(t,
		[]string{"Текст", "Очередь"},
		[][]any{{"wi-fi", "ИРИС-НСИ"}},
	)
	cfg := &categories.Config{
		Version:    1,
		Categories: []categories.Rule{{Name: "Связь", Include: []string{"wi-fi"}, Weight: 1}},
	}
	_, err := ClassifyFileWithOptions(path, cfg, ClassifyOptions{DescriptionColumn: "Описание"})
	if err == nil {
		t.Fatal("ожидалась ошибка о ненайденной колонке описания")
	}
	message := err.Error()
	for _, want := range []string{"Описание", "«Текст»", "«Очередь»"} {
		if !strings.Contains(message, want) {
			t.Errorf("в тексте ошибки нет %q: %s", want, message)
		}
	}
}

func TestReadHeaders(t *testing.T) {
	path := writeColumnWorkbook(t, []string{"Описание", "Очередь"}, [][]any{{"x", "y"}})
	headers, err := ReadHeaders(path)
	if err != nil {
		t.Fatalf("ReadHeaders: %v", err)
	}
	if len(headers) != 2 || headers[0] != "Описание" || headers[1] != "Очередь" {
		t.Fatalf("неожиданные заголовки: %v", headers)
	}
}
