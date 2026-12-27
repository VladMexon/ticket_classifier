package categories

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"
)

// Config — список правил классификации: версия и категории.
type Config struct {
	Version    uint32 `json:"version" toml:"version"`
	Categories []Rule `json:"categories" toml:"-"`
}

// Rule — одно правило классификации: имя категории, списки слов, вес и приоритет.
type Rule struct {
	Name     string   `json:"name" toml:"name"`
	Include  []string `json:"include" toml:"include"`
	Exclude  []string `json:"exclude" toml:"exclude"`
	Weight   float32  `json:"weight" toml:"weight"`
	Priority uint32   `json:"priority" toml:"priority"`
}

// Unclassified — имя для заявок, не подошедших ни под одну категорию.
const Unclassified = "Не классифицировано"

// rawConfig и rawRule повторяют структуру файла, но используют указатели для
// необязательных числовых полей: так отсутствующее значение отличается от
// явного нуля. Общие теги TOML/JSON позволяют применять значения по
// умолчанию в одном месте для обоих форматов.
type rawConfig struct {
	Version    *uint32   `json:"version" toml:"version"`
	Categories []rawRule `json:"categories" toml:"categories"`
	Category   []rawRule `json:"category" toml:"category"`
}

type rawRule struct {
	Name     string   `json:"name" toml:"name"`
	Include  []string `json:"include" toml:"include"`
	Exclude  []string `json:"exclude" toml:"exclude"`
	Weight   *float64 `json:"weight" toml:"weight"`
	Priority *uint32  `json:"priority" toml:"priority"`
}

// ParseTOML разбирает правила из TOML-строки и валидирует их.
func ParseTOML(text string) (*Config, error) {
	var raw rawConfig
	if err := toml.Unmarshal([]byte(text), &raw); err != nil {
		return nil, fmt.Errorf("не удалось разобрать categories.toml: %w", err)
	}
	cfg := raw.config()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// FromFile загружает конфиг из файла.
func FromFile(path string) (*Config, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("не удалось прочитать %s: %w", path, err)
	}
	return ParseTOML(string(content))
}

// Validate проверяет корректность конфига.
func (c *Config) Validate() error {
	if len(c.Categories) == 0 {
		return fmt.Errorf("список категорий пуст")
	}
	seen := make(map[string]struct{}, len(c.Categories))
	for _, category := range c.Categories {
		if _, exists := seen[category.Name]; exists {
			return fmt.Errorf("дублирующееся имя категории: «%s»", category.Name)
		}
		seen[category.Name] = struct{}{}
	}
	return nil
}

// UnmarshalJSON применяет значения по умолчанию так же, как TOML-парсер:
// отсутствующий version — 1, weight — 1, priority — 0, include/exclude — пустые.
// Принимается и alias "category".
func (c *Config) UnmarshalJSON(data []byte) error {
	var raw rawConfig
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*c = *raw.config()
	return nil
}

// UnmarshalJSON применяет значения по умолчанию к полям правила.
func (r *Rule) UnmarshalJSON(data []byte) error {
	var raw rawRule
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*r = raw.rule()
	return nil
}

func (raw rawConfig) config() *Config {
	version := uint32(1)
	if raw.Version != nil {
		version = *raw.Version
	}
	// В TOML массив таблиц называется [[category]]; [[categories]] принимается
	// для совместимости с JSON-именем поля.
	rawRules := raw.Category
	if len(rawRules) == 0 {
		rawRules = raw.Categories
	}
	rules := make([]Rule, len(rawRules))
	for i, item := range rawRules {
		rules[i] = item.rule()
	}
	return &Config{Version: version, Categories: rules}
}

func (raw rawRule) rule() Rule {
	weight := float32(1)
	if raw.Weight != nil {
		weight = float32(*raw.Weight)
	}
	priority := uint32(0)
	if raw.Priority != nil {
		priority = *raw.Priority
	}
	return Rule{
		Name:     raw.Name,
		Include:  nonNil(raw.Include),
		Exclude:  nonNil(raw.Exclude),
		Weight:   weight,
		Priority: priority,
	}
}

func nonNil(words []string) []string {
	if words == nil {
		return []string{}
	}
	return words
}
