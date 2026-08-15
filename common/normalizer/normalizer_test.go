package normalizer

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeName(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"keep normal name", "深田えいみ", "深田えいみ"},
		{"keep latin name", "Eimi Fukada", "Eimi Fukada"},
		{"trim boundary spaces", "  深田えいみ ", "深田えいみ"},
		{"ideographic space becomes ascii space", "深田　えいみ", "深田 えいみ"},
		{"collapse consecutive spaces", "深田  \t えいみ", "深田 えいみ"},
		{"strip boundary symbols", "★深田えいみ★", "深田えいみ"},
		{"strip boundary symbol and spaces", "♥ Eimi Fukada ♪", "Eimi Fukada"},
		{"strip decorative punctuation", "※†深田えいみ‡", "深田えいみ"},
		{"halfwidth katakana to fullwidth", "ﾌｶﾀﾞｴｲﾐｨ", "フカダエイミィ"},
		{"fullwidth latin to halfwidth", "Ｅｉｍｉ　Ｆｕｋａｄａ", "Eimi Fukada"},
		{"keep inner symbols", "A・B", "A・B"},
		{"empty string", "", ""},
		{"whitespace only", " 　\t\n", ""},
		{"symbols only", "★☆♡", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, NormalizeName(tt.in))
		})
	}
}

func TestContainsJapanese(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"kanji name", "深田えいみ", true},
		{"hiragana only", "ふかだえいみ", true},
		{"katakana only", "フカダエイミ", true},
		{"halfwidth katakana", "ﾌｶﾀ", true},
		{"mixed with latin", "Eimi 深田", true},
		{"latin only", "Eimi Fukada", false},
		{"fullwidth latin only", "Ｅｉｍｉ", false},
		{"symbols only", "★♡", false},
		{"empty string", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ContainsJapanese(tt.in))
		})
	}
}
