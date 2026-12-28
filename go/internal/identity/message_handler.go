package identity

import (
	"campushub/internal/message"
	"github.com/gin-gonic/gin"
	"strconv"
)

func (s *Service) messageRoutes(api *gin.RouterGroup, student func(endpoint) gin.HandlerFunc) {
	route := func(fn func(*gin.Context, message.Actor, int64)) gin.HandlerFunc {
		return student(func(c *gin.Context, p Principal) {
			var id int64
			if raw := c.Param("id"); raw != "" {
				var err error
				id, err = strconv.ParseInt(raw, 10, 64)
				if err != nil || id <= 0 {
					respond(c, 0, nil, errInput)
					return
				}
			}
			fn(c, message.Actor{School: p.School, ID: p.ID}, id)
		})
	}
	api.GET("/conversations", route(func(c *gin.Context, a message.Actor, _ int64) {
		rows, err := s.messages.Conversations(c.Request.Context(), a)
		respond(c, 200, gin.H{"items": rows}, err)
	}))
	api.GET("/conversations/:id/messages", route(func(c *gin.Context, a message.Actor, id int64) {
		after, e := strconv.ParseInt(c.DefaultQuery("after", "0"), 10, 64)
		before, f := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
		if e != nil || f != nil {
			respond(c, 0, nil, errInput)
			return
		}
		rows, err := s.messages.History(c.Request.Context(), a, id, after, before)
		respond(c, 200, gin.H{"items": rows}, err)
	}))
	api.POST("/conversations/:id/messages", route(func(c *gin.Context, a message.Actor, id int64) {
		var in message.Send
		if !readJSON(c, &in) {
			return
		}
		data, err := s.messages.Send(c.Request.Context(), a, id, in)
		respond(c, 201, data, err)
	}))
	api.POST("/conversations/:id/read", route(func(c *gin.Context, a message.Actor, id int64) {
		var in struct {
			MessageID int64 `json:"messageId,string"`
		}
		if !readJSON(c, &in) {
			return
		}
		err := s.messages.Read(c.Request.Context(), a, id, in.MessageID)
		respond(c, 200, gin.H{"ok": true}, err)
	}))
	api.GET("/notifications", route(func(c *gin.Context, a message.Actor, _ int64) {
		before, e := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
		if e != nil {
			respond(c, 0, nil, errInput)
			return
		}
		rows, count, err := s.messages.Notifications(c.Request.Context(), a, before)
		respond(c, 200, gin.H{"items": rows, "unread": count}, err)
	}))
	api.POST("/notifications/:id/read", route(func(c *gin.Context, a message.Actor, id int64) {
		row, err := s.messages.Open(c.Request.Context(), a, id)
		respond(c, 200, row, err)
	}))
}
