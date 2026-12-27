package categories

import (
	"encoding/json"
	"strings"
	"testing"
)

func configWith(include, exclude []string) *Config {
	return &Config{
		Version: 2,
		Categories: []Rule{{
			Name:     "Тест",
			Include:  include,
			Exclude:  exclude,
			Weight:   1.0,
			Priority: 0,
		}},
	}
}

func matches(include []string, text string) bool {
	return configWith(include, nil).Classify(text) == "Тест"
}

func TestUppercaseRuleMatchesLowercaseText(t *testing.T) {
	cases := []struct {
		include []string
		text    string
	}{
		{[]string{"ORA"}, "ошибка ora на кассе"},
		{[]string{"Wi-Fi"}, "не работает wi-fi"},
		{[]string{"VPN"}, "не поднимается vpn-туннель"},
		{[]string{"Excel"}, "не открывается excel"},
		{[]string{"ViPNet"}, "Проблема с ViPNet Клиент"},
		{[]string{"Wi-Fi"}, "Wi-Fi не работает"},
	}
	for _, tc := range cases {
		if !matches(tc.include, tc.text) {
			t.Errorf("правило %v не нашло %q", tc.include, tc.text)
		}
	}
}

func TestDashVariantsEquivalentToSpace(t *testing.T) {
	texts := []string{
		"не работает wi-fi",
		"не работает wi–fi",
		"не работает wi—fi",
		"не работает wi‑fi",
		"не работает wi fi",
		"не работает wi\u00a0fi",
	}
	for _, text := range texts {
		if !matches([]string{"wi-fi"}, text) {
			t.Errorf("wi-fi не найдено в %q", text)
		}
	}
}

func TestDashInRuleIsNormalizedToo(t *testing.T) {
	if !matches([]string{"b2b–обмен"}, "ошибка b2b-обмен") {
		t.Error("b2b–обмен не нашло b2b-обмен")
	}
	if !matches([]string{"z–отчет"}, "не формируется z-отчет") {
		t.Error("z–отчет не нашло z-отчет")
	}
}

func TestSolidSpellingNeedsOwnWord(t *testing.T) {
	if matches([]string{"wi-fi"}, "пропал wifi") {
		t.Error("wi-fi не должно находить слитное wifi")
	}
	if !matches([]string{"wi-fi", "wifi"}, "пропал wifi") {
		t.Error("wifi должно находиться своим словом")
	}
}

func TestExcludeCaseInsensitive(t *testing.T) {
	cfg := configWith([]string{"wi-fi"}, []string{"Отчет"})
	if got := cfg.Classify("wi-fi не работает"); got != "Тест" {
		t.Errorf("Classify = %q", got)
	}
	if got := cfg.Classify("wi-fi в отчете"); got != Unclassified {
		t.Errorf("Classify = %q, ожидалось %q", got, Unclassified)
	}
}

func TestMatcherExcludes(t *testing.T) {
	cfg := &Config{
		Version: 2,
		Categories: []Rule{{
			Name:    "Связь",
			Include: []string{"нет связи"},
			Exclude: []string{"зонд"},
		}},
	}
	matcher := cfg.Matcher()
	if !matcher.Excludes("нет связи с зондом", "Связь") {
		t.Error("исключение «зонд» должно срабатывать")
	}
	if matcher.Excludes("нет связи", "Связь") {
		t.Error("без исключения Excludes должен возвращать false")
	}
	if matcher.Excludes("нет связи с зондом", "Другая") {
		t.Error("для неизвестной категории Excludes должен возвращать false")
	}
}

func TestNormalize(t *testing.T) {
	if got := Normalize("  Wi-Fi   Не\u00a0Работает  "); got != "wi fi не работает" {
		t.Errorf("Normalize = %q", got)
	}
	if got := Normalize("A–B—C‑D"); got != "a b c d" {
		t.Errorf("Normalize = %q", got)
	}
}

