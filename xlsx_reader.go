package ticketclassifier

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"path"
	"strconv"
	"strings"
)

// readTicketSheetFast читает xlsx без Excelize: разбирает sharedStrings.xml и
// XML первого листа потоковым сканированием. Для больших выгрузок это в
// несколько раз быстрее полноценного Excelize, который всё равно остаётся
// запасным вариантом для нестандартных файлов.
func readTicketSheetFast(filePath string) ([]string, [][]string, error) {
	archive, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, nil, err
	}
	defer archive.Close()

	files := make(map[string]*zip.File, len(archive.File))
	for _, file := range archive.File {
		files[file.Name] = file
	}

	sheetPath, err := firstWorksheetPath(archive.File, files)
	if err != nil {
		return nil, nil, err
	}
	sheetData, err := readZipEntry(files[sheetPath])
	if err != nil {
		return nil, nil, err
	}

	sharedStrings, err := readSharedStrings(files)
	if err != nil {
		return nil, nil, err
	}

	rows, err := parseWorksheet(sheetData, sharedStrings)
	if err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("файл пуст или не содержит строки заголовков")
	}

	width := 0
	for _, row := range rows {
		if len(row) > width {
			width = len(row)
		}
	}
	headers := padRow(rows[0], width)
	dataRows := make([][]string, len(rows)-1)
	for i, row := range rows[1:] {
		dataRows[i] = padRow(row, width)
	}
	return headers, dataRows, nil
}

type workbookXML struct {
	Sheets []workbookSheetXML `xml:"sheets>sheet"`
}

type workbookSheetXML struct {
	RelationshipID string `xml:"id,attr"`
}

type relationshipsXML struct {
	Items []relationshipXML `xml:"Relationship"`
}

type relationshipXML struct {
	ID     string `xml:"Id,attr"`
	Type   string `xml:"Type,attr"`
	Target string `xml:"Target,attr"`
}

func firstWorksheetPath(archiveFiles []*zip.File, files map[string]*zip.File) (string, error) {
	workbookFile, hasWorkbook := files["xl/workbook.xml"]
	relsFile, hasRels := files["xl/_rels/workbook.xml.rels"]
	if hasWorkbook && hasRels {
		workbookData, err := readZipEntry(workbookFile)
		if err != nil {
			return "", err
		}
		var workbook workbookXML
		if err := xml.Unmarshal(workbookData, &workbook); err == nil && len(workbook.Sheets) > 0 {
			relsData, err := readZipEntry(relsFile)
			if err != nil {
				return "", err
			}
			var relationships relationshipsXML
			if err := xml.Unmarshal(relsData, &relationships); err == nil {
				target := findWorksheetTarget(relationships.Items, workbook.Sheets[0].RelationshipID)
				if target != "" {
					resolved := strings.TrimPrefix(target, "/")
					if !strings.HasPrefix(target, "/") {
						resolved = path.Join("xl", target)
					}
					if _, exists := files[resolved]; exists {
						return resolved, nil
					}
				}
			}
		}
	}

	for _, candidate := range []string{"xl/worksheets/sheet1.xml"} {
		if _, exists := files[candidate]; exists {
			return candidate, nil
		}
	}
	for _, file := range archiveFiles {
		if strings.HasPrefix(file.Name, "xl/worksheets/") && strings.HasSuffix(file.Name, ".xml") &&
			!strings.Contains(file.Name, "/_rels/") {
			return file.Name, nil
		}
	}
	return "", fmt.Errorf("в книге не найден лист")
}

func findWorksheetTarget(relationships []relationshipXML, relationID string) string {
	for _, rel := range relationships {
		if relationID != "" && rel.ID != relationID {
			continue
		}
		if strings.Contains(rel.Type, "/worksheet") || relationID == "" {
			return rel.Target
		}
	}
	return ""
}

