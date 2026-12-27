package categories

// wordUse сообщает, в каком правиле встречается слово и как оно влияет на
// совпадение: include добавляет вес, exclude запрещает категорию.
type wordUse struct {
	ruleIndex int
	exclude   bool
}

type automatonNode struct {
	next   map[byte]int
	fail   int
	output int // ближайший suffix-узел с терминальным словом, -1 если его нет
	wordID int // идентификатор уникального слова или -1
	uses   []wordUse
}

// wordAutomaton — автомат Ахо-Корасик по нормализованным словам всех правил.
//
// Он позволяет за один проход по тексту найти все вхождения слов (с учётом
// перекрытий) вместо перебора каждого слова каждого правила через
// strings.Contains. Для больших выгрузок это ускоряет классификацию на
// порядок.
type wordAutomaton struct {
	nodes     []automatonNode
	wordCount int
	ruleCount int
}

func newWordAutomaton(rules []compiledRule) *wordAutomaton {
	automaton := &wordAutomaton{
		nodes:     []automatonNode{newAutomatonNode(-1)},
		ruleCount: len(rules),
	}
	for ruleIndex, rule := range rules {
		for _, word := range rule.include {
			automaton.addWord(word, wordUse{ruleIndex: ruleIndex})
		}
		for _, word := range rule.exclude {
			automaton.addWord(word, wordUse{ruleIndex: ruleIndex, exclude: true})
		}
	}
	automaton.buildFailureLinks()
	return automaton
}

func newAutomatonNode(wordID int) automatonNode {
	return automatonNode{
		fail:   0,
		output: -1,
		wordID: wordID,
	}
}

func (a *wordAutomaton) addWord(word string, use wordUse) {
	if word == "" {
		return
	}
	node := 0
	for i := 0; i < len(word); i++ {
		ch := word[i]
		if a.nodes[node].next == nil {
			a.nodes[node].next = make(map[byte]int, 4)
		}
		child, exists := a.nodes[node].next[ch]
		if !exists {
			child = len(a.nodes)
			a.nodes[node].next[ch] = child
			a.nodes = append(a.nodes, newAutomatonNode(-1))
		}
		node = child
	}
	if a.nodes[node].wordID == -1 {
		a.nodes[node].wordID = a.wordCount
		a.wordCount++
	}
	a.nodes[node].uses = append(a.nodes[node].uses, use)
}

func (a *wordAutomaton) buildFailureLinks() {
	queue := make([]int, 0, len(a.nodes))
	for _, child := range a.nodes[0].next {
		a.nodes[child].fail = 0
		a.nodes[child].output = -1
		queue = append(queue, child)
	}

	for head := 0; head < len(queue); head++ {
		nodeIndex := queue[head]
		node := &a.nodes[nodeIndex]
		for ch, child := range node.next {
			a.nodes[child].fail = a.failureTarget(nodeIndex, ch)
			failure := a.nodes[child].fail
			if failure != 0 && a.nodes[failure].wordID >= 0 {
				a.nodes[child].output = failure
			} else if failure != 0 {
				a.nodes[child].output = a.nodes[failure].output
			} else {
				a.nodes[child].output = -1
			}
			queue = append(queue, child)
		}
	}
}

func (a *wordAutomaton) failureTarget(nodeIndex int, ch byte) int {
	failure := a.nodes[nodeIndex].fail
	for failure != 0 {
		if next, exists := a.nodes[failure].next[ch]; exists {
			return next
		}
		failure = a.nodes[failure].fail
	}
	if next, exists := a.nodes[0].next[ch]; exists {
		return next
	}
	return 0
}

// scan проходит по нормализованному тексту и заполняет состояние совпадений.
func (a *wordAutomaton) scan(text string, state *matchState) {
	state.reset(a.wordCount, a.ruleCount)
	node := 0
	for i := 0; i < len(text); i++ {
		ch := text[i]
		for node != 0 {
			if _, exists := a.nodes[node].next[ch]; exists {
				break
			}
			node = a.nodes[node].fail
		}
		if next, exists := a.nodes[node].next[ch]; exists {
			node = next
		} else {
			node = 0
		}

		for current := node; current != -1; current = a.nodes[current].output {
			wordID := a.nodes[current].wordID
			if wordID < 0 || state.seenWords[wordID] {
				continue
			}
			state.seenWords[wordID] = true
			for _, use := range a.nodes[current].uses {
				if use.exclude {
					state.excluded[use.ruleIndex] = true
				} else {
					state.includeHits[use.ruleIndex]++
				}
			}
		}
	}
}

// matchState — переиспользуемые буферы одного прохода по тексту.
type matchState struct {
	seenWords   []bool
	excluded    []bool
	includeHits []int
}

func (s *matchState) reset(wordCount, ruleCount int) {
	s.seenWords = resizeBool(s.seenWords, wordCount)
	s.excluded = resizeBool(s.excluded, ruleCount)
	s.includeHits = resizeInt(s.includeHits, ruleCount)
	clear(s.seenWords)
	clear(s.excluded)
	clear(s.includeHits)
}

func resizeBool(values []bool, size int) []bool {
	if cap(values) < size {
		return make([]bool, size)
	}
	return values[:size]
}

func resizeInt(values []int, size int) []int {
	if cap(values) < size {
		return make([]int, size)
	}
	return values[:size]
}
