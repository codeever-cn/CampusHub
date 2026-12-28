package identity

import (
	"strconv"

	"campushub/internal/promotion"
	"github.com/gin-gonic/gin"
)

func (s *Service) promotionRoutes(api *gin.RouterGroup, student, protected func(endpoint) gin.HandlerFunc) {
	svc := promotion.NewService(s.repo.db)
	actor := func(p Principal) promotion.Actor { return promotion.Actor{School: p.School, ID: p.ID} }
	admin := func(next endpoint) gin.HandlerFunc {
		return protected(func(c *gin.Context, p Principal) {
			if err := p.Authorize(s.school, ManagePromotion); err != nil {
				respond(c, 0, nil, err)
				return
			}
			next(c, p)
		})
	}
	list := func(isAdmin bool) endpoint {
		return func(c *gin.Context, p Principal) {
			id, err := strconv.ParseInt(c.DefaultQuery("id", "0"), 10, 64)
			if err != nil {
				respond(c, 0, nil, errInput)
				return
			}
			items, err := svc.List(c.Request.Context(), actor(p), c.Query("campus"), id, isAdmin)
			if isAdmin && err == nil {
				campuses, e := s.campuses.List(c.Request.Context(), p.School)
				respond(c, 200, gin.H{"items": items, "campuses": campuses}, e)
				return
			}
			respond(c, 200, gin.H{"items": items}, err)
		}
	}
	api.GET("/banners", student(list(false)))
	api.GET("/admin/banners", admin(list(true)))
	api.GET("/admin/subsidies", admin(func(c *gin.Context, p Principal) {
		order, err := strconv.ParseInt(c.DefaultQuery("orderId", "0"), 10, 64)
		if err != nil {
			respond(c, 0, nil, errInput)
			return
		}
		items, err := svc.History(c.Request.Context(), actor(p), order)
		respond(c, 200, gin.H{"items": items}, err)
	}))
	api.POST("/admin/banners", admin(func(c *gin.Context, p Principal) {
		var d promotion.Draft
		if !readJSON(c, &d) {
			return
		}
		out, err := svc.Publish(c.Request.Context(), actor(p), c.GetHeader("Idempotency-Key"), d)
		respond(c, 201, out, err)
	}))
	api.POST("/admin/banners/:id", admin(func(c *gin.Context, p Principal) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			respond(c, 0, nil, errInput)
			return
		}
		var d promotion.Change
		if !readJSON(c, &d) {
			return
		}
		out, err := svc.Update(c.Request.Context(), actor(p), c.GetHeader("Idempotency-Key"), id, d)
		respond(c, 200, out, err)
	}))
	api.POST("/coupons/:id/claim", student(func(c *gin.Context, p Principal) {
		if err := p.Authorize(s.school, StartTrade); err != nil {
			respond(c, 0, nil, err)
			return
		}
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			respond(c, 0, nil, errInput)
			return
		}
		if !readJSON(c, &struct{}{}) {
			return
		}
		out, err := svc.Claim(c.Request.Context(), actor(p), c.GetHeader("Idempotency-Key"), id)
		respond(c, 201, out, err)
	}))
	api.GET("/coupons", student(func(c *gin.Context, p Principal) {
		items, err := svc.Coupons(c.Request.Context(), actor(p))
		respond(c, 200, gin.H{"items": items}, err)
	}))
	api.POST("/quotes", student(func(c *gin.Context, p Principal) {
		var d promotion.Subject
		if !readJSON(c, &d) {
			return
		}
		out, err := svc.Preview(c.Request.Context(), actor(p), d)
		respond(c, 200, out, err)
	}))
}
