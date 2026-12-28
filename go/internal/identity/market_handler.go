package identity

import (
	"campushub/internal/market"
	"campushub/internal/order"
	"github.com/gin-gonic/gin"
	"strconv"
)

func (s *Service) marketRoutes(api *gin.RouterGroup, student, moderator func(endpoint) gin.HandlerFunc) {
	list := func(admin bool) endpoint {
		return func(c *gin.Context, p Principal) {
			var f market.Filter
			if c.ShouldBindQuery(&f) != nil {
				respond(c, 0, nil, errInput)
				return
			}
			rows, err := s.market.List(c.Request.Context(), market.Actor{School: p.School, ID: p.ID}, f, admin)
			respond(c, 200, gin.H{"items": rows}, err)
		}
	}
	api.GET("/posts", student(list(false)))
	api.GET("/admin/posts", moderator(list(true)))
	api.POST("/posts", student(func(c *gin.Context, p Principal) {
		var in market.Draft
		if !readJSON(c, &in) {
			return
		}
		out, err := s.market.Publish(c.Request.Context(), market.Actor{School: p.School, ID: p.ID}, c.GetHeader("Idempotency-Key"), in)
		respond(c, 201, out, err)
	}))
	api.POST("/posts/:id/hide", student(func(c *gin.Context, p Principal) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			respond(c, 0, nil, errInput)
			return
		}
		var in struct {
			Version int `json:"version"`
		}
		if !readJSON(c, &in) {
			return
		}
		out, err := s.market.Hide(c.Request.Context(), market.Actor{School: p.School, ID: p.ID}, c.GetHeader("Idempotency-Key"), market.Removal{ID: id, Version: in.Version})
		respond(c, 200, out, err)
	}))
	api.POST("/admin/posts", moderator(func(c *gin.Context, p Principal) {
		var in market.Removal
		if !readJSON(c, &in) {
			return
		}
		out, err := s.orders.ModeratePost(c.Request.Context(), order.Actor{School: p.School, ID: p.ID}, c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	}))
	api.POST("/sales", student(func(c *gin.Context, p Principal) {
		var in market.Purchase
		if !readJSON(c, &in) {
			return
		}
		out, err := s.orders.Purchase(c.Request.Context(), order.Actor{School: p.School, ID: p.ID}, c.GetHeader("Idempotency-Key"), in)
		if short, ok := err.(order.Shortfall); ok {
			c.JSON(422, gin.H{"code": short.Error(), "shortfallFen": short.Fen})
			return
		}
		respond(c, 201, out, err)
	}))
}
