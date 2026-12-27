package categories

import (
	"strings"
	"sync"
)

// Matcher — правила, подготовленные к сопоставлению: слова уже нормализованы.
type Matcher struct {
	rules       []compiledRule
	automaton   *wordAutomaton
	scratchPool sync.Pool
}

type compiledRule struct {
	name     string
	include  []string
	exclude  []string
	weight   float32
	priority uint32
}

// RuleMatch — сработавшее правило с набранным весом.
//
// Score используется гибридным классификатором, чтобы отличить уверенное
// совпадение от ничьей между несколькими категориями.
type RuleMatch struct {
	Category string
	Score    float32
	Priority uint32
}

// Matcher готовит правила к сопоставлению: нормализует слова и убирает
// дубликаты. Результат переиспользуется для всех строк файла.
func (c *Config) Matcher() *Matcher {
	rules := make([]compiledRule, len(c.Categories))
	for i, category := range c.Categories {
		rules[i] = compileRule(category)
	}
	return &Matcher{
		rules:     rules,
		automaton: newWordAutomaton(rules),
	}
}

func compileRule(rule Rule) compiledRule {
	return compiledRule{
		name:     rule.Name,
		include:  compileWords(rule.Include),
		exclude:  compileWords(rule.Exclude),
		weight:   rule.Weight,
		priority: rule.Priority,
	}
}

// Classify возвращает имя наиболее подходящей категории или Unclassified.
func (c *Config) Classify(text string) string {
	return c.Matcher().Classify(text)
}

// Classify возвращает имя наиболее подходящей категории или Unclassified.
//
// Категория подходит, если текст содержит хотя бы одно слово из include и
// ни одного из exclude. Побеждает категория с наибольшей суммой весов
// совпавших слов; при равенстве — с меньшим priority.
func (m *Matcher) Classify(text string) string {
	matches := m.Matches(text)
	if len(matches) == 0 {
		return Unclassified
	}
	best := matches[0]
	for _, match := range matches[1:] {
		if match.Score > best.Score ||
			(match.Score == best.Score && match.Priority < best.Priority) {
			best = match
		}
	}
	return best.Category
}

// Matches возвращает все сработавшие правила в порядке объявления.
//
// В отличие от Classify, метод не выбирает победителя: он нужен гибридному
// классификатору, чтобы увидеть ничьи и обратиться к модели.
func (m *Matcher) Matches(text string) []RuleMatch {
	normalized := Normalize(text)
	state := m.acquireState()
	defer m.scratchPool.Put(state)

	m.automaton.scan(normalized, state)
	matches := make([]RuleMatch, 0, 2)
	for index, rule := range m.rules {
		if state.excluded[index] || state.includeHits[index] == 0 {
			continue
		}
		var score float32
		for range state.includeHits[index] {
			score += rule.weight
		}
		if score <= 0 {
			continue
		}
		matches = append(matches, RuleMatch{
			Category: rule.name,
			Score:    score,
			Priority: rule.priority,
		})
	}
	return matches
}

func (m *Matcher) acquireState() *matchState {
	if cached := m.scratchPool.Get(); cached != nil {
		return cached.(*matchState)
	}
	return &matchState{}
}

// Excludes сообщает, сработало ли слово-исключение категории в тексте.
// Если категории нет в правилах, возвращает false.
func (m *Matcher) Excludes(text, category string) bool {
	normalized := Normalize(text)
	for _, rule := range m.rules {
		if rule.name == category {
			return containsAny(normalized, rule.exclude)
		}
	}
	return false
}

func containsAny(text string, words []string) bool {
	for _, word := range words {
		if word != "" && strings.Contains(text, word) {
			return true
		}
	}
	return false
}

// compileWords нормализует слова и убирает дубликаты.
//
// Дубликаты появляются после нормализации: z-отчет и z отчет дают одну и ту
// же строку. Без дедупликации такое слово учитывалось бы в счёте дважды.
func compileWords(words []string) []string {
	out := make([]string, 0, len(words))
	seen := make(map[string]struct{}, len(words))
	for _, word := range words {
		normalized := Normalize(word)
		if normalized == "" {
			continue
		}
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	return out
}
