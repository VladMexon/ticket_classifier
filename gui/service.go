package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"ticket_classifier"
	"ticket_classifier/categories"
	"ticket_classifier/classifier"
	"ticket_classifier/dates"
)

// AppService — состояние GUI и методы, доступные фронтенду через Wails.
type AppService struct {
	mu                sync.RWMutex
	app               *application.App
	config            *categories.Config
	configPath        string
	defaultConfigPath string
	settingsPath      string
	settings          AppSettings
	settingsErr       string
	models            modelCache
	results           []*ticketclassifier.ClassificationResult
	resultByPath      map[string]*ticketclassifier.ClassificationResult
	lastPaths         []string
}

func newAppService(
	configPath, defaultConfigPath string,
	cfg *categories.Config,
) *AppService {
	if cfg == nil {
		cfg = ticketclassifier.DefaultConfig()
	}
	settingsPath := settingsFileForConfig(configPath)
	settings, settingsErr := loadInitialSettings(settingsPath)
	return &AppService{
		config:            cfg,
		configPath:        configPath,
		defaultConfigPath: defaultConfigPath,
		settingsPath:      settingsPath,
		settings:          settings,
		settingsErr:       settingsErr,
		results:           make([]*ticketclassifier.ClassificationResult, 0),
		resultByPath:      make(map[string]*ticketclassifier.ClassificationResult),
	}
}

func (s *AppService) setApp(app *application.App) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.app = app
}

// PickInputFiles открывает диалог выбора xlsx-файлов. Пустой срез означает,
// что пользователь отменил выбор.
func (s *AppService) PickInputFiles() ([]string, error) {
	app := s.application()
	if app == nil {
		return nil, fmt.Errorf("приложение ещё не запущено")
	}
	paths, err := app.Dialog.OpenFile().
		CanChooseFiles(true).
		AddFilter("Excel файлы", "*.xlsx;*.xlsm;*.xls").
		PromptForMultipleSelection()
	if err != nil {
		return nil, fmt.Errorf("ошибка диалога: %w", err)
	}
	if paths == nil {
		return []string{}, nil
	}
	return paths, nil
}

// PickSavePath открывает диалог сохранения отчёта. Пустая строка означает
// отмену выбора.
func (s *AppService) PickSavePath(defaultName string) (string, error) {
	app := s.application()
	if app == nil {
		return "", fmt.Errorf("приложение ещё не запущено")
	}
	path, err := app.Dialog.SaveFile().
		SetFilename(defaultName).
		AddFilter("Excel файл", "*.xlsx").
		PromptForSingleSelection()
	if err != nil {
		return "", fmt.Errorf("ошибка диалога: %w", err)
	}
	return path, nil
}

// ClassifyFiles классифицирует выбранные файлы, шлёт прогресс и сохраняет
// результаты в кэш. Сводки возвращаются фронтенду для панели фильтров.
func (s *AppService) ClassifyFiles(paths []string) ([]FileSummary, error) {
	cfg, hybrid, mode, opts, err := s.prepareClassification()
	if err != nil {
		return nil, err
	}

	summaries := make([]FileSummary, 0, len(paths))
	results := make([]*ticketclassifier.ClassificationResult, 0, len(paths))
	total := len(paths)

	for i, path := range paths {
		s.emitProgress(i, total, fileBaseName(path))
		result, err := classifyPath(path, cfg, hybrid, opts)
		if err != nil {
			return nil, err
		}
		s.emitProgress(i+1, total, result.SourceName)
		summaries = append(summaries, summarizeResult(result, mode))
		results = append(results, result)
	}

	s.mu.Lock()
	s.results = results
	s.resultByPath = make(map[string]*ticketclassifier.ClassificationResult, len(paths))
	for index, path := range paths {
		s.resultByPath[path] = results[index]
	}
	s.lastPaths = append([]string(nil), paths...)
	s.mu.Unlock()

	return summaries, nil
}

