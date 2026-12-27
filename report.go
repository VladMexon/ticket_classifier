package ticketclassifier

import (
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"ticket_classifier/dates"
)

const (
	reportDataSheet  = "Данные"
	reportStatsSheet = "Статистика"
)

// reportStyles — стили отчёта, созданные один раз на книгу.
type reportStyles struct {
	dataHeader int
	title      int
	header     int
	cell       int
	pct        int
}

func thinBorders() []excelize.Border {
	return []excelize.Border{
		{Type: "left", Color: "000000", Style: 1},
		{Type: "top", Color: "000000", Style: 1},
		{Type: "right", Color: "000000", Style: 1},
		{Type: "bottom", Color: "000000", Style: 1},
	}
}

func newReportStyles(workbook *excelize.File) (*reportStyles, error) {
	styles := &reportStyles{}
	borders := thinBorders()
	percentFormat := "0.0%"
	specs := []struct {
		target *int
		style  *excelize.Style
	}{
		{&styles.dataHeader, &excelize.Style{Font: &excelize.Font{Bold: true}}},
		{&styles.title, &excelize.Style{Font: &excelize.Font{Bold: true, Size: 14}}},
		{&styles.header, &excelize.Style{Font: &excelize.Font{Bold: true}, Border: borders}},
		{&styles.cell, &excelize.Style{Border: borders}},
		{&styles.pct, &excelize.Style{Border: borders, CustomNumFmt: &percentFormat}},
	}
	for _, item := range specs {
		id, err := workbook.NewStyle(item.style)
		if err != nil {
			return nil, err
		}
		*item.target = id
	}
	return styles, nil
}

// SaveReport сохраняет отчёт по всему файлу, без фильтра по датам.
func SaveReport(result *ClassificationResult, outputPath string) error {
	return SaveReportFiltered(result, outputPath, dates.DateFilter{}, dates.GroupMonth)
}

// SaveReportFiltered сохраняет результат в Excel: лист «Данные» + лист
// «Статистика» с таблицей и встроенными диаграммами.
//
// filter ограничивает отчёт диапазоном дат: в книгу попадают только
// отобранные заявки, статистика и диаграммы считаются по ним же.
func SaveReportFiltered(
	result *ClassificationResult,
	outputPath string,
	filter dates.DateFilter,
	groupBy dates.GroupBy,
) error {
	if result == nil {
		return badWorkbook("нет результата классификации для отчёта")
	}
	filtered := FilterRows(result, filter)
	return writeReport(result, &filtered, filter, groupBy, outputPath)
}

// writeReport собирает книгу отчёта и сохраняет её в outputPath.
func writeReport(
	result *ClassificationResult,
	filtered *FilteredRows,
	filter dates.DateFilter,
	groupBy dates.GroupBy,
	outputPath string,
) error {
	workbook := excelize.NewFile()
	defer func() {
		_ = workbook.Close()
	}()

	if err := workbook.SetSheetName("Sheet1", reportDataSheet); err != nil {
		return xlsxError(err)
	}
	if _, err := workbook.NewSheet(reportStatsSheet); err != nil {
		return xlsxError(err)
	}

	styles, err := newReportStyles(workbook)
	if err != nil {
		return xlsxError(err)
	}
	if err := writeDataSheet(workbook, result, filtered, styles); err != nil {
		return xlsxError(err)
	}
	if err := addStatisticsSheet(workbook, result, filtered, filter, groupBy, styles); err != nil {
		return xlsxError(err)
	}

	// Активным оставляем лист с данными — как в исходном отчёте приложения.
	workbook.SetActiveSheet(0)
	if err := workbook.SaveAs(outputPath); err != nil {
		return xlsxError(err)
	}
	return nil
}

// writeDataSheet пишет лист «Данные»: исходные колонки плюс «Категория».
func writeDataSheet(
	workbook *excelize.File,
	result *ClassificationResult,
	filtered *FilteredRows,
	styles *reportStyles,
) error {
	headers := append([]string(nil), result.Headers...)
	headers = append(headers, "Категория")
	headerCount := len(result.Headers)

	headerValues := make([]interface{}, len(headers))
	for col, header := range headers {
		headerValues[col] = header
	}
	if err := workbook.SetSheetRow(reportDataSheet, "A1", &headerValues); err != nil {
		return err
	}

	lastCol, err := excelize.ColumnNumberToName(len(headers))
	if err != nil {
		return err
	}
	if err := workbook.SetCellStyle(reportDataSheet, "A1", lastCol+"1", styles.dataHeader); err != nil {
		return err
	}
	if err := setDataColumnWidths(workbook, headers); err != nil {
		return err
	}

	dateColumns := dateColumnSet(result.Headers)
	for rowIndex, row := range filtered.Rows {
		values := make([]interface{}, len(headers))
		for col := range headerCount {
			cell := ""
			if col < len(row.Cells) {
				cell = row.Cells[col]
			}
			// Колонки-даты пишутся человеку понятным текстом вместо серий Excel.
			if dateColumns[col] {
				if formatted, ok := dates.FormatDateValue(cell); ok {
					cell = formatted
				}
			}
			values[col] = cell
		}
		values[headerCount] = row.Category

		cellName, err := excelize.CoordinatesToCellName(1, rowIndex+2)
		if err != nil {
			return err
		}
		if err := workbook.SetSheetRow(reportDataSheet, cellName, &values); err != nil {
			return err
		}
	}

	return workbook.SetPanes(reportDataSheet, &excelize.Panes{
		Freeze:      true,
		Split:       false,
		XSplit:      0,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
		Selection: []excelize.Selection{
			{Pane: "bottomLeft", ActiveCell: "A2", SQRef: "A2"},
		},
	})
}

func setDataColumnWidths(workbook *excelize.File, headers []string) error {
	for col, header := range headers {
		columnWidth := float64(max(8, utf8.RuneCountInString(header)+2))
		columnName, err := excelize.ColumnNumberToName(col + 1)
		if err != nil {
			return err
		}
		if err := workbook.SetColWidth(reportDataSheet, columnName, columnName, columnWidth); err != nil {
			return err
		}
	}
	return nil
}

func dateColumnSet(headers []string) map[int]bool {
	columns := make(map[int]bool)
	for col, header := range headers {
		if dates.LooksLikeDateHeader(header) {
			columns[col] = true
		}
	}
	return columns
}

// sheetWriter — минимальная обёртка для записи в один лист книги.
// Координаты нулевые: (0, 0) соответствует ячейке A1.
type sheetWriter struct {
	workbook *excelize.File
	name     string
}

func (w sheetWriter) cell(col, row int) (string, error) {
	return excelize.CoordinatesToCellName(col+1, row+1)
}

func (w sheetWriter) setString(col, row int, value string) error {
	cell, err := w.cell(col, row)
	if err != nil {
		return err
	}
	return w.workbook.SetCellStr(w.name, cell, value)
}

func (w sheetWriter) setStyledString(col, row int, value string, style int) error {
	cell, err := w.cell(col, row)
	if err != nil {
		return err
	}
	if err := w.workbook.SetCellStr(w.name, cell, value); err != nil {
		return err
	}
	return w.workbook.SetCellStyle(w.name, cell, cell, style)
}

func (w sheetWriter) setStyledValue(col, row int, value any, style int) error {
	cell, err := w.cell(col, row)
	if err != nil {
		return err
	}
	if err := w.workbook.SetCellValue(w.name, cell, value); err != nil {
		return err
	}
	return w.workbook.SetCellStyle(w.name, cell, cell, style)
}
