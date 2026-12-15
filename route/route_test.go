package route

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/metatube-community/metatube-sdk-go/database"
	"github.com/metatube-community/metatube-sdk-go/engine"
	"github.com/metatube-community/metatube-sdk-go/internal/envconfig"
	"github.com/metatube-community/metatube-sdk-go/model"
	"github.com/metatube-community/metatube-sdk-go/provider/gfriends"
	"github.com/metatube-community/metatube-sdk-go/provider/theporndb"
	"github.com/metatube-community/metatube-sdk-go/route/auth"
)

func TestHealth(t *testing.T) {
	router := New(engine.New(nil), auth.Token("secret"))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	assert.JSONEq(t, `{"data":{"status":"ok"}}`, w.Body.String())

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/actors/search?q=test", nil))
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestActorNormalizationOverride(t *testing.T) {
	db, err := database.Open(&database.Config{DSN: ":memory:", MaxOpenConns: 1})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&model.ActorInfo{}))
	actor := &model.ActorInfo{
		ID: "test", Provider: theporndb.ActorProviderName, Name: "★ Alice ★",
		Homepage: "https://theporndb.net/performers/test",
	}
	require.NoError(t, db.Create(actor).Error)
	cfg := envconfig.NewConfig()
	cfg.Set("priority", "0") // Keep name resolution offline.
	for _, enabled := range []bool{false, true} {
		app := engine.New(db,
			engine.WithActorNameNormalization(enabled),
			engine.WithActorProviderConfig(gfriends.Name, cfg),
		)
		router := New(app, nil)
		for _, path := range []string{
			"/v1/actors/" + actor.Provider + "/test?",
			"/v1/actors/search?q=" + url.QueryEscape(actor.Homepage) + "&",
			"/v1/actors/search?provider=" + actor.Provider + "&q=" + url.QueryEscape(actor.Name) + "&",
		} {
			for _, tc := range []struct {
				query string
				want  bool
			}{
				{"is_actor_name_normalization=false", false},
				{"is_actor_name_normalization=true", true},
				{"", enabled},
			} {
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path+tc.query, nil))
				require.Equal(t, http.StatusOK, w.Code)
				want := actor.Name
				if tc.want {
					want = "Alice"
				}
				assert.Contains(t, w.Body.String(), `"name":"`+want+`"`, path+tc.query)
			}
		}
	}
}