func readZipEntry(file *zip.File) ([]byte, error) {
	if file == nil {
		return nil, fmt.Errorf("файл отсутствует в архиве")
	}
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

func readSharedStrings(files map[string]*zip.File) ([]string, error) {
	file := files["xl/sharedStrings.xml"]
	if file == nil {
		return nil, nil
	}
	data, err := readZipEntry(file)
	if err != nil {
		return nil, err
	}
	return parseSharedStrings(data), nil
}

func parseSharedStrings(data []byte) []string {
	stringsTable := make([]string, 0, 1024)
	position := 0
	for {
		start := findTag(data, position, "<si", true)
		if start < 0 {
			return stringsTable
		}
		tagEnd := bytes.IndexByte(data[start:], '>')
		if tagEnd < 0 {
			return stringsTable
		}
		tagEnd += start
		if tagEnd > start && data[tagEnd-1] == '/' {
			stringsTable = append(stringsTable, "")
			position = tagEnd + 1
			continue
		}

		end := bytes.Index(data[tagEnd+1:], []byte("</si>"))
		if end < 0 {
			return stringsTable
		}
		end += tagEnd + 1
		stringsTable = append(stringsTable, collectTextRuns(data[tagEnd+1:end]))
		position = end + len("</si>")
	}
}

func parseWorksheet(data []byte, sharedStrings []string) ([][]string, error) {
	rows := make([][]string, 0, 1024)
	position := 0
	for {
		rowStart := findTag(data, position, "<row", false)
		if rowStart < 0 {
			return rows, nil
		}
		rowTagEnd := bytes.IndexByte(data[rowStart:], '>')
		if rowTagEnd < 0 {
			return nil, fmt.Errorf("незакрытый тег row")
		}
		rowTagEnd += rowStart
		if rowTagEnd > rowStart && data[rowTagEnd-1] == '/' {
			rows = append(rows, nil)
			position = rowTagEnd + 1
			continue
		}
		rowEnd := bytes.Index(data[rowTagEnd+1:], []byte("</row>"))
		if rowEnd < 0 {
			return nil, fmt.Errorf("незакрытый тег row")
		}
		rowEnd += rowTagEnd + 1

		row, err := parseRow(data[rowTagEnd+1:rowEnd], sharedStrings)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
		position = rowEnd + len("</row>")
	}
}

func parseRow(data []byte, sharedStrings []string) ([]string, error) {
	row := make([]string, 0, 32)
	position := 0
	nextColumn := 0
	for {
		cellStart := findTag(data, position, "<c", false)
		if cellStart < 0 {
			return row, nil
		}
		cellTagEnd := bytes.IndexByte(data[cellStart:], '>')
		if cellTagEnd < 0 {
			return nil, fmt.Errorf("незакрытый тег c")
		}
		cellTagEnd += cellStart
		cellTag := data[cellStart : cellTagEnd+1]

		column := nextColumn
		if ref, ok := cellAttribute(cellTag, "r"); ok {
			if parsed := columnFromReference(ref); parsed >= 0 {
				column = parsed
			}
		}
		cellType, _ := cellAttribute(cellTag, "t")

		var inner []byte
		if cellTagEnd > cellStart && data[cellTagEnd-1] == '/' {
			position = cellTagEnd + 1
		} else {
			cellEnd := bytes.Index(data[cellTagEnd+1:], []byte("</c>"))
			if cellEnd < 0 {
				return nil, fmt.Errorf("незакрытый тег c")
			}
			cellEnd += cellTagEnd + 1
			inner = data[cellTagEnd+1 : cellEnd]
			position = cellEnd + len("</c>")
		}

		if len(row) <= column {
			row = append(row, make([]string, column+1-len(row))...)
		}
		row[column] = parseCellValue(cellType, inner, sharedStrings)
		nextColumn = column + 1
	}
}

func parseCellValue(cellType string, inner []byte, sharedStrings []string) string {
	switch cellType {
	case "s":
		raw := findSimpleText(inner, "v")
		index, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || index < 0 || index >= len(sharedStrings) {
			return ""
		}
		return sharedStrings[index]
	case "inlineStr":
		isStart := findTag(inner, 0, "<is", false)
		if isStart < 0 {
			return ""
		}
		isTagEnd := bytes.IndexByte(inner[isStart:], '>')
		if isTagEnd < 0 {
			return ""
		}
		isTagEnd += isStart
		isEnd := bytes.Index(inner[isTagEnd+1:], []byte("</is>"))
		if isEnd < 0 {
			return ""
		}
		isEnd += isTagEnd + 1
		return collectTextRuns(inner[isTagEnd+1 : isEnd])
	default:
		return unescapeXML(findSimpleText(inner, "v"))
	}
}

func findSimpleText(data []byte, tag string) string {
	open := bytes.Index(data, []byte("<"+tag+">"))
	if open < 0 {
		return ""
	}
	start := open + len(tag) + 2
	end := bytes.Index(data[start:], []byte("</"+tag+">"))
	if end < 0 {
		return ""
	}
	return string(data[start : start+end])
}

// collectTextRuns собирает текст из <t> внутри <si> или <is>, пропуская
// фонетические подсказки <rPh>.
func collectTextRuns(data []byte) string {
	var builder strings.Builder
	position := 0
	for {
		tagStart := bytes.IndexByte(data[position:], '<')
		if tagStart < 0 {
			break
		}
		tagStart += position
		tagEnd := bytes.IndexByte(data[tagStart:], '>')
		if tagEnd < 0 {
			break
		}
		tagEnd += tagStart
		name := tagName(data[tagStart+1 : tagEnd])

		switch {
		case name == "rPh":
			closeIndex := bytes.Index(data[tagEnd+1:], []byte("</rPh>"))
			if closeIndex < 0 {
				return builder.String()
			}
			position = tagEnd + 1 + closeIndex + len("</rPh>")
		case name == "t" && data[tagEnd-1] != '/':
			end := bytes.Index(data[tagEnd+1:], []byte("</t>"))
			if end < 0 {
				break
			}
			builder.WriteString(unescapeXML(string(data[tagEnd+1 : tagEnd+1+end])))
			position = tagEnd + 1 + end + len("</t>")
		default:
			position = tagEnd + 1
		}
	}
	return builder.String()
}

func tagName(tagBody []byte) string {
	end := 0
	for end < len(tagBody) {
		ch := tagBody[end]
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || ch == '/' {
			break
		}
		end++
	}
	name := string(tagBody[:end])
	if colon := strings.LastIndexByte(name, ':'); colon >= 0 {
		name = name[colon+1:]
	}
	return name
}

func findTag(data []byte, from int, open string, allowSlash bool) int {
	search := from
	for search < len(data) {
		index := bytes.Index(data[search:], []byte(open))
		if index < 0 {
			return -1
		}
		index += search
		after := index + len(open)
		if after >= len(data) {
			return -1
		}
		ch := data[after]
		if ch == '>' || ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || (allowSlash && ch == '/') {
			return index
		}
		search = after
	}
	return -1
}

func cellAttribute(tag []byte, name string) (string, bool) {
	for i := 2; i < len(tag); {
		for i < len(tag) && isSpaceByte(tag[i]) {
			i++
		}
		if i >= len(tag) || tag[i] == '>' || tag[i] == '/' {
			return "", false
		}
		start := i
		for i < len(tag) && tag[i] != '=' && !isSpaceByte(tag[i]) && tag[i] != '>' {
			i++
		}
		attrName := string(tag[start:i])
		for i < len(tag) && isSpaceByte(tag[i]) {
			i++
		}
		if i >= len(tag) || tag[i] != '=' {
			continue
		}
		i++
		for i < len(tag) && isSpaceByte(tag[i]) {
			i++
		}
		if i >= len(tag) || (tag[i] != '"' && tag[i] != '\'') {
			continue
		}
		quote := tag[i]
		i++
		valueStart := i
		for i < len(tag) && tag[i] != quote {
			i++
		}
		value := string(tag[valueStart:i])
		if i < len(tag) {
			i++
		}
		if attrName == name {
			return value, true
		}
	}
	return "", false
}

func columnFromReference(ref string) int {
	column := 0
	for i := 0; i < len(ref); i++ {
		ch := ref[i]
		if ch >= 'A' && ch <= 'Z' {
			column = column*26 + int(ch-'A') + 1
		} else if ch >= 'a' && ch <= 'z' {
			column = column*26 + int(ch-'a') + 1
		} else {
			break
		}
	}
	return column - 1
}

func unescapeXML(value string) string {
	if !strings.ContainsRune(value, '&') {
		return value
	}
	return html.UnescapeString(value)
}

func isSpaceByte(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n'
}
