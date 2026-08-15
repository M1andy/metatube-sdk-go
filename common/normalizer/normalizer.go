// Package normalizer provides deterministic format normalization
// for actor/actress stage names collected from various providers.
package normalizer

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// boundaryPunctuations are punctuation marks that may decorate name
// boundaries but carry no identity information.
var boundaryPunctuations = map[rune]struct{}{
	'※': {}, '†': {}, '‡': {},
}

// isDecoration reports whether r is a boundary decoration rune
// (whitespace, symbol/emoji or decorative punctuation) that should
// be stripped from the start/end of a stage name.
func isDecoration(r rune) bool {
	if unicode.IsSpace(r) || unicode.Is(unicode.So, r) { // symbols & emoji (★♡♪...)
		return true
	}
	_, ok := boundaryPunctuations[r]
	return ok
}

// NormalizeName applies deterministic format normalization to a stage
// name: NFKC compatibility mapping (full-width/half-width variants and
// ideographic spaces), boundary whitespace/decoration stripping and
// internal whitespace collapsing. It never removes or reorders any
// other name characters.
func NormalizeName(s string) string {
	s = norm.NFKC.String(s)
	s = strings.Join(strings.Fields(s), " ") // collapse & trim whitespace
	return strings.TrimFunc(s, isDecoration)
}

// ContainsJapanese reports whether s contains any Japanese-script rune
// (hiragana, katakana or CJK ideographs/kanji).
func ContainsJapanese(s string) bool {
	for _, r := range s {
		switch {
		case unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han):
			return true
		case r >= 'ｦ' && r <= 'ﾟ': // halfwidth katakana block
			return true
		}
	}
	return false
}