func (s *AppService) prepareClassification() (
	*categories.Config,
	*classifier.Hybrid,
	string,
	ticketclassifier.ClassifyOptions,
	error,
) {
	cfg := s.currentConfig()
	if cfg == nil {
		return nil, nil, "", ticketclassifier.ClassifyOptions{},
			fmt.Errorf("не заданы правила категорий")
	}
	settings := s.settingsSnapshot()
	settingsPath := s.settingsPathSnapshot()

	var hybrid *classifier.Hybrid
	mode := "rules"
	if settings.HybridEnabled {
		model, err := s.modelForSettings(settingsPath, settings)
		if err != nil {
			return nil, nil, "", ticketclassifier.ClassifyOptions{}, fmt.Errorf(
				"гибридный режим включён, но модель недоступна (%s): %w. "+
					"Укажите существующий файл модели в настройках или отключите гибридный режим",
				settings.ModelPath, err,
			)
		}
		hybrid, err = classifier.NewHybrid(cfg, model, classifier.HybridOptions{
			Threshold: settings.Threshold,
			Margin:    settings.Margin,
		})
		if err != nil {
			return nil, nil, "", ticketclassifier.ClassifyOptions{}, err
		}
		mode = "hybrid"
	}
	return cfg, hybrid, mode, settings.classifyOptions(), nil
}

func classifyPath(
	path string,
	cfg *categories.Config,
	hybrid *classifier.Hybrid,
	opts ticketclassifier.ClassifyOptions,
) (*ticketclassifier.ClassificationResult, error) {
	if hybrid != nil {
		return ticketclassifier.ClassifyFileHybridWithOptions(path, hybrid, opts)
	}
	return ticketclassifier.ClassifyFileWithOptions(path, cfg, opts)
}

// InspectFiles читает заголовки файлов, чтобы GUI мог предложить доступные
// колонки для описания и очереди.
func (s *AppService) InspectFiles(paths []string) []FileInspection {
	inspections := make([]FileInspection, 0, len(paths))
	for _, path := range paths {
		inspection := FileInspection{
			Path:    path,
			Name:    filepath.Base(path),
			Headers: []string{},
		}
		headers, err := ticketclassifier.ReadHeaders(path)
		if err != nil {
			inspection.Error = err.Error()
			inspections = append(inspections, inspection)
			continue
		}
		inspection.Headers = headers
		if dateIdx, ok := dates.FindDateColumn(headers); ok {
			column := headers[dateIdx]
			inspection.DateColumn = &column
		}
		inspections = append(inspections, inspection)
	}
	return inspections
}

// PickModelFile открывает диалог выбора файла обученной модели.
func (s *AppService) PickModelFile() (string, error) {
	app := s.application()
	if app == nil {
		return "", fmt.Errorf("приложение ещё не запущено")
	}
	path, err := app.Dialog.OpenFile().
		CanChooseFiles(true).
		AddFilter("Модель классификатора", "*.model").
		PromptForSingleSelection()
	if err != nil {
		return "", fmt.Errorf("ошибка диалога: %w", err)
	}
	return path, nil
}

