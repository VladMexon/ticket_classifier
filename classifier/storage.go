package classifier

import (
	"compress/gzip"
	"encoding/gob"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const modelFormatVersion = 1

// modelState — сериализуемое представление модели.
//
// Поля экспортированы, потому что encoding/gob сериализует только
// экспортированные поля структуры.
type modelState struct {
	FormatVersion int
	HashBits      uint8
	MaxTokens     int
	CharMin       int
	CharMax       int
	Labels        []string
	IDF           []float32
	Weights       []float32
	Bias          []float32
}

// Save записывает модель в сжатый gob-файл атомарно (через временный файл).
func (m *Model) Save(path string) error {
	if m == nil {
		return fmt.Errorf("нельзя сохранить пустую модель")
	}
	state := m.state()
	if err := validateModelState(&state); err != nil {
		return err
	}
	return writeModelFile(path, &state)
}

func writeModelFile(path string, state *modelState) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("не удалось создать каталог модели: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".classifier-model-*.tmp")
	if err != nil {
		return fmt.Errorf("не удалось создать временный файл модели: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	writer, err := gzip.NewWriterLevel(tmp, gzip.BestSpeed)
	if err != nil {
		cleanup()
		return fmt.Errorf("не удалось создать gzip-поток: %w", err)
	}
	if err := gob.NewEncoder(writer).Encode(state); err != nil {
		_ = writer.Close()
		cleanup()
		return fmt.Errorf("не удалось сериализовать модель: %w", err)
	}
	if err := writer.Close(); err != nil {
		cleanup()
		return fmt.Errorf("не удалось завершить gzip: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("не удалось закрыть файл модели: %w", err)
	}
	if err := replaceModelFile(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("не удалось сохранить модель в %s: %w", path, err)
	}
	return nil
}

// replaceModelFile заменяет целевой файл временным. На Windows os.Rename
// не умеет перезаписывать существующий файл, поэтому там нужен fallback.
func replaceModelFile(tempPath, targetPath string) error {
	renameErr := os.Rename(tempPath, targetPath)
	if renameErr == nil {
		return nil
	}
	if err := os.Remove(targetPath); err == nil {
		if retryErr := os.Rename(tempPath, targetPath); retryErr == nil {
			return nil
		}
	}
	return renameErr
}

// LoadModel читает сохранённую модель и проверяет её структуру.
func LoadModel(path string) (*Model, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть модель %s: %w", path, err)
	}
	defer file.Close()

	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return nil, fmt.Errorf("не удалось прочитать модель %s: %w", path, err)
	}
	defer gzipReader.Close()

	var state modelState
	if err := gob.NewDecoder(gzipReader).Decode(&state); err != nil {
		return nil, fmt.Errorf("не удалось декодировать модель %s: %w", path, err)
	}
	if _, err := io.Copy(io.Discard, gzipReader); err != nil {
		return nil, fmt.Errorf("ошибка чтения модели %s: %w", path, err)
	}
	if err := validateModelState(&state); err != nil {
		return nil, fmt.Errorf("некорректная модель %s: %w", path, err)
	}
	return modelFromState(&state), nil
}

func (m *Model) state() modelState {
	return modelState{
		FormatVersion: m.formatVersion,
		HashBits:      m.spec.hashBits,
		MaxTokens:     m.spec.maxTokens,
		CharMin:       m.spec.charMin,
		CharMax:       m.spec.charMax,
		Labels:        append([]string(nil), m.labels...),
		IDF:           append([]float32(nil), m.idf...),
		Weights:       append([]float32(nil), m.weights...),
		Bias:          append([]float32(nil), m.bias...),
	}
}

func modelFromState(state *modelState) *Model {
	return &Model{
		formatVersion: state.FormatVersion,
		spec: vectorizerSpec{
			hashBits:  state.HashBits,
			maxTokens: state.MaxTokens,
			charMin:   state.CharMin,
			charMax:   state.CharMax,
		},
		labels:  state.Labels,
		idf:     state.IDF,
		weights: state.Weights,
		bias:    state.Bias,
	}
}

func validateModelState(state *modelState) error {
	if state.FormatVersion != modelFormatVersion {
		return fmt.Errorf("неподдерживаемая версия модели: %d", state.FormatVersion)
	}
	if state.HashBits < 4 || state.HashBits > maxHashBits {
		return fmt.Errorf("некорректный hash-bits модели: %d", state.HashBits)
	}
	if state.MaxTokens < 1 {
		return fmt.Errorf("некорректный max-tokens модели: %d", state.MaxTokens)
	}
	if state.CharMin < 1 || state.CharMax < state.CharMin || state.CharMax > 8 {
		return fmt.Errorf("некорректный диапазон n-грамм модели: %d..%d", state.CharMin, state.CharMax)
	}
	if len(state.Labels) < 2 {
		return fmt.Errorf("в модели должно быть минимум две категории, получено %d", len(state.Labels))
	}

	seen := make(map[string]struct{}, len(state.Labels))
	for _, label := range state.Labels {
		if strings.TrimSpace(label) == "" {
			return fmt.Errorf("пустое имя категории в модели")
		}
		if _, exists := seen[label]; exists {
			return fmt.Errorf("дублирующаяся категория в модели: %q", label)
		}
		seen[label] = struct{}{}
	}

	dimension := 1 << state.HashBits
	if len(state.IDF) != dimension {
		return fmt.Errorf("размер IDF не совпадает с hash-bits: %d != %d", len(state.IDF), dimension)
	}
	expectedWeights := dimension * len(state.Labels)
	if len(state.Weights) != expectedWeights {
		return fmt.Errorf("размер весов не совпадает: %d != %d", len(state.Weights), expectedWeights)
	}
	if len(state.Bias) != len(state.Labels) {
		return fmt.Errorf("размер bias не совпадает: %d != %d", len(state.Bias), len(state.Labels))
	}
	return nil
}
