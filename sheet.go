package ticketclassifier

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

// readTicketSheet читает первый лист xlsx и выравнивает все строки по ширине
// заголовков, чтобы индексы колонок были безопасны для коротких строк.
//
// Сначала используется быстрый потоковый разбор OOXML. Если файл использует
// конструкцию, которую он не поддерживает, чтение повторяется через Excelize.
func readTicketSheet(path string) ([]string, [][]string, error) {
	if headers, rows, err := readTicketSheetFast(path); err == nil {
		return headers, rows, nil
	}
	return readTicketSheetWithExcelize(path)
}

func readTicketSheetWithExcelize(path string) ([]string, [][]string, error) {
	workbook, err := excelize.OpenFile(path, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, nil, badWorkbook(fmt.Sprintf("не удалось открыть файл: %v", err))
	}
	defer workbook.Close()

	sheets := workbook.GetSheetList()
	if len(sheets) == 0 {
		return nil, nil, badWorkbook("документ пуст")
	}

	rawRows, err := workbook.GetRows(sheets[0], excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, nil, badWorkbook(fmt.Sprintf("не удалось прочитать лист: %v", err))
	}
	if len(rawRows) == 0 {
		return nil, nil, badWorkbook("файл пуст или не содержит строки заголовков")
	}

	width := 0
	for _, row := range rawRows {
		if len(row) > width {
			width = len(row)
		}
	}

	headers := padRow(rawRows[0], width)
	rows := make([][]string, len(rawRows)-1)
	for i, rawRow := range rawRows[1:] {
		rows[i] = padRow(rawRow, width)
	}
	return headers, rows, nil
}

func padRow(row []string, width int) []string {
	padded := make([]string, width)
	copy(padded, row)
	return padded
}

func findColumn(headers []string, name string) int {
	for i, header := range headers {
		if header == name {
			return i
		}
	}
	return -1
}

// findColumnByName ищет колонку по имени без учёта лишних пробелов и регистра:
// пользователь задаёт имя в настройках, а Excel часто сохраняет пробелы.
func findColumnByName(headers []string, name string) int {
	needle := strings.TrimSpace(name)
	if needle == "" {
		return -1
	}
	for i, header := range headers {
		if strings.EqualFold(strings.TrimSpace(header), needle) {
			return i
		}
	}
	return -1
}

func availableHeaders(headers []string) string {
	parts := make([]string, 0, len(headers))
	for _, header := range headers {
		name := strings.TrimSpace(header)
		if name != "" {
			parts = append(parts, "«"+name+"»")
		}
	}
	if len(parts) == 0 {
		return "нет"
	}
	return strings.Join(parts, ", ")
}

// findLastColumn ищет последнюю колонку с именем name. В отчёте ticket_classifier
// к исходным колонкам добавляется «Категория» в конец, поэтому при наличии
// исходной «Категории» результатом классификации является последняя.
func findLastColumn(headers []string, name string) int {
	for i := len(headers) - 1; i >= 0; i-- {
		if headers[i] == name {
			return i
		}
	}
	return -1
}

func columnNotFound(path, name string) error {
	return badWorkbook(fmt.Sprintf("колонка «%s» не найдена в файле %s", name, path))
}

func columnNotFoundWithHeaders(path, name string, headers []string) error {
	return badWorkbook(fmt.Sprintf(
		"колонка «%s» не найдена в файле %s. Доступные колонки: %s",
		name, path, availableHeaders(headers),
	))
}
