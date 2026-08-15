package route

import (
	"net/http"
	pkgurl "net/url"

	"github.com/gin-gonic/gin"

	"github.com/metatube-community/metatube-sdk-go/engine"
	"github.com/metatube-community/metatube-sdk-go/errors"
	"github.com/metatube-community/metatube-sdk-go/model"
)

type searchType uint8

const (
	actorSearchType searchType = iota
	movieSearchType
)

type searchQuery struct {
	Q                        string `form:"q" binding:"required"`
	Provider                 string `form:"provider"`
	Fallback                 bool   `form:"fallback"`
	IsActorNameNormalization *bool  `form:"is_actor_name_normalization"`
}

// shouldNormalizeActorNames resolves the per-request actor name
// normalization decision: an explicit is_actor_name_normalization query
// parameter overrides the engine-wide flag; when the parameter is
// absent, the engine-wide flag (-actor-name-normalization) applies.
func shouldNormalizeActorNames(app *engine.Engine, override *bool) bool {
	if override != nil {
		return *override
	}
	return app.IsActorNameNormalizationEnabled()
}

func getSearch(app *engine.Engine, typ searchType) gin.HandlerFunc {
	return func(c *gin.Context) {
		query := &searchQuery{
			Fallback: true, // enable fallback by default.
		}
		if err := c.ShouldBindQuery(query); err != nil {
			abortWithStatusMessage(c, http.StatusBadRequest, err)
			return
		}

		isValidURL := true
		if _, err := pkgurl.ParseRequestURI(query.Q); err != nil {
			isValidURL = false
		}

		// if provider is not specified, search with all providers.
		searchAll := query.Provider == ""

		var (
			results any
			err     error
		)
		switch typ {
		case actorSearchType:
			if isValidURL {
				results, err = app.GetActorInfoByURL(query.Q, true /* always lazy */)
			} else if searchAll {
				results, err = app.SearchActorAll(query.Q, query.Fallback)
			} else {
				results, err = app.SearchActor(query.Q, query.Provider, query.Fallback)
			}
		case movieSearchType:
			if isValidURL {
				results, err = app.GetMovieInfoByURL(query.Q, true /* always lazy */)
			} else if searchAll {
				results, err = app.SearchMovieAll(query.Q, query.Fallback)
			} else {
				results, err = app.SearchMovie(query.Q, query.Provider, query.Fallback)
			}
		default:
			panic("invalid search type")
		}
		if err != nil {
			abortWithError(c, err)
			return
		}

		// length is at least 1.
		resultsLength := 1

		// convert to search results.
		switch v := results.(type) {
		case *model.ActorInfo:
			results = []*model.ActorSearchResult{v.ToSearchResult()}
		case *model.MovieInfo:
			results = []*model.MovieSearchResult{v.ToSearchResult()}
		case []*model.ActorSearchResult:
			resultsLength = len(v)
		case []*model.MovieSearchResult:
			resultsLength = len(v)
		default:
			panic("unexpected search results type")
		}
		if resultsLength == 0 {
			abortWithError(c, errors.FromCode(http.StatusNotFound))
			return
		}

		// Per-request actor name normalization for actor searches.
		if typ == actorSearchType &&
			shouldNormalizeActorNames(app, query.IsActorNameNormalization) {
			for _, result := range results.([]*model.ActorSearchResult) {
				app.NormalizeActorSearchResult(result)
			}
		}

		c.JSON(http.StatusOK, &responseMessage{Data: results})
	}
}
