package identity

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"campushub/internal/market"
	"campushub/internal/message"
	"campushub/internal/order"
	"campushub/internal/promotion"
	"campushub/internal/request"
	"campushub/internal/skill"
	"campushub/internal/wallet"

	"github.com/gin-gonic/gin"
)

func respond(c *gin.Context, status int, data any, err error) {
	if err == nil {
		c.JSON(status, data)
		return
	}
	switch err {
	case promotion.ErrInput, errInput, market.ErrInput, skill.ErrInput, errMismatch, wallet.ErrInput, order.ErrInput, message.ErrInput, message.ErrFiltered:
		status = 400
	case errCredentials, errSession:
		status = 401
	case errForbidden, market.ErrForbidden, skill.ErrForbidden, errChangeRequired, order.ErrForbidden:
		status = 403
	case wallet.ErrLimit:
		status = 422
	case promotion.ErrMissing, errMissing, market.ErrMissing, skill.ErrUnavailable, wallet.ErrMissing, order.ErrMissing, message.ErrMissing:
		status = 404
	case promotion.ErrChanged, promotion.ErrLimited, promotion.ErrEmpty, promotion.ErrExpired, errConflict, errRosterConflict, errCampusLinked, market.ErrConflict, skill.ErrConflict, errDuplicate, request.ErrConflict, order.ErrConflict, wallet.ErrHold, message.ErrConflict:
		status = 409
	default:
		c.JSON(500, gin.H{"code": "internal_error"})
		return
	}
	c.JSON(status, gin.H{"code": err.Error()})
}

func readJSON(c *gin.Context, v any) bool {
	return readJSONLimit(c, v, 8192)
}

func readJSONLimit(c *gin.Context, v any, limit int64) bool {
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, limit))
	dec.DisallowUnknownFields()
	if c.ContentType() != "application/json" || dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		respond(c, 0, nil, errInput)
		return false
	}
	return true
}

type endpoint func(*gin.Context, Principal)

func (s *Service) authenticated(next endpoint) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok {
			respond(c, 0, nil, errSession)
			return
		}
		p, err := s.authenticate(c.Request.Context(), token)
		if err != nil {
			respond(c, 0, nil, err)
			return
		}
		next(c, p)
	}
}

func Router(s *Service) *gin.Engine {
	r := gin.New()
	r.Use(gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, _ any) {
		c.AbortWithStatusJSON(500, gin.H{"code": "internal_error"})
	}), func(c *gin.Context) { c.Header("Cache-Control", "no-store") })
	v2 := r.Group("/api/v2")
	v2.GET("/me", func(c *gin.Context) {
		token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok {
			respond(c, 0, nil, errSession)
			return
		}
		data, err := s.currentProfile(c.Request.Context(), token)
		respond(c, 200, data, err)
	})
	if s.school != "" {
		s.registerCampus(v2)
		return r
	}
	api := r.Group("/api/v1")
	api.POST("/register", func(c *gin.Context) {
		var in Credentials
		if !readJSON(c, &in) {
			return
		}
		err := s.create(c.Request.Context(), in, "student")
		respond(c, 201, Profile{Role: "student", Status: "unsubmitted"}, err)
	})
	login := func(role string) gin.HandlerFunc {
		return func(c *gin.Context) {
			var in Credentials
			if !readJSON(c, &in) {
				return
			}
			data, err := s.login(c.Request.Context(), in, role)
			respond(c, 200, data, err)
		}
	}
	api.POST("/login", login("student"))
	api.POST("/admin/login", login("admin"))
	api.GET("/me", s.authenticated(func(c *gin.Context, p Principal) {
		respond(c, 200, Profile{p.Role, p.Status, p.Reason}, nil)
	}))
	api.POST("/logout", s.authenticated(func(c *gin.Context, _ Principal) {
		token := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
		err := s.logout(c.Request.Context(), token)
		respond(c, 200, gin.H{"ok": true}, err)
	}))
	api.POST("/applications", s.authenticated(func(c *gin.Context, p Principal) {
		var in Submission
		if !readJSON(c, &in) {
			return
		}
		data, err := s.submit(c.Request.Context(), p, in)
		respond(c, 200, data, err)
	}))
	api.GET("/admin/applications", s.authenticated(func(c *gin.Context, p Principal) {
		data, err := s.queue(c.Request.Context(), p)
		respond(c, 200, gin.H{"items": data}, err)
	}))
	api.POST("/admin/applications/:id/review", s.authenticated(func(c *gin.Context, p Principal) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			respond(c, 0, nil, errInput)
			return
		}
		var in Decision
		if !readJSON(c, &in) {
			return
		}
		data, err := s.review(c.Request.Context(), p, id, in)
		respond(c, 200, data, err)
	}))
	return r
}