// TrainModel обучает модель по выбранным xlsx-файлам с текущими правилами и
// настройками столбцов, сохраняет её и включает гибридный режим.
func (s *AppService) TrainModel(paths []string) (TrainReport, error) {
	cfg := s.currentConfig()
	if cfg == nil {
		return TrainReport{}, fmt.Errorf("не заданы правила категорий")
	}
	if len(paths) == 0 {
		s.mu.RLock()
		paths = append([]string(nil), s.lastPaths...)
		s.mu.RUnlock()
	}
	if len(paths) == 0 {
		return TrainReport{}, fmt.Errorf("сначала добавьте и классифицируйте хотя бы один файл")
	}

	s.mu.RLock()
	settings := s.settings
	settingsPath := s.settingsPath
	s.mu.RUnlock()
	if resolveModelPath(settingsPath, settings.ModelPath) == "" {
		return TrainReport{}, fmt.Errorf("укажите путь к модели в настройках")
	}

	exampleOpts := ticketclassifier.ExampleOptions{
		DescriptionColumn: settings.DescriptionColumn,
		ContextColumns:    settings.classifyOptions().ContextColumns,
	}
	examples := make([]classifier.Example, 0, 1024)
	for _, path := range paths {
		fileExamples, err := ticketclassifier.LoadTrainingExamplesWithOptions(path, cfg, exampleOpts)
		if err != nil {
			return TrainReport{}, fmt.Errorf("%s: %w", fileBaseName(path), err)
		}
		examples = append(examples, fileExamples...)
	}

	trainOpts := classifier.DefaultTrainOptions()
	trainOpts.Epochs = settings.TrainEpochs
	start := time.Now()
	var holdout *HoldoutMetrics
	if settings.TrainHoldout > 0 {
		trainExamples, validationExamples := classifier.GroupSplit(examples, settings.TrainHoldout)
		// Маленькая выборка может разбиться так, что в train останется
		// одна категория. Это не ошибка обучения: пропускаем только оценку.
		if len(trainExamples) > 0 && len(validationExamples) > 0 &&
			uniqueExampleLabels(trainExamples) >= 2 {
			if evalModel, evalErr := classifier.Train(trainExamples, trainOpts); evalErr == nil {
				eval := classifier.Evaluate(evalModel, validationExamples)
				holdout = &HoldoutMetrics{
					Train:      len(trainExamples),
					Validation: len(validationExamples),
					Accuracy:   eval.Accuracy,
					MacroF1:    eval.MacroF1,
				}
			}
		}
	}

	model, err := classifier.Train(examples, trainOpts)
	if err != nil {
		return TrainReport{}, err
	}
	modelPath := resolveModelPath(settingsPath, settings.ModelPath)
	if modelPath == "" {
		return TrainReport{}, fmt.Errorf("в настройках не указан путь к модели")
	}
	if err := model.Save(modelPath); err != nil {
		return TrainReport{}, err
	}

	settings.HybridEnabled = true
	if err := writeSettings(settingsPath, settings); err != nil {
		return TrainReport{}, fmt.Errorf("модель сохранена, но не удалось сохранить настройки: %w", err)
	}
	s.mu.Lock()
	s.settings = settings
	s.settingsErr = ""
	s.lastPaths = append([]string(nil), paths...)
	s.invalidateResultsLocked()
	s.mu.Unlock()

	size := int64(0)
	if stat, statErr := os.Stat(modelPath); statErr == nil {
		size = stat.Size()
	}
	return TrainReport{
		ModelPath:      modelPath,
		Examples:       len(examples),
		Classes:        len(model.Classes()),
		DurationSec:    time.Since(start).Seconds(),
		Holdout:        holdout,
		HybridEnabled:  true,
		ModelSizeBytes: size,
	}, nil
}

func uniqueExampleLabels(examples []classifier.Example) int {
	labels := make(map[string]struct{}, 4)
	for _, example := range examples {
		labels[example.Label] = struct{}{}
	}
	return len(labels)
}

// GetClassifiedPage возвращает страницу данных с поиском, фильтром категории
// и отбором по датам.
func (s *AppService) GetClassifiedPage(
	fileIndex, page, pageSize int,
	search, categoryFilter, dateFrom, dateTo string,
) DataPageResponse {
	safePageSize := max(pageSize, 1)
	results := s.resultsSnapshot()
	if len(results) == 0 {
		return emptyDataPage(safePageSize)
	}

	if fileIndex < 0 {
		fileIndex = 0
	}
	if fileIndex >= len(results) {
		fileIndex = len(results) - 1
	}
	result := results[fileIndex]

	searchNeedle := strings.ToLower(strings.TrimSpace(search))
	categoryNeedle := strings.TrimSpace(categoryFilter)
	filter := dates.FilterFromISO(dateFrom, dateTo)

	rowsWithoutDate := 0
	filteredIndexes := make([]int, 0, len(result.Rows))

	for index, row := range result.Rows {
		var date *time.Time
		if index < len(result.Dates) {
			date = result.Dates[index]
		}

		// Отбор по периоду идёт первым: он же отсеивает строки без даты.
		if !filter.IsEmpty() {
			if date == nil {
				rowsWithoutDate++
			}
			if !filter.Accepts(date) {
				continue
			}
		}
		if categoryNeedle != "" && row.Category != categoryNeedle {
			continue
		}
		if searchNeedle != "" && !rowMatchesSearch(row, searchNeedle) {
			continue
		}
		filteredIndexes = append(filteredIndexes, index)
	}

	totalFiltered := len(filteredIndexes)
	totalPages := max((totalFiltered+safePageSize-1)/safePageSize, 1)
	currentPage := page
	if currentPage < 1 {
		currentPage = 1
	}
	if currentPage > totalPages {
		currentPage = totalPages
	}

	start := (currentPage - 1) * safePageSize
	end := min(start+safePageSize, totalFiltered)
	pageRows := make([][]any, 0, max(end-start, 0))
	rowMeta := make([]RowMeta, 0, max(end-start, 0))
	if start < totalFiltered {
		for _, index := range filteredIndexes[start:end] {
			row := result.Rows[index]
			cells := append([]string(nil), row.Cells...)
			pageRows = append(pageRows, []any{cells, row.Category})
			rowMeta = append(rowMeta, RowMeta{
				Source:     row.Source,
				Confidence: row.Confidence,
			})
		}
	}

	categories := sortedKeys(result.CategoryCount)
	files := make([]string, len(results))
	for i, item := range results {
		files[i] = item.SourceName
	}

	return DataPageResponse{
		FileName:        result.SourceName,
		Headers:         append([]string(nil), result.Headers...),
		Rows:            pageRows,
		RowMeta:         rowMeta,
		TotalFiltered:   totalFiltered,
		TotalFile:       len(result.Rows),
		Page:            currentPage,
		PageSize:        safePageSize,
		TotalPages:      totalPages,
		Categories:      categories,
		Files:           files,
		RowsWithoutDate: rowsWithoutDate,
		DateColumn:      result.DateColumn,
	}
}

