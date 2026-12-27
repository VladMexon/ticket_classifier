package ticketclassifier

import (
	"fmt"
	"sort"

	"github.com/xuri/excelize/v2"

	"ticket_classifier/dates"
)

type categoryStat struct {
	name  string
	count int
}

// statsLayout хранит рассчитанные строки листа «Статистика».
// Явная структура избавляет от магических смещений при построении таблиц
// и диаграмм.
type statsLayout struct {
	headerRow       int
	firstDataRow    int
	lastDataRow     int
	totalRow        int
	periodTitleRow  int
	periodHeaderRow int
	firstPeriodRow  int
	lastPeriodRow   int
}

func newStatsLayout(categoryCount, periodCount int) statsLayout {
	const headerRow = 4
	firstDataRow := headerRow + 1
	lastDataRow := firstDataRow + max(categoryCount-1, 0)
	totalRow := lastDataRow + 1
	periodTitleRow := totalRow + 2
	periodHeaderRow := periodTitleRow + 1
	firstPeriodRow := periodHeaderRow + 1
	lastPeriodRow := firstPeriodRow + max(periodCount-1, 0)
	return statsLayout{
		headerRow:       headerRow,
		firstDataRow:    firstDataRow,
		lastDataRow:     lastDataRow,
		totalRow:        totalRow,
		periodTitleRow:  periodTitleRow,
		periodHeaderRow: periodHeaderRow,
		firstPeriodRow:  firstPeriodRow,
		lastPeriodRow:   lastPeriodRow,
	}
}

// addStatisticsSheet пишет лист «Статистика»: сводную таблицу, разбивку по
// периодам и диаграммы (кольцевую, гистограмму топ-10 и динамику).
func addStatisticsSheet(
	workbook *excelize.File,
	result *ClassificationResult,
	filtered *FilteredRows,
	filter dates.DateFilter,
	groupBy dates.GroupBy,
	styles *reportStyles,
) error {
	stats := sortedCategoryStats(filtered.CategoryCount)
	periods := PeriodCounts(filtered, groupBy)
	layout := newStatsLayout(len(stats), len(periods))
	total := totalCategoryCount(stats)
	writer := sheetWriter{workbook: workbook, name: reportStatsSheet}

	if err := writeStatsPreamble(writer, result, filter, groupBy, styles); err != nil {
		return err
	}
	if err := writeCategoryTable(writer, stats, total, layout, styles); err != nil {
		return err
	}
	if err := writePeriodTable(writer, periods, layout, total, groupBy, styles); err != nil {
		return err
	}
	if err := setStatsColumnWidths(workbook); err != nil {
		return err
	}
	return addStatsCharts(writer, layout, len(stats), len(periods), groupBy)
}

func writeStatsPreamble(
	writer sheetWriter,
	result *ClassificationResult,
	filter dates.DateFilter,
	groupBy dates.GroupBy,
	styles *reportStyles,
) error {
	if err := writer.setStyledString(0, 0, "Статистика по категориям", styles.title); err != nil {
		return err
	}
	if err := writer.setString(0, 1, periodCaption(filter, groupBy)); err != nil {
		return err
	}
	if result.DateColumn != nil {
		return writer.setString(0, 2, "Колонка даты: "+*result.DateColumn)
	}
	return nil
}

func writeCategoryTable(
	writer sheetWriter,
	stats []categoryStat,
	total int,
	layout statsLayout,
	styles *reportStyles,
) error {
	for col, title := range []string{"Категория", "Количество", "Доля"} {
		if err := writer.setStyledString(col, layout.headerRow, title, styles.header); err != nil {
			return err
		}
	}

	denominator := max(total, 1)
	for i, stat := range stats {
		row := layout.firstDataRow + i
		if err := writer.setStyledString(0, row, stat.name, styles.cell); err != nil {
			return err
		}
		if err := writer.setStyledValue(1, row, stat.count, styles.cell); err != nil {
			return err
		}
		share := float64(stat.count) / float64(denominator)
		if err := writer.setStyledValue(2, row, share, styles.pct); err != nil {
			return err
		}
	}

	if err := writer.setStyledString(0, layout.totalRow, "Итого за период", styles.header); err != nil {
		return err
	}
	if err := writer.setStyledValue(1, layout.totalRow, total, styles.header); err != nil {
		return err
	}
	return writer.setStyledValue(2, layout.totalRow, 1.0, styles.pct)
}

