package gfriends

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"slices"
	"time"

	"golang.org/x/text/language"

	"github.com/metatube-community/metatube-sdk-go/collection/maps"
	"github.com/metatube-community/metatube-sdk-go/common/fetch"
	"github.com/metatube-community/metatube-sdk-go/common/fingerprint"
	"github.com/metatube-community/metatube-sdk-go/common/normalizer"
	"github.com/metatube-community/metatube-sdk-go/common/singledo"
	"github.com/metatube-community/metatube-sdk-go/model"
	"github.com/metatube-community/metatube-sdk-go/provider"
	"github.com/metatube-community/metatube-sdk-go/provider/internal/scraper"
)

var (
	_ provider.ActorProvider         = (*Gfriends)(nil)
	_ provider.ActorSearcher         = (*Gfriends)(nil)
	_ provider.CanonicalNameResolver = (*Gfriends)(nil)
)

const (
	Name     = "Gfriends"
	Priority = 1000 - 1
)

const gFriendsID = "gfriends-id"

const (
	baseURL    = "https://github.com/gfriends/gfriends"
	contentURL = "https://raw.githubusercontent.com/gfriends/gfriends/master/Content/%s/%s"
	jsonURL    = "https://raw.githubusercontent.com/gfriends/gfriends/master/Filetree.json"
)

type Gfriends struct {
	*scraper.Scraper
	tree *fileTree
}

func New() *Gfriends {
	return &Gfriends{
		tree: newFileTree(2 * time.Hour),
		Scraper: scraper.NewDefaultScraper(
			Name, baseURL, Priority, language.Japanese,
			scraper.WithDisableCookies(),
		),
	}
}

func (gf *Gfriends) SetFetchFingerprinter(fp fingerprint.Fingerprinter) {
	gf.tree.fetcher.SetFetchFingerprinter(fp)
}

func (gf *Gfriends) GetActorInfoByID(id string) (*model.ActorInfo, error) {
	images, err := gf.tree.query(id)
	if len(images) == 0 {
		if err != nil {
			return nil, err
		}
		return nil, provider.ErrInfoNotFound
	}
	return &model.ActorInfo{
		ID:       id,
		Name:     id,
		Provider: gf.Name(),
		Homepage: gf.formatURL(id),
		Aliases:  []string{},
		Images:   images,
	}, nil
}

func (gf *Gfriends) formatURL(id string) string {
	u, _ := url.Parse(baseURL)
	q := u.Query()
	q.Set(gFriendsID, id)
	u.RawQuery = q.Encode()
	return u.String()
}

func (gf *Gfriends) ParseActorIDFromURL(rawURL string) (string, error) {
	homepage, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	return homepage.Query().Get(gFriendsID), nil
}

func (gf *Gfriends) GetActorInfoByURL(u string) (*model.ActorInfo, error) {
	id, err := gf.ParseActorIDFromURL(u)
	if err != nil {
		return nil, err
	}
	return gf.GetActorInfoByID(id)
}

func (gf *Gfriends) SearchActor(keyword string) (results []*model.ActorSearchResult, err error) {
	var info *model.ActorInfo
	if info, err = gf.GetActorInfoByID(keyword); err == nil && info.IsValid() {
		results = []*model.ActorSearchResult{info.ToSearchResult()}
	}
	return
}

// ResolveCanonicalName implements provider.CanonicalNameResolver.
// The gfriends database is keyed by canonical Japanese stage names,
// so an exact match is by definition the canonical form of the name.
func (gf *Gfriends) ResolveCanonicalName(name string) (string, bool) {
	_ = gf.tree.load()
	return gf.tree.lookupName(name)
}

type fileTree struct {
	single  *singledo.Single
	fetcher *fetch.Fetcher

	// `Content`
	Content *maps.OrderedMap[string, *maps.OrderedMap[string, string]] `json:"Content"`

	// `Information`
	//Information struct {
	//	TotalNum  int     `json:"TotalNum"`
	//	TotalSize int     `json:"TotalSize"`
	//	Timestamp float64 `json:"Timestamp"`
	//} `json:"Information"`
}

func newFileTree(wait time.Duration) *fileTree {
	return &fileTree{
		single:  singledo.NewSingle(wait),
		fetcher: fetch.Default(nil),
		Content: maps.NewOrderedMap[string, *maps.OrderedMap[string, string]](),
	}
}

func (ft *fileTree) load() error {
	_, err, _ := ft.single.Do(func() (any, error) {
		return nil, ft.update()
	})
	return err
}

func (ft *fileTree) query(s string) (images []string, err error) {
	err = ft.load()
	// query
	for co, am := range ft.Content.Iterator() {
		for n, p := range am.Iterator() {
			if n[:len(n)-len(path.Ext(n))] == s /* exact match */ {
				if u, e := url.Parse(fmt.Sprintf(contentURL, co, p)); e == nil {
					images = append(images, u.String())
				}
			}
		}
	}
	slices.Reverse(images) // descending
	return
}

// lookupName reports the canonical stage name that s exactly matches
// (after format normalization), if any. It never triggers a filetree
// update, so it is safe to use on a manually populated fileTree.
func (ft *fileTree) lookupName(s string) (string, bool) {
	s = normalizer.NormalizeName(s)
	if s == "" {
		return "", false
	}
	for _, am := range ft.Content.Iterator() {
		for n := range am.Iterator() {
			key := n[:len(n)-len(path.Ext(n))]
			if key == s || normalizer.NormalizeName(key) == s {
				return key, true
			}
		}
	}
	return "", false
}

func (ft *fileTree) update() error {
	resp, err := ft.fetcher.Fetch(jsonURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(ft)
}

func init() {
	provider.Register(Name, New)
}