func TestWeightsAndPriority(t *testing.T) {
	cfg := &Config{
		Version: 2,
		Categories: []Rule{
			{Name: "Слабый", Include: []string{"wi fi"}, Weight: 1, Priority: 0},
			{Name: "Сильный", Include: []string{"wi fi", "роутер"}, Weight: 1, Priority: 5},
		},
	}
	if got := cfg.Classify("wi-fi роутер не работает"); got != "Сильный" {
		t.Errorf("Classify = %q, ожидалось «Сильный»", got)
	}
	if got := cfg.Classify("wi-fi не работает"); got != "Слабый" {
		t.Errorf("Classify = %q, ожидалось «Слабый»", got)
	}
}

func TestNormalizedDuplicatesCountedOnce(t *testing.T) {
	cfg := &Config{
		Version: 2,
		Categories: []Rule{
			{Name: "Дубли", Include: []string{"z-отчет", "z отчет"}, Weight: 1},
			{Name: "Соперник", Include: []string{"касс", "ошибка"}, Weight: 1, Priority: 9},
		},
	}
	if got := cfg.Classify("z-отчет и ошибка кассы"); got != "Соперник" {
		t.Errorf("Classify = %q, ожидалось «Соперник»", got)
	}
	if got := cfg.Classify("не сформирован z-отчет"); got != "Дубли" {
		t.Errorf("Classify = %q, ожидалось «Дубли»", got)
	}
}

func TestParseTOMLDefaults(t *testing.T) {
	text := `
version = 2

[[category]]
name = "Первая"
include = ["а"]

[[category]]
name = "Вторая"
include = ["б", "б"]
exclude = ["в"]
weight = 0
priority = 3
duration = "игнорируется"
`
	cfg, err := ParseTOML(text)
	if err != nil {
		t.Fatalf("ParseTOML: %v", err)
	}
	if cfg.Version != 2 || len(cfg.Categories) != 2 {
		t.Fatalf("конфиг: %+v", cfg)
	}
	first := cfg.Categories[0]
	if first.Weight != 1.0 || first.Priority != 0 || first.Exclude == nil {
		t.Errorf("значения по умолчанию не применены: %+v", first)
	}
	if cfg.Categories[1].Weight != 0 || cfg.Categories[1].Priority != 3 {
		t.Errorf("явные значения потеряны: %+v", cfg.Categories[1])
	}
	if cfg.Classify("А") != "Первая" {
		t.Errorf("верхний регистр текста не распознан")
	}
	// weight=0: категория не набирает очков
	if cfg.Classify("б") != Unclassified {
		t.Errorf("weight=0 не должен классифицировать")
	}
}

func TestParseTOMLAliasVersionDefault(t *testing.T) {
	text := `
[[categories]]
name = "Одна"
include = ["слово"]
`
	cfg, err := ParseTOML(text)
	if err != nil {
		t.Fatalf("ParseTOML: %v", err)
	}
	if cfg.Version != 1 || len(cfg.Categories) != 1 {
		t.Fatalf("конфиг: %+v", cfg)
	}
}

func TestParseTOMLValidation(t *testing.T) {
	if _, err := ParseTOML(""); err == nil || !strings.Contains(err.Error(), "список категорий пуст") {
		t.Errorf("пустой конфиг: %v", err)
	}
	dup := `
[[category]]
name = "А"
[[category]]
name = "А"
`
	if _, err := ParseTOML(dup); err == nil || !strings.Contains(err.Error(), "дублирующееся имя категории") {
		t.Errorf("дубликат имени: %v", err)
	}
	if _, err := ParseTOML("[[category]\nname="); err == nil {
		t.Error("битый TOML должен возвращать ошибку")
	}
}

func TestJSONDefaults(t *testing.T) {
	var cfg Config
	input := `{"categories":[{"name":"А","include":["слово"]}]}`
	if err := json.Unmarshal([]byte(input), &cfg); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if cfg.Version != 1 || len(cfg.Categories) != 1 {
		t.Fatalf("конфиг: %+v", cfg)
	}
	rule := cfg.Categories[0]
	if rule.Weight != 1.0 || rule.Priority != 0 || rule.Exclude == nil || rule.Include == nil {
		t.Errorf("значения по умолчанию JSON: %+v", rule)
	}
}
