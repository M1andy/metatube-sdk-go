package gfriends

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/metatube-community/metatube-sdk-go/collection/maps"
	"github.com/metatube-community/metatube-sdk-go/provider/internal/testkit"
)

func TestGfriends_GetActorInfoByID(t *testing.T) {
	testkit.Test(t, New, []string{
		"小澤マリア",
		"小松凛花",
		"谷あづさ",
		"若宮はずき",
	})
}

func TestGfriends_GetActorInfoByURL(t *testing.T) {
	testkit.Test(t, New, []string{
		"https://github.com/gfriends/gfriends?gfriends-id=%E5%B0%8F%E6%9D%BE%E5%87%9B%E8%8A%B1",
		"https://github.com/gfriends/gfriends?gfriends-id=%E8%B0%B7%E3%81%82%E3%81%A5%E3%81%95",
	})
}

func TestGfriends_SearchActor(t *testing.T) {
	testkit.Test(t, New, []string{
		"美竹すず",
	})
}

func TestFileTreeLookupName(t *testing.T) {
	ft := newFileTree(0)
	for _, decade := range []string{"2000", "2010"} {
		am := maps.NewOrderedMap[string, string]()
		switch decade {
		case "2000":
			am.Set("小澤マリア.jpg", "2000/小澤マリア.jpg")
			am.Set("深田えいみ.png", "2000/深田えいみ.png")
		case "2010":
			am.Set("美竹すず.jpg", "2010/美竹すず.jpg")
			am.Set("Eimi Fukada.webp", "2010/Eimi Fukada.webp")
		}
		ft.Content.Set(decade, am)
	}

	tests := []struct {
		name string
		in   string
		want string
		ok   bool
	}{
		{"exact match", "小澤マリア", "小澤マリア", true},
		{"extension stripped", "Eimi Fukada", "Eimi Fukada", true},
		{"normalized input matches raw key", " 深田えいみ ", "深田えいみ", true},
		{"fullwidth latin input matches key", "Ｅｉｍｉ Ｆｕｋａｄａ", "Eimi Fukada", true},
		{"unknown name", "存在しない名前", "", false},
		{"partial name is not a match", "深田", "", false},
		{"empty name", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ft.lookupName(tt.in)
			require.Equal(t, tt.ok, ok)
			require.Equal(t, tt.want, got)
		})
	}
}
