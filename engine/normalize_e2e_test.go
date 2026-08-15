package engine

import (
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/text/language"

	"github.com/metatube-community/metatube-sdk-go/database"
	"github.com/metatube-community/metatube-sdk-go/engine/providerid"
	"github.com/metatube-community/metatube-sdk-go/model"
	"github.com/metatube-community/metatube-sdk-go/provider"
	"github.com/metatube-community/metatube-sdk-go/provider/gfriends"
)

const (
	fakeActorProviderName    = "fake-actor-provider"
	fakeResolverProviderName = "fake-resolver-provider"
	fakeCanonicalName        = "測試標準名X"
)

// fakeActorProvider serves a messy stage name for normalization tests.
type fakeActorProvider struct{}

func (f *fakeActorProvider) Name() string           { return fakeActorProviderName }
func (f *fakeActorProvider) Priority() float64      { return 1 }
func (f *fakeActorProvider) SetPriority(v float64)  {}
func (f *fakeActorProvider) Language() language.Tag { return language.English }
func (f *fakeActorProvider) URL() *url.URL {
	u, _ := url.Parse("https://example.com/actor")
	return u
}

func (f *fakeActorProvider) NormalizeActorID(id string) string          { return id }
func (f *fakeActorProvider) ParseActorIDFromURL(string) (string, error) { return "", nil }

func (f *fakeActorProvider) GetActorInfoByID(id string) (*model.ActorInfo, error) {
	return &model.ActorInfo{
		ID:       id,
		Name:     "★ Test Name One ★",
		Provider: f.Name(),
		Homepage: "https://example.com/actor/" + id,
		Aliases:  []string{" 測試標準名Ｘ " /* fullwidth X, NFKC-normalized to X */},
		Images:   []string{"https://example.com/image.jpg"},
	}, nil
}

func (f *fakeActorProvider) GetActorInfoByURL(u string) (*model.ActorInfo, error) {
	return f.GetActorInfoByID("url")
}

func (f *fakeActorProvider) SearchActor(keyword string) ([]*model.ActorSearchResult, error) {
	info, err := f.GetActorInfoByID(keyword)
	if err != nil {
		return nil, err
	}
	return []*model.ActorSearchResult{info.ToSearchResult()}, nil
}

// fakeResolverProvider is an actor provider that doubles as a
// canonical name database for fakeCanonicalName.
type fakeResolverProvider struct{ fakeActorProvider }

func (f *fakeResolverProvider) Name() string { return fakeResolverProviderName }

func (f *fakeResolverProvider) ResolveCanonicalName(name string) (string, bool) {
	if name == fakeCanonicalName {
		return name, true
	}
	return "", false
}

// mapConfig is a minimal provider.Config for tests.
type mapConfig map[string]string

func (m mapConfig) Has(key string) bool                           { _, ok := m[key]; return ok }
func (m mapConfig) GetString(key string) (string, error)          { return m[key], nil }
func (m mapConfig) GetBool(key string) (bool, error)              { return m[key] == "true", nil }
func (m mapConfig) GetInt64(key string) (int64, error)            { return 0, nil }
func (m mapConfig) GetFloat64(key string) (float64, error)        { return 0, nil }
func (m mapConfig) GetDuration(key string) (time.Duration, error) { return 0, nil }

func init() {
	provider.Register(fakeActorProviderName, func() *fakeActorProvider { return &fakeActorProvider{} })
	provider.Register(fakeResolverProviderName, func() *fakeResolverProvider { return &fakeResolverProvider{} })
}

