package ticketclassifier

import (
	"strings"
	"testing"
)

func TestEmbeddedDefaultsAreValid(t *testing.T) {
	cfg := DefaultConfig()
	if len(cfg.Categories) < 20 {
		t.Fatalf("ожидалось не меньше 20 категорий, получено %d", len(cfg.Categories))
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("встроенный конфиг не проходит валидацию: %v", err)
	}
}

func TestEmbeddedDefaultsContainTunedKeywords(t *testing.T) {
	cfg := DefaultConfig()
	expected := []struct {
		category string
		words    []string
	}{
		{"Петроникс - Сменный отчет", []string{"сформировано", "переданного", "открытие", "закрытие"}},
		{"Метрологическое оборудование", []string{"зачистка", "система измерен", "зонд"}},
		{"ТО компьютерного оборудования", []string{"компьютерного оборудования", "замена монитор", "ггс", "громкоговорящ"}},
		{"Ошибки КАСУ - ТРК", []string{"доза"}},
		{"Связь", []string{"нет связи", "device down", "вай фай"}},
		{"Медиаконтент", []string{"реклама", "повар"}},
		{"Нефтебазы", []string{"ттн", "переадресац"}},
		{"ВТ", []string{"почты", "инцидент иб", "учет рабочего", "компьютер", "табель", "портал"}},
		{"Ошибки КАСУ — ПО", []string{"мониторинг событий", "устаревшая версия"}},
		{"Ошибки КАСУ — ПОС", []string{"не пробивается", "хот дог"}},
		{"НСИ", []string{"нси", "справочник"}},
		{"ЭЦП", []string{"эцп", "укэп", "сертификат"}},
		{"Блокировки и лимиты НП", []string{"лимит", "заблокирован", "нет отпуска"}},
		{"АСУТП и КИПиА", []string{"асутп", "кипиа"}},
		{"КЭДО / ЭДО", []string{"кэдо", "сэд"}},
	}

	for _, want := range expected {
		var found *int
		for i := range cfg.Categories {
			if cfg.Categories[i].Name == want.category {
				found = &i
				break
			}
		}
		if found == nil {
			t.Fatalf("категория «%s» отсутствует в стандарте", want.category)
		}
		rule := cfg.Categories[*found]
		for _, word := range want.words {
			has := false
			for _, include := range rule.Include {
				if include == word {
					has = true
					break
				}
			}
			if !has {
				t.Errorf("в категории «%s» нет слова «%s»", want.category, word)
			}
		}
	}
}

func TestNeftebazyPriorityIsZero(t *testing.T) {
	cfg := DefaultConfig()
	for _, rule := range cfg.Categories {
		if rule.Name == "Нефтебазы" {
			if rule.Priority != 0 {
				t.Fatalf("приоритет «Нефтебазы» должен быть 0, получен %d", rule.Priority)
			}
			return
		}
	}
	t.Fatal("категория «Нефтебазы» отсутствует")
}

func TestConfigPathPointsToCategoriesToml(t *testing.T) {
	path := DefaultConfigPath()
	if !strings.HasSuffix(path, "categories.toml") {
		t.Fatalf("неожиданное имя файла конфига: %s", path)
	}
}
