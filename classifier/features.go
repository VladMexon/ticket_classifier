package classifier

import (
	"math"
	"strings"
	"unicode"

	"ticket_classifier/categories"
)

const (
	maxHashBits     = 20
	maxFeatureChars = 32
)

// vectorizerSpec фиксирует параметры превращения текста в признаки модели.
type vectorizerSpec struct {
	hashBits  uint8
	maxTokens int
	charMin   int
	charMax   int
}

func (s vectorizerSpec) dim() int {
	return 1 << s.hashBits
}

type feature struct {
	index uint32
	value float32
}

type rawFeature struct {
	index uint32
	count uint32
}

// featureExtractor — переиспользуемый буфер для извлечения признаков.
// Нулевые счётчики сбрасываются только для затронутых корзин, поэтому
// очистка не требует обходить весь хеш-массив.
type featureExtractor struct {
	spec    vectorizerSpec
	mask    uint32
	counts  []uint32
	touched []uint32
	runeBuf []rune
}

func newFeatureExtractor(spec vectorizerSpec) *featureExtractor {
	dim := spec.dim()
	return &featureExtractor{
		spec:    spec,
		mask:    uint32(dim - 1),
		counts:  make([]uint32, dim),
		touched: make([]uint32, 0, 256),
		runeBuf: make([]rune, 0, 48),
	}
}

func (e *featureExtractor) add(bucket uint32) {
	if e.counts[bucket] == 0 {
		e.touched = append(e.touched, bucket)
	}
	e.counts[bucket]++
}

// extract возвращает частоты хешированных признаков для текста.
func (e *featureExtractor) extract(text string, out []rawFeature) []rawFeature {
	out = out[:0]
	tokens := tokenizeText(text, e.spec.maxTokens)
	previous := ""
	for _, token := range tokens {
		e.add(hashWord(token) & e.mask)
		if previous != "" {
			e.add(hashBigram(previous, token) & e.mask)
		}
		if !isNumericToken(token) {
			e.addCharGrams(token)
		}
		previous = token
	}
	for _, bucket := range e.touched {
		out = append(out, rawFeature{index: bucket, count: e.counts[bucket]})
		e.counts[bucket] = 0
	}
	e.touched = e.touched[:0]
	return out
}

func (e *featureExtractor) addCharGrams(token string) {
	runeLen := 0
	for range token {
		runeLen++
	}
	if runeLen < 3 || runeLen > maxFeatureChars {
		return
	}

	e.runeBuf = e.runeBuf[:0]
	e.runeBuf = append(e.runeBuf, '^')
	for _, r := range token {
		e.runeBuf = append(e.runeBuf, r)
	}
	e.runeBuf = append(e.runeBuf, '$')

	for n := e.spec.charMin; n <= e.spec.charMax; n++ {
		if n > len(e.runeBuf) {
			continue
		}
		for start := 0; start+n <= len(e.runeBuf); start++ {
			e.add(hashRuneGram(e.runeBuf[start:start+n], n) & e.mask)
		}
	}
}

// tokenizeText приводит текст к потоку нормализованных токенов.
// Длинные числа заменяются на <num>, чтобы разные номера заявок
// не расползались по признакам.
func tokenizeText(text string, maxTokens int) []string {
	normalized := categories.Normalize(text)
	tokens := make([]string, 0, 16)
	if maxTokens <= 0 {
		return tokens
	}

	var builder strings.Builder
	runeCount := 0
	hasNonDigit := false
	flush := func() {
		if runeCount == 0 {
			return
		}
		token := builder.String()
		if !hasNonDigit && runeCount >= 4 {
			token = "<num>"
		}
		tokens = append(tokens, token)
		builder.Reset()
		runeCount = 0
		hasNonDigit = false
	}

	for _, r := range normalized {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if r == 'ё' {
				r = 'е'
			}
			builder.WriteRune(r)
			runeCount++
			if !unicode.IsDigit(r) {
				hasNonDigit = true
			}
			continue
		}
		flush()
		if len(tokens) >= maxTokens {
			break
		}
	}
	if len(tokens) < maxTokens {
		flush()
	}
	return tokens
}

func isNumericToken(token string) bool {
	if token == "<num>" {
		return true
	}
	if token == "" {
		return false
	}
	for _, r := range token {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// tfidfVector переводит сырые частоты в L2-нормированный TF-IDF.
// Признаки с нулевым IDF (не встречались в обучении) пропускаются.
func tfidfVector(raw []rawFeature, idf []float32, dst []feature) ([]feature, bool) {
	dst = dst[:0]
	var sumSquares float64
	for _, item := range raw {
		idfValue := idf[item.index]
		if idfValue <= 0 {
			continue
		}
		value := (1 + float32(math.Log(float64(item.count)))) * idfValue
		if value <= 0 {
			continue
		}
		sumSquares += float64(value) * float64(value)
		dst = append(dst, feature{index: item.index, value: value})
	}
	if len(dst) == 0 || sumSquares <= 0 {
		return dst[:0], false
	}
	scale := float32(1 / math.Sqrt(sumSquares))
	for i := range dst {
		dst[i].value *= scale
	}
	return dst, true
}

const (
	fnvOffset32 uint32 = 2166136261
	fnvPrime32  uint32 = 16777619
)

func fnvSeed(tag byte) uint32 {
	h := fnvOffset32 ^ uint32(tag)
	return h * fnvPrime32
}

func fnvAddString(h uint32, s string) uint32 {
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= fnvPrime32
	}
	return h
}

func hashWord(token string) uint32 {
	return fnvAddString(fnvSeed('w'), token)
}

func hashBigram(first, second string) uint32 {
	h := fnvAddString(fnvSeed('b'), first)
	h ^= 0x1f
	h *= fnvPrime32
	return fnvAddString(h, second)
}

func hashRuneGram(gram []rune, n int) uint32 {
	h := fnvSeed('c') ^ uint32(n)
	h *= fnvPrime32
	for _, r := range gram {
		h ^= uint32(r)
		h *= fnvPrime32
	}
	return h
}
