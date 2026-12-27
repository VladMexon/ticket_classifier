package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"ticket_classifier"
	"ticket_classifier/categories"
	"ticket_classifier/classifier"
)

func runClassify(args []string) error {
	fs := flag.NewFlagSet("ticket_classifier classify", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Использование: ticket_classifier [classify] [флаги] [input.xlsx] [output.xlsx]")
		fs.PrintDefaults()
	}

	defaults := classifier.DefaultHybridOptions()
	configPath := fs.String("config", "", "путь к categories.toml (по умолчанию — автопоиск или встроенные правила)")
	modelPath := fs.String("model", defaultModelFile, "путь к модели; если файл существует, включается гибридный режим")
	threshold := fs.Float64("threshold", defaults.Threshold, "минимальная уверенность модели")
	margin := fs.Float64("margin", defaults.Margin, "минимальный отрыв лучшего класса от второго")
	rulesOnly := fs.Bool("rules-only", false, "использовать только правила, даже если модель существует")
	descriptionColumn := fs.String("description-column", "Описание", "имя колонки с описанием заявки")
	contextColumns := fs.String("context-columns", "", "дополнительные колонки-контекст через запятую (например, очередь)")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	inputPath, outputPath, err := classifyPaths(fs.Args())
	if err != nil {
		return err
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		return err
	}
	hybrid, err := loadHybrid(
		cfg, *modelPath, *rulesOnly, flagWasSet(fs, "model"), *threshold, *margin,
	)
	if err != nil {
		return err
	}

	classifyOpts := ticketclassifier.ClassifyOptions{
		DescriptionColumn: *descriptionColumn,
		ContextColumns:    splitColumns(*contextColumns),
	}
	var result *ticketclassifier.ClassificationResult
	if hybrid != nil {
		result, err = ticketclassifier.ClassifyFileHybridWithOptions(inputPath, hybrid, classifyOpts)
	} else {
		result, err = ticketclassifier.ClassifyFileWithOptions(inputPath, cfg, classifyOpts)
	}
	if err != nil {
		return err
	}
	if err := ticketclassifier.SaveReport(result, outputPath); err != nil {
		return err
	}

	for _, warning := range result.Warnings {
		fmt.Fprintf(os.Stderr, "Предупреждение: %s\n", warning)
	}
	printCategoryStats(result.CategoryCount)
	if hybrid != nil {
		printSourceStats(result.Rows)
	}
	printDateSummary(result)
	fmt.Printf("\nГотово! Результат сохранен в: %s\n", outputPath)
	return nil
}

func splitColumns(value string) []string {
	parts := strings.Split(value, ",")
	columns := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			columns = append(columns, trimmed)
		}
	}
	return columns
}

func classifyPaths(args []string) (inputPath, outputPath string, err error) {
	if len(args) > 2 {
		return "", "", fmt.Errorf("слишком много аргументов: ожидается [input.xlsx] [output.xlsx]")
	}
	inputPath = "tickets.xlsx"
	outputPath = "classified_tickets.xlsx"
	if len(args) > 0 {
		inputPath = args[0]
	}
	if len(args) > 1 {
		outputPath = args[1]
	}
	return inputPath, outputPath, nil
}

func loadHybrid(
	cfg *categories.Config,
	modelPath string,
	rulesOnly, modelExplicit bool,
	threshold, margin float64,
) (*classifier.Hybrid, error) {
	if rulesOnly || modelPath == "" {
		return nil, nil
	}
	if _, err := os.Stat(modelPath); err != nil {
		if modelExplicit {
			return nil, fmt.Errorf("файл модели %s не найден: %w", modelPath, err)
		}
		return nil, nil
	}

	model, err := classifier.LoadModel(modelPath)
	if err != nil {
		return nil, err
	}
	hybrid, err := classifier.NewHybrid(cfg, model, classifier.HybridOptions{
		Threshold: threshold,
		Margin:    margin,
	})
	if err != nil {
		return nil, err
	}
	fmt.Printf("Модель: %s (гибридный режим, порог %.2f, margin %.2f)\n", modelPath, threshold, margin)
	return hybrid, nil
}

func flagWasSet(fs *flag.FlagSet, name string) bool {
	found := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
}

func printCategoryStats(counts map[string]int) {
	type row struct {
		name  string
		count int
	}
	stats := make([]row, 0, len(counts))
	for name, count := range counts {
		stats = append(stats, row{name: name, count: count})
	}
	sort.Slice(stats, func(i, j int) bool {
		if stats[i].count != stats[j].count {
			return stats[i].count > stats[j].count
		}
		return stats[i].name < stats[j].name
	})
	for _, item := range stats {
		fmt.Printf("%s: %d\n", item.name, item.count)
	}
}

func printSourceStats(rows []ticketclassifier.Row) {
	counts := make(map[string]int)
	for _, row := range rows {
		counts[row.Source]++
	}
	fmt.Printf(
		"\nГибридный режим: правил=%d, модель=%d, не классифицировано=%d\n",
		counts[classifier.SourceRule],
		counts[classifier.SourceModel],
		counts[classifier.SourceUnclassified],
	)
}

func printDateSummary(result *ticketclassifier.ClassificationResult) {
	from, to := result.DateBounds()
	switch {
	case result.DateColumn != nil && from != nil && to != nil:
		fmt.Printf(
			"\nДаты: колонка «%s», период %s — %s\n",
			*result.DateColumn,
			from.Format("02.01.2006"),
			to.Format("02.01.2006"),
		)
	case result.DateColumn != nil:
		fmt.Printf("\nДаты: колонка «%s», значения не распознаны\n", *result.DateColumn)
	default:
		fmt.Println("\nДаты: колонка с датой не найдена")
	}
}