// GetDataset возвращает категории и динамику по периодам с учётом отбора дат.
func (s *AppService) GetDataset(
	fileIndex int,
	dateFrom, dateTo, groupBy string,
) DatasetResponse {
	group := dates.ParseGroupBy(groupBy)
	results := s.resultsSnapshot()
	if len(results) == 0 {
		return DatasetResponse{
			GroupBy:       group.String(),
			CategoryCount: map[string]int{},
			Timeline:      []TimelinePoint{},
		}
	}

	if fileIndex < 0 {
		fileIndex = 0
	}
	if fileIndex >= len(results) {
		fileIndex = len(results) - 1
	}
	result := results[fileIndex]

	filter := dates.FilterFromISO(dateFrom, dateTo)
	filtered := ticketclassifier.FilterRows(result, filter)
	boundsFrom, boundsTo := result.DateBounds()

	periods := ticketclassifier.PeriodCounts(&filtered, group)
	timeline := make([]TimelinePoint, 0, len(periods))
	for _, point := range periods {
		timeline = append(timeline, TimelinePoint{
			Key:   point.Key,
			Label: point.Label,
			Count: point.Count,
		})
	}

	return DatasetResponse{
		FileName:      result.SourceName,
		TotalFile:     result.Total(),
		TotalFiltered: len(filtered.Rows),
		DatedRows:     countDatedRows(result.Dates),
		DateColumn:    result.DateColumn,
		DateFrom:      isoDatePtr(boundsFrom),
		DateTo:        isoDatePtr(boundsTo),
		GroupBy:       group.String(),
		CategoryCount: filtered.CategoryCount,
		Timeline:      timeline,
	}
}

// SaveReportFile сохраняет отчёт по одному файлу в xlsx с диаграммами.
// Если файл уже классифицирован в текущей сессии, берётся кэш по имени файла.
func (s *AppService) SaveReportFile(
	inputPath, outputPath,
	dateFrom, dateTo, groupBy string,
) (string, error) {
	cached := s.findCachedResult(inputPath)
	group := dates.ParseGroupBy(groupBy)
	filter := dates.FilterFromISO(dateFrom, dateTo)

	result := cached
	if result == nil {
		cfg, hybrid, _, opts, err := s.prepareClassification()
		if err != nil {
			return "", err
		}
		classified, err := classifyPath(inputPath, cfg, hybrid, opts)
		if err != nil {
			return "", err
		}
		result = classified
	}

	if err := ticketclassifier.SaveReportFiltered(result, outputPath, filter, group); err != nil {
		return "", err
	}
	return outputPath, nil
}

// GetCategories возвращает текущий конфиг для редактора категорий.
func (s *AppService) GetCategories() *categories.Config {
	return s.currentConfig()
}

// ReloadCategories перечитывает categories.toml с диска. Полезно, когда файл
// правил правят вручную в текстовом редакторе при открытом приложении.
func (s *AppService) ReloadCategories() (*categories.Config, error) {
	s.mu.RLock()
	configPath := s.configPath
	s.mu.RUnlock()

	cfg, err := categories.FromFile(configPath)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.config = cfg
	s.invalidateResultsLocked()
	s.mu.Unlock()
	return cfg, nil
}