func writePeriodTable(
	writer sheetWriter,
	periods []PeriodCount,
	layout statsLayout,
	total int,
	groupBy dates.GroupBy,
	styles *reportStyles,
) error {
	title := "Заявки по месяцам"
	if groupBy == dates.GroupWeek {
		title = "Заявки по неделям"
	}
	if err := writer.setStyledString(0, layout.periodTitleRow, title, styles.title); err != nil {
		return err
	}
	for col, header := range []string{"Период", "Количество", "Доля"} {
		if err := writer.setStyledString(col, layout.periodHeaderRow, header, styles.header); err != nil {
			return err
		}
	}

	denominator := max(total, 1)
	for i, period := range periods {
		row := layout.firstPeriodRow + i
		if err := writer.setStyledString(0, row, period.Label, styles.cell); err != nil {
			return err
		}
		if err := writer.setStyledValue(1, row, period.Count, styles.cell); err != nil {
			return err
		}
		share := float64(period.Count) / float64(denominator)
		if err := writer.setStyledValue(2, row, share, styles.pct); err != nil {
			return err
		}
	}
	return nil
}

func setStatsColumnWidths(workbook *excelize.File) error {
	widths := []struct {
		column string
		width  float64
	}{
		{"A", 42},
		{"B", 12},
		{"C", 10},
	}
	for _, item := range widths {
		if err := workbook.SetColWidth(reportStatsSheet, item.column, item.column, item.width); err != nil {
			return err
		}
	}
	return nil
}

func sortedCategoryStats(counts map[string]int) []categoryStat {
	stats := make([]categoryStat, 0, len(counts))
	for name, count := range counts {
		stats = append(stats, categoryStat{name: name, count: count})
	}
	sort.Slice(stats, func(i, j int) bool {
		if stats[i].count != stats[j].count {
			return stats[i].count > stats[j].count
		}
		return stats[i].name < stats[j].name
	})
	return stats
}

func totalCategoryCount(stats []categoryStat) int {
	total := 0
	for _, stat := range stats {
		total += stat.count
	}
	return total
}

// periodCaption описывает период для шапки отчёта.
func periodCaption(filter dates.DateFilter, groupBy dates.GroupBy) string {
	group := "по месяцам"
	if groupBy == dates.GroupWeek {
		group = "по неделям"
	}
	switch {
	case filter.From != nil && filter.To != nil:
		return fmt.Sprintf(
			"Период: %s — %s (группировка %s)",
			filter.From.Format("02.01.2006"),
			filter.To.Format("02.01.2006"),
			group,
		)
	case filter.From != nil:
		return fmt.Sprintf("Период: с %s (группировка %s)", filter.From.Format("02.01.2006"), group)
	case filter.To != nil:
		return fmt.Sprintf("Период: по %s (группировка %s)", filter.To.Format("02.01.2006"), group)
	default:
		return fmt.Sprintf("Период: весь файл (группировка %s)", group)
	}
}

func addStatsCharts(
	writer sheetWriter,
	layout statsLayout,
	categoryCount, periodCount int,
	groupBy dates.GroupBy,
) error {
	if categoryCount > 0 {
		if err := addCategoryDoughnut(writer, layout); err != nil {
			return err
		}
	}
	if topN := min(10, categoryCount); topN > 0 {
		if err := addTopCategoriesBar(writer, layout, topN); err != nil {
			return err
		}
	}
	if periodCount > 0 {
		if err := addPeriodLine(writer, layout, periodCount, groupBy); err != nil {
			return err
		}
	}
	return nil
}