func TestActorNameNormalizationEndToEnd(t *testing.T) {
	db, err := database.Open(&database.Config{
		DSN:                  "file::memory:?cache=shared",
		DisableAutomaticPing: true,
	})
	require.NoError(t, err)

	// disable the real gfriends provider (network-dependent) so that
	// fakeResolverProvider is the only canonical name resolver.
	e := New(db,
		WithActorNameNormalization(true),
		WithActorProviderConfig(gfriends.Name, mapConfig{"priority": "0"}),
	)
	require.NoError(t, e.DBAutoMigrate(true))
	assert.True(t, e.IsActorNameNormalizationEnabled())

	pid := providerid.ProviderID{Provider: fakeActorProviderName, ID: "123"}

	// provider fetch path (lazy=false forces scraping).
	info, err := e.GetActorInfoByProviderID(pid, false)
	require.NoError(t, err)
	assert.Equal(t, fakeCanonicalName, info.Name)
	assert.Equal(t, []string{"Test Name One"}, []string(info.Aliases))

	// lazy DB path: the original (unnormalized) data is persisted,
	// but reads are still normalized.
	info, err = e.GetActorInfoByProviderID(pid, true)
	require.NoError(t, err)
	assert.Equal(t, fakeCanonicalName, info.Name)
	assert.Equal(t, []string{"Test Name One"}, []string(info.Aliases))

	// search path.
	results, err := e.SearchActor("test name one", fakeActorProviderName, false)
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, fakeCanonicalName, results[0].Name)
	assert.Equal(t, []string{"Test Name One"}, []string(results[0].Aliases))
}

func TestActorNameNormalizationDisabledEndToEnd(t *testing.T) {
	db, err := database.Open(&database.Config{
		DSN:                  "file::memory:?cache=shared",
		DisableAutomaticPing: true,
	})
	require.NoError(t, err)

	e := New(db) // normalization off by default
	require.NoError(t, e.DBAutoMigrate(true))

	pid := providerid.ProviderID{Provider: fakeActorProviderName, ID: "456"}
	info, err := e.GetActorInfoByProviderID(pid, false)
	require.NoError(t, err)
	assert.Equal(t, "★ Test Name One ★", info.Name)
}

// Exported Normalize* methods back the per-request
// is_actor_name_normalization query parameter: they normalize
// regardless of the engine-wide flag, which stays off here.
func TestNormalizeExportedMethodsIgnoreEngineFlag(t *testing.T) {
	db, err := database.Open(&database.Config{
		DSN:                  "file::memory:?cache=shared",
		DisableAutomaticPing: true,
	})
	require.NoError(t, err)

	e := New(db,
		WithActorProviderConfig(gfriends.Name, mapConfig{"priority": "0"}),
	)
	require.NoError(t, e.DBAutoMigrate(true))
	assert.False(t, e.IsActorNameNormalizationEnabled())

	// engine returns raw (unnormalized) provider data with the flag off.
	pid := providerid.ProviderID{Provider: fakeActorProviderName, ID: "789"}
	info, err := e.GetActorInfoByProviderID(pid, false)
	require.NoError(t, err)
	assert.Equal(t, "★ Test Name One ★", info.Name)

	// exported info normalization applies despite the flag.
	e.NormalizeActorInfo(info)
	assert.Equal(t, fakeCanonicalName, info.Name)
	assert.Equal(t, []string{"Test Name One"}, []string(info.Aliases))

	// exported search-result normalization applies despite the flag.
	result := &model.ActorSearchResult{
		Name:    "★ Test Name One ★",
		Aliases: []string{" 測試標準名Ｘ "},
	}
	e.NormalizeActorSearchResult(result)
	assert.Equal(t, fakeCanonicalName, result.Name)
	assert.Equal(t, []string{"Test Name One"}, []string(result.Aliases))

	// idempotency: normalizing again changes nothing.
	e.NormalizeActorSearchResult(result)
	assert.Equal(t, fakeCanonicalName, result.Name)
	assert.Equal(t, []string{"Test Name One"}, []string(result.Aliases))

	// nil safety.
	require.NotPanics(t, func() { e.NormalizeActorInfo(nil) })
	require.NotPanics(t, func() { e.NormalizeActorSearchResult(nil) })
}