// SetCategories проверяет и сохраняет изменённый конфиг в файл и состояние.
func (s *AppService) SetCategories(configTOML string) error {
	cfg, err := categories.ParseTOML(configTOML)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ticketclassifier.WriteConfig(s.configPath, configTOML); err != nil {
		return err
	}
	s.config = cfg
	s.invalidateResultsLocked()
	return nil
}

// SetDefaultCategories запоминает текущую конфигурацию как пользовательский
// эталон для кнопки «Сбросить к стандартным».
func (s *AppService) SetDefaultCategories(configTOML string) error {
	cfg, err := categories.ParseTOML(configTOML)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ticketclassifier.WriteConfig(s.defaultConfigPath, configTOML); err != nil {
		return err
	}
	if err := ticketclassifier.WriteConfig(s.configPath, configTOML); err != nil {
		return err
	}
	s.config = cfg
	return nil
}

// ResetCategories восстанавливает пользовательский эталон, если он задан,
// иначе встроенные правила из categories.toml.
func (s *AppService) ResetCategories() (ResetOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var cfg *categories.Config
	var contents, source string

	data, err := os.ReadFile(s.defaultConfigPath)
	switch {
	case err == nil:
		cfg, err = categories.ParseTOML(string(data))
		if err != nil {
			return ResetOutcome{}, err
		}
		contents = string(data)
		source = "user"
	case os.IsNotExist(err):
		cfg = ticketclassifier.DefaultConfig()
		contents = ticketclassifier.DefaultCategoriesTOML()
		source = "factory"
	default:
		return ResetOutcome{}, err
	}

	if err := ticketclassifier.WriteConfig(s.configPath, contents); err != nil {
		return ResetOutcome{}, err
	}
	s.config = cfg
	s.invalidateResultsLocked()
	return ResetOutcome{Config: *cfg, Source: source}, nil
}

func (s *AppService) application() *application.App {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.app
}

func (s *AppService) currentConfig() *categories.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config
}

func (s *AppService) resultsSnapshot() []*ticketclassifier.ClassificationResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]*ticketclassifier.ClassificationResult(nil), s.results...)
}

func (s *AppService) findCachedResult(path string) *ticketclassifier.ClassificationResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.resultByPath[path]
}

func (s *AppService) invalidateResultsLocked() {
	s.results = nil
	s.resultByPath = make(map[string]*ticketclassifier.ClassificationResult)
}

func (s *AppService) emitProgress(processed, total int, file string) {
	app := s.application()
	if app == nil {
		return
	}
	app.Event.Emit("classify-progress", ProgressEvent{
		Processed:   processed,
		Total:       total,
		CurrentFile: file,
	})
}

func summarizeResult(result *ticketclassifier.ClassificationResult, mode string) FileSummary {
	from, to := result.DateBounds()
	sources := make(map[string]int, 3)
	for _, row := range result.Rows {
		sources[row.Source]++
	}
	warnings := append([]string(nil), result.Warnings...)
	if warnings == nil {
		warnings = []string{}
	}
	return FileSummary{
		SourceName:    result.SourceName,
		Total:         result.Total(),
		CategoryCount: result.CategoryCount,
		DateColumn:    result.DateColumn,
		DateFrom:      isoDatePtr(from),
		DateTo:        isoDatePtr(to),
		DatedRows:     countDatedRows(result.Dates),
		Mode:          mode,
		Sources:       sources,
		Warnings:      warnings,
	}
}

func emptyDataPage(pageSize int) DataPageResponse {
	return DataPageResponse{
		Headers:    []string{},
		Rows:       [][]any{},
		RowMeta:    []RowMeta{},
		Page:       1,
		PageSize:   pageSize,
		Categories: []string{},
		Files:      []string{},
	}
}

func rowMatchesSearch(row ticketclassifier.Row, needle string) bool {
	if strings.Contains(strings.ToLower(row.Category), needle) {
		return true
	}
	for _, cell := range row.Cells {
		if strings.Contains(strings.ToLower(cell), needle) {
			return true
		}
	}
	return false
}

func sortedKeys(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func countDatedRows(datesList []*time.Time) int {
	count := 0
	for _, date := range datesList {
		if date != nil {
			count++
		}
	}
	return count
}

func isoDatePtr(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := dates.ToISO(*value)
	return &formatted
}

func fileBaseName(path string) string {
	return filepath.Base(path)
}