func addCategoryDoughnut(writer sheetWriter, layout statsLayout) error {
	varyColors := true
	chart := &excelize.Chart{
		Type: excelize.Doughnut,
		Title: []excelize.RichTextRun{
			{Text: "Распределение заявок по категориям"},
		},
		Series: []excelize.ChartSeries{{
			Name:       absoluteCell(writer.name, 1, layout.headerRow),
			Categories: absoluteRange(writer.name, 0, layout.firstDataRow, layout.lastDataRow),
			Values:     absoluteRange(writer.name, 1, layout.firstDataRow, layout.lastDataRow),
		}},
		Dimension:  excelize.ChartDimension{Width: 560, Height: 440},
		VaryColors: &varyColors,
	}
	cell, err := excelize.CoordinatesToCellName(5, layout.firstDataRow+1) // E6
	if err != nil {
		return err
	}
	return writer.workbook.AddChart(writer.name, cell, chart)
}

func addTopCategoriesBar(writer sheetWriter, layout statsLayout, topN int) error {
	lastTopRow := layout.firstDataRow + topN - 1
	chart := &excelize.Chart{
		Type: excelize.Bar,
		Title: []excelize.RichTextRun{
			{Text: "Топ-10 категорий по количеству заявок"},
		},
		Series: []excelize.ChartSeries{{
			Name:       absoluteCell(writer.name, 1, layout.headerRow),
			Categories: absoluteRange(writer.name, 0, layout.firstDataRow, lastTopRow),
			Values:     absoluteRange(writer.name, 1, layout.firstDataRow, lastTopRow),
		}},
		Dimension: excelize.ChartDimension{Width: 560, Height: 440},
	}
	cell, err := excelize.CoordinatesToCellName(14, layout.firstDataRow+1) // N6
	if err != nil {
		return err
	}
	return writer.workbook.AddChart(writer.name, cell, chart)
}

func addPeriodLine(
	writer sheetWriter,
	layout statsLayout,
	periodCount int,
	groupBy dates.GroupBy,
) error {
	title := "Динамика заявок по месяцам"
	if groupBy == dates.GroupWeek {
		title = "Динамика заявок по неделям"
	}
	chart := &excelize.Chart{
		Type: excelize.Line,
		Title: []excelize.RichTextRun{
			{Text: title},
		},
		Series: []excelize.ChartSeries{{
			Name:       absoluteCell(writer.name, 1, layout.periodHeaderRow),
			Categories: absoluteRange(writer.name, 0, layout.firstPeriodRow, layout.lastPeriodRow),
			Values:     absoluteRange(writer.name, 1, layout.firstPeriodRow, layout.lastPeriodRow),
		}},
		Dimension: excelize.ChartDimension{Width: 900, Height: 400},
	}
	chartRowZeroBased := layout.periodHeaderRow + periodCount + 2
	cell, err := excelize.CoordinatesToCellName(1, chartRowZeroBased+1)
	if err != nil {
		return err
	}
	return writer.workbook.AddChart(writer.name, cell, chart)
}

func absoluteRange(sheet string, col, startRow, endRow int) string {
	name := mustColumnName(col)
	return fmt.Sprintf(
		"%s!$%s$%d:$%s$%d",
		sheet,
		name,
		startRow+1,
		name,
		endRow+1,
	)
}

func absoluteCell(sheet string, col, row int) string {
	return fmt.Sprintf("%s!$%s$%d", sheet, mustColumnName(col), row+1)
}

// mustColumnName вызывается только с фиксированными номерами колонок
// диаграмм, поэтому ошибка здесь означает программную ошибку.
func mustColumnName(col int) string {
	name, err := excelize.ColumnNumberToName(col + 1)
	if err != nil {
		panic(fmt.Sprintf("некорректный номер колонки %d: %v", col, err))
	}
	return name
}
