package route

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/metatube-community/metatube-sdk-go/engine"
	"github.com/metatube-community/metatube-sdk-go/engine/providerid"
	"github.com/metatube-community/metatube-sdk-go/model"
)

type infoType uint8

const (
	actorInfoType infoType = iota
	movieInfoType
)

type infoUri struct {
	Provider string `uri:"provider" binding:"required"`
	ID       string `uri:"id" binding:"required"`
}

func (uri *infoUri) AsProviderID() providerid.ProviderID {
	return providerid.ProviderID{Provider: uri.Provider, ID: uri.ID}
}

type infoQuery struct {
	Lazy                     bool  `form:"lazy"`
	IsActorNameNormalization *bool `form:"is_actor_name_normalization"`
}

func getInfo(app *engine.Engine, typ infoType) gin.HandlerFunc {
	return func(c *gin.Context) {
		uri := &infoUri{}
		if err := c.ShouldBindUri(uri); err != nil {
			abortWithStatusMessage(c, http.StatusBadRequest, err)
			return
		}
		query := &infoQuery{
			Lazy: true, // enable lazy by default.
		}
		if err := c.ShouldBindQuery(query); err != nil {
			abortWithStatusMessage(c, http.StatusBadRequest, err)
			return
		}

		var (
			info any
			err  error
		)
		switch typ {
		case actorInfoType:
			info, err = app.GetActorInfoByProviderID(uri.AsProviderID(), query.Lazy)
		case movieInfoType:
			info, err = app.GetMovieInfoByProviderID(uri.AsProviderID(), query.Lazy)
		default:
			panic("invalid info/metadata type")
		}
		if err != nil {
			abortWithError(c, err)
			return
		}

		// Per-request actor name normalization for actor info.
		if typ == actorInfoType &&
			shouldNormalizeActorNames(app, query.IsActorNameNormalization) {
			if actorInfo, ok := info.(*model.ActorInfo); ok {
				app.NormalizeActorInfo(actorInfo)
			}
		}

		c.JSON(http.StatusOK, &responseMessage{Data: info})
	}
}
