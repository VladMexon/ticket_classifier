package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ticket_classifier"
	"ticket_classifier/classifier"
)

const defaultModelFile = "classifier.model"

// AppSettings — пользовательские настройки GUI, сохраняемые рядом с
// categories.toml в settings.json.
type AppSettings struct {
	// DescriptionColumn — имя колонки с текстом заявки для классификации.
	DescriptionColumn string `json:"description_column"`
	// UseQueue включает учёт очереди как дополнительного признака.
	UseQueue bool `json:"use_queue"`
	// QueueColumn — имя колонки с очередью (по умолчанию «Рабочая группа исполнителя»).
	QueueColumn string `json:"queue_column"`
	// ContextColumns — дополнительные колонки-контекст через запятую.
	ContextColumns []string `json:"context_columns"`
	// HybridEnabled включает гибридную классификацию «правила + модель».
	HybridEnabled bool `json:"hybrid_enabled"`
	// ModelPath — путь к файлу модели; относительный путь считается от папки settings.json.
	ModelPath string `json:"model_path"`
	// Threshold и Margin ограничивают доверие к модели в гибридном режиме.
	Threshold float64 `json:"threshold"`
	Margin    float64 `json:"margin"`
	// TrainEpochs и TrainHoldout задают параметры обучения модели из GUI.
	TrainEpochs  int     `json:"train_epochs"`
	TrainHoldout float64 `json:"train_holdout"`
}

// DefaultAppSettings возвращает настройки по умолчанию.
func DefaultAppSettings() AppSettings {
	hybrid := classifier.DefaultHybridOptions()
	return AppSettings{
		DescriptionColumn: "Описание",
		UseQueue:          false,
		QueueColumn:       "Рабочая группа исполнителя",
		ContextColumns:    []string{},
		HybridEnabled:     true,
		ModelPath:         defaultModelFile,
		Threshold:         hybrid.Threshold,
		Margin:            hybrid.Margin,
		TrainEpochs:       classifier.DefaultTrainOptions().Epochs,
		TrainHoldout:      0.2,
	}
}

// ModelInfo — состояние файла модели для страницы настроек.
type ModelInfo struct {
	Path         string   `json:"path"`
	ResolvedPath string   `json:"resolved_path"`
	Exists       bool     `json:"exists"`
	Loaded       bool     `json:"loaded"`
	Classes      []string `json:"classes"`
	SizeBytes    int64    `json:"size_bytes"`
	ModifiedAt   *string  `json:"modified_at"`
	Error        string   `json:"error,omitempty"`
}

// SettingsState — снимок настроек и состояния модели для фронтенда.
type SettingsState struct {
	Settings     AppSettings `json:"settings"`
	Defaults     AppSettings `json:"defaults"`
	Model        ModelInfo   `json:"model"`
	SettingsPath string      `json:"settings_path"`
	ConfigPath   string      `json:"config_path"`
	LoadError    string      `json:"load_error,omitempty"`
}

// FileInspection — заголовки файла и найденная колонка даты.
type FileInspection struct {
	Path       string   `json:"path"`
	Name       string   `json:"name"`
	Headers    []string `json:"headers"`
	DateColumn *string  `json:"date_column"`
	Error      string   `json:"error,omitempty"`
}

// TrainReport — итог обучения модели из GUI.
type TrainReport struct {
	ModelPath      string          `json:"model_path"`
	Examples       int             `json:"examples"`
	Classes        int             `json:"classes"`
	DurationSec    float64         `json:"duration_sec"`
	Holdout        *HoldoutMetrics `json:"holdout,omitempty"`
	HybridEnabled  bool            `json:"hybrid_enabled"`
	ModelSizeBytes int64           `json:"model_size_bytes"`
}

// HoldoutMetrics — оценка качества на проверочной выборке (group split).
type HoldoutMetrics struct {
	Train      int     `json:"train"`
	Validation int     `json:"validation"`
	Accuracy   float64 `json:"accuracy"`
	MacroF1    float64 `json:"macro_f1"`
}

