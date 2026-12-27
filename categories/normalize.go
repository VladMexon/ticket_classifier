package categories

import (
	"strings"
	"unicode"
)

// Normalize приводит текст и слова правил к единому виду:
//   - нижний регистр (важно для Wi-Fi, VPN, ORA);
//   - все виды дефисов и тире → пробел;
//   - неразрывные и узкие пробелы, табы, переводы строк → обычный пробел;
//   - повторяющиеся пробелы схлопываются в один.
//
// Дефис приравнивается к пробелу, поэтому правило wi-fi находит и wi-fi, и
// wi–fi, и wi fi. Обратное неверно: правило wi fi не найдёт слитное wifi.
func Normalize(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	previousSpace := false

	for _, r := range strings.ToLower(text) {
		if isSpaceOrDash(r) {
			if previousSpace {
				continue
			}
			r = ' '
			previousSpace = true
		} else {
			previousSpace = false
		}
		out.WriteRune(r)
	}

	return strings.TrimSpace(out.String())
}

func isSpaceOrDash(r rune) bool {
	return unicode.IsSpace(r) || isDash(r)
}

func isDash(r rune) bool {
	switch r {
	case '-', '\u00AD', '\u2212', '\uFE58', '\uFE63', '\uFF0D':
		return true
	}
	return r >= '\u2010' && r <= '\u2015'
}
