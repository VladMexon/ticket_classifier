package ticketclassifier

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func TestFastXLSXReaderMatchesExcelize(t *testing.T) {
	workbook := excelize.NewFile()
	sheet := workbook.GetSheetName(0)
	rows := [][]any{
		{"Описание", "Число", "Дата", "Флаг", "Пусто", "Rich"},
		{"wi-fi & касса <тест>", 12345, time.Date(2026, 7, 12, 10, 30, 0, 0, time.UTC), true, "", nil},
		{"строка", 3.5, nil, false, nil, nil},
	}
	for rowIdx, row := range rows {
		cell, err := excelize.CoordinatesToCellName(1, rowIdx+1)
		if err != nil {
			t.Fatal(err)
		}
		if err := workbook.SetSheetRow(sheet, cell, &row); err != nil {
			t.Fatal(err)
		}
	}
	if err := workbook.SetCellRichText(sheet, "F2", []excelize.RichTextRun{
		{Text: "часть "},
		{Text: "два"},
	}); err != nil {
		t.Fatalf("SetCellRichText: %v", err)
	}
	if err := workbook.SetSheetRow(sheet, "D4", &[]any{nil, nil, "только C4"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "types.xlsx")
	if err := workbook.SaveAs(path); err != nil {
		t.Fatal(err)
	}

	fastHeaders, fastRows, err := readTicketSheetFast(path)
	if err != nil {
		t.Fatalf("readTicketSheetFast: %v", err)
	}
	slowHeaders, slowRows, err := readTicketSheetWithExcelize(path)
	if err != nil {
		t.Fatalf("readTicketSheetWithExcelize: %v", err)
	}
	if !reflect.DeepEqual(fastHeaders, slowHeaders) {
		t.Fatalf("заголовки расходятся:\n fast=%#v\n slow=%#v", fastHeaders, slowHeaders)
	}
	if !reflect.DeepEqual(fastRows, slowRows) {
		t.Fatalf("строки расходятся:\n fast=%#v\n slow=%#v", fastRows, slowRows)
	}
	if fastRows[0][5] != "часть два" {
		t.Errorf("rich text: %q", fastRows[0][5])
	}
	if fastRows[0][0] != "wi-fi & касса <тест>" {
		t.Errorf("XML-сущности: %q", fastRows[0][0])
	}
}