// loadInitialSettings читает settings.json, а если его ещё нет — берёт
// значения по умолчанию. Для свежей установки без файла модели гибридный
// режим выключается, чтобы первая классификация не падала с ошибкой.
func loadInitialSettings(path string) (AppSettings, string) {
	defaults := DefaultAppSettings()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if !pathExists(resolveModelPath(path, defaults.ModelPath)) {
			defaults.HybridEnabled = false
		}
		return defaults, ""
	}
	if err != nil {
		return fallbackSettings(path, defaults), fmt.Sprintf("не удалось прочитать %s: %v", path, err)
	}

	// Начинаем с дефолтов и перекрываем только присутствующие в JSON поля:
	// так явный 0 для margin/holdout не путается с отсутствующим значением.
	settings := defaults
	if err := json.Unmarshal(data, &settings); err != nil {
		return fallbackSettings(path, defaults), fmt.Sprintf("не удалось разобрать %s: %v", path, err)
	}
	settings = normalizeSettings(settings)
	if err := validateAppSettings(settings); err != nil {
		return fallbackSettings(path, defaults), err.Error()
	}
	return settings, ""
}

func fallbackSettings(path string, defaults AppSettings) AppSettings {
	if !pathExists(resolveModelPath(path, defaults.ModelPath)) {
		defaults.HybridEnabled = false
	}
	return defaults
}

func normalizeSettings(settings AppSettings) AppSettings {
	settings.DescriptionColumn = strings.TrimSpace(settings.DescriptionColumn)
	settings.QueueColumn = strings.TrimSpace(settings.QueueColumn)
	settings.ModelPath = strings.TrimSpace(settings.ModelPath)
	contexts := make([]string, 0, len(settings.ContextColumns))
	seen := make(map[string]struct{}, len(settings.ContextColumns))
	for _, column := range settings.ContextColumns {
		name := strings.TrimSpace(column)
		if name == "" {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		contexts = append(contexts, name)
	}
	settings.ContextColumns = contexts
	return settings
}

func validateAppSettings(settings AppSettings) error {
	if strings.TrimSpace(settings.DescriptionColumn) == "" {
		return fmt.Errorf("укажите колонку с описанием заявки")
	}
	if settings.UseQueue && strings.TrimSpace(settings.QueueColumn) == "" {
		return fmt.Errorf("укажите колонку с очередью или отключите её учёт")
	}
	if settings.HybridEnabled && strings.TrimSpace(settings.ModelPath) == "" {
		return fmt.Errorf("укажите путь к модели или отключите гибридный режим")
	}
	if settings.Threshold <= 0 || settings.Threshold > 1 {
		return fmt.Errorf("порог уверенности должен быть в (0, 1], получено %v", settings.Threshold)
	}
	if settings.Margin < 0 || settings.Margin > 1 {
		return fmt.Errorf("margin должен быть в [0, 1], получено %v", settings.Margin)
	}
	if settings.TrainEpochs < 1 || settings.TrainEpochs > 100 {
		return fmt.Errorf("число эпох обучения должно быть от 1 до 100")
	}
	if settings.TrainHoldout < 0 || settings.TrainHoldout >= 1 {
		return fmt.Errorf("доля проверки должна быть в [0, 1), получено %v", settings.TrainHoldout)
	}
	return nil
}

func (s AppSettings) classifyOptions() ticketclassifier.ClassifyOptions {
	columns := make([]string, 0, len(s.ContextColumns)+1)
	if s.UseQueue && strings.TrimSpace(s.QueueColumn) != "" {
		columns = append(columns, s.QueueColumn)
	}
	columns = append(columns, s.ContextColumns...)
	return ticketclassifier.ClassifyOptions{
		DescriptionColumn: s.DescriptionColumn,
		ContextColumns:    columns,
	}
}

func resolveModelPath(settingsPath, modelPath string) string {
	modelPath = strings.TrimSpace(modelPath)
	if modelPath == "" {
		return ""
	}
	if filepath.IsAbs(modelPath) {
		return filepath.Clean(modelPath)
	}
	return filepath.Clean(filepath.Join(filepath.Dir(settingsPath), modelPath))
}

func settingsFileForConfig(configPath string) string {
	dir := filepath.Dir(configPath)
	if dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "settings.json")
}

func (s *AppService) GetSettings() SettingsState {
	s.mu.RLock()
	settings := s.settings
	configPath := s.configPath
	settingsPath := s.settingsPath
	loadError := s.settingsErr
	s.mu.RUnlock()
	return s.buildSettingsState(settings, configPath, settingsPath, loadError)
}

