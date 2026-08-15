package engine

import (
	"testing"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/metatube-community/metatube-sdk-go/model"
	mt "github.com/metatube-community/metatube-sdk-go/provider"
)

type fakeNameResolver struct {
	names map[string]string
}

func (f *fakeNameResolver) ResolveCanonicalName(name string) (string, bool) {
	if canonical, ok := f.names[name]; ok {
		return canonical, true
	}
	return "", false
}

func TestNormalizeActorNameWith(t *testing.T) {
	resolver := &fakeNameResolver{names: map[string]string{
		"深田えいみ": "深田えいみ",
		"美竹すず":  "美竹すず",
	}}

	tests := []struct {
		name        string
		resolvers   []*fakeNameResolver
		in          string
		aliases     []string
		wantName    string
		wantAliases []string
	}{
		{
			name:        "rule 1: canonical resolver hit on name",
			resolvers:   []*fakeNameResolver{resolver},
			in:          "深田えいみ",
			aliases:     []string{"ふかだえいみ"},
			wantName:    "深田えいみ",
			wantAliases: []string{"ふかだえいみ"},
		},
		{
			name:        "rule 1: canonical resolver hit on alias promotes alias",
			resolvers:   []*fakeNameResolver{resolver},
			in:          "Eimi Fukada",
			aliases:     []string{"深田えいみ"},
			wantName:    "深田えいみ",
			wantAliases: []string{"Eimi Fukada"},
		},
		{
			name:        "rule 1: candidates are format-normalized before resolving",
			resolvers:   []*fakeNameResolver{resolver},
			in:          "★ Ｅｉｍｉ Ｆｕｋａｄａ ★",
			aliases:     []string{" 深田えいみ "},
			wantName:    "深田えいみ",
			wantAliases: []string{"Eimi Fukada"},
		},
		{
			name:      "rule 2: japanese alias preferred over latin-only name",
			resolvers: nil,
			in:        "Eimi Fukada",
			aliases:   []string{"Fukada Eimi", "深田えいみ"},
			wantName:  "深田えいみ",
			wantAliases: []string{
				"Eimi Fukada",
				"Fukada Eimi",
			},
		},
		{
			name:        "rule 2: japanese name is never demoted to alias",
			resolvers:   nil,
			in:          "深田えいみ",
			aliases:     []string{"Fukada Eimi"},
			wantName:    "深田えいみ",
			wantAliases: []string{"Fukada Eimi"},
		},
		{
			name:        "rule 3: latin-only name kept when nothing better",
			resolvers:   nil,
			in:          "Eimi Fukada",
			aliases:     []string{"Fukada Eimi"},
			wantName:    "Eimi Fukada",
			wantAliases: []string{"Fukada Eimi"},
		},
		{
			name:        "format-only normalization without resolvers",
			resolvers:   nil,
			in:          " ★ 深田　えいみ★ ",
			aliases:     []string{"深田えいみ "},
			wantName:    "深田 えいみ",
			wantAliases: []string{"深田えいみ"},
		},
		{
			name:        "duplicate candidates are deduplicated",
			resolvers:   nil,
			in:          "Eimi  Fukada",
			aliases:     []string{"Eimi Fukada", "Ｅｉｍｉ　Ｆｕｋａｄａ"},
			wantName:    "Eimi Fukada",
			wantAliases: []string{},
		},
		{
			name:        "empty name promotes first valid alias",
			resolvers:   []*fakeNameResolver{resolver},
			in:          "  ",
			aliases:     []string{"深田えいみ"},
			wantName:    "深田えいみ",
			wantAliases: []string{},
		},
		{
			name:        "no candidates at all",
			resolvers:   nil,
			in:          " ",
			aliases:     nil,
			wantName:    "",
			wantAliases: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolvers := make([]mt.CanonicalNameResolver, 0, len(tt.resolvers))
			for _, r := range tt.resolvers {
				resolvers = append(resolvers, r)
			}
			name, aliases := normalizeActorNameWith(resolvers, tt.in, tt.aliases)
			assert.Equal(t, tt.wantName, name)
			assert.Equal(t, tt.wantAliases, aliases)
		})
	}
}

func TestNormalizeActorInfoDisabledByDefault(t *testing.T) {
	e := &Engine{} // normalization disabled
	info := &model.ActorInfo{Name: "★Ｅｉｍｉ Ｆｕｋａｄａ★", Aliases: pq.StringArray{"深田えいみ"}}
	e.normalizeActorInfo(info)
	// untouched when disabled.
	assert.Equal(t, "★Ｅｉｍｉ Ｆｕｋａｄａ★", info.Name)
	assert.Equal(t, pq.StringArray{"深田えいみ"}, info.Aliases)
}

func TestNormalizeActorInfoNilSafe(t *testing.T) {
	e := &Engine{normalizeActorName: true}
	require.NotPanics(t, func() { e.normalizeActorInfo(nil) })
	require.NotPanics(t, func() { e.normalizeActorSearchResult(nil) })
}