// SetSettings проверяет, сохраняет и применяет настройки. Результаты прошлой
// классификации сбрасываются, потому что они посчитаны по старым правилам.
func (s *AppService) SetSettings(settings AppSettings) (SettingsState, error) {
	settings = normalizeSettings(settings)
	if err := validateAppSettings(settings); err != nil {
		return SettingsState{}, err
	}

	s.mu.Lock()
	settingsPath := s.settingsPath
	configPath := s.configPath
	if err := writeSettings(settingsPath, settings); err != nil {
		s.mu.Unlock()
		return SettingsState{}, err
	}
	s.settings = settings
	s.settingsErr = ""
	s.invalidateResultsLocked()
	s.mu.Unlock()
	return s.buildSettingsState(settings, configPath, settingsPath, ""), nil
}

// ResetSettings возвращает настройки по умолчанию.
func (s *AppService) ResetSettings() (SettingsState, error) {
	s.mu.RLock()
	settingsPath := s.settingsPath
	configPath := s.configPath
	s.mu.RUnlock()

	defaults := fallbackSettings(settingsPath, DefaultAppSettings())
	s.mu.Lock()
	if err := writeSettings(settingsPath, defaults); err != nil {
		s.mu.Unlock()
		return SettingsState{}, err
	}
	s.settings = defaults
	s.settingsErr = ""
	s.invalidateResultsLocked()
	s.mu.Unlock()
	return s.buildSettingsState(defaults, configPath, settingsPath, ""), nil
}

func (s *AppService) buildSettingsState(
	settings AppSettings,
	configPath, settingsPath, loadError string,
) SettingsState {
	defaults := DefaultAppSettings()
	if !pathExists(resolveModelPath(settingsPath, defaults.ModelPath)) {
		defaults.HybridEnabled = false
	}
	return SettingsState{
		Settings:     settings,
		Defaults:     defaults,
		Model:        s.inspectModel(settingsPath, settings.ModelPath),
		SettingsPath: settingsPath,
		ConfigPath:   configPath,
		LoadError:    loadError,
	}
}

func writeSettings(path string, settings AppSettings) error {
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return ticketclassifier.WriteConfig(path, string(data))
}

func pathExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

func (s *AppService) inspectModel(settingsPath, modelPath string) ModelInfo {
	resolved := resolveModelPath(settingsPath, modelPath)
	info := ModelInfo{
		Path:         modelPath,
		ResolvedPath: resolved,
		Classes:      []string{},
	}
	if resolved == "" {
		info.Error = "путь к модели не задан"
		return info
	}
	stat, err := os.Stat(resolved)
	if err != nil {
		if os.IsNotExist(err) {
			info.Error = "файл модели не найден"
		} else {
			info.Error = err.Error()
		}
		return info
	}
	info.Exists = true
	info.SizeBytes = stat.Size()
	if !stat.IsDir() {
		modified := stat.ModTime().Format(time.RFC3339)
		info.ModifiedAt = &modified
	}
	model, err := s.models.load(resolved)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	info.Loaded = true
	info.Classes = model.Classes()
	return info
}

// modelCache загружает модель один раз на каждую пару «путь + mtime + размер».
// Так повторные запросы настроек не декодируют многомегабайтный файл заново.
type modelCache struct {
	mu        sync.Mutex
	path      string
	size      int64
	modTime   time.Time
	model     *classifier.Model
	loadError error
	loaded    bool
}

func (c *modelCache) load(path string) (*classifier.Model, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	stat, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть модель %s: %w", path, err)
	}
	if c.loaded && c.path == path && c.size == stat.Size() && c.modTime.Equal(stat.ModTime()) {
		return c.model, c.loadError
	}

	model, loadErr := classifier.LoadModel(path)
	c.path = path
	c.size = stat.Size()
	c.modTime = stat.ModTime()
	c.model = model
	c.loadError = loadErr
	c.loaded = true
	return model, loadErr
}

func (s *AppService) modelForSettings(settingsPath string, settings AppSettings) (*classifier.Model, error) {
	path := resolveModelPath(settingsPath, settings.ModelPath)
	if path == "" {
		return nil, fmt.Errorf("не задан путь к модели")
	}
	return s.models.load(path)
}

func (s *AppService) settingsPathSnapshot() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settingsPath
}

func (s *AppService) settingsSnapshot() AppSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}
