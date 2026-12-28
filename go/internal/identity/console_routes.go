package identity

import (
	"context"
	"slices"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (s *Service) GrantConsole(ctx context.Context, school, number, command string) error {
	switch command {
	case "grant-orders":
		return s.grant(ctx, school, number, ReadOrders)
	case "grant-logs":
		return s.grant(ctx, school, number, ReadLogs)
	}
	return errInput
}

func (s *Service) consoleRoutes(api *gin.RouterGroup, student, protected func(endpoint) gin.HandlerFunc) {
	// 每次请求重新读取当前学校和权限，拒绝客户端扩展查询范围。
	permit := func(action Action, next endpoint, fields ...string) gin.HandlerFunc {
		return protected(func(c *gin.Context, p Principal) {
			if err := p.Authorize(s.school, action); err != nil {
				respond(c, 0, nil, err)
				return
			}
			for k, v := range c.Request.URL.Query() {
				if len(v) != 1 || !slices.Contains(fields, k) {
					respond(c, 0, nil, errInput)
					return
				}
			}
			next(c, p)
		})
	}
	api.POST("/admin/profile", permit(ViewSelf, func(c *gin.Context, p Principal) {
		var in adminProfilePatch
		if !readJSONLimit(c, &in, 96<<10) {
			return
		}
		out, err := s.updateAdminProfile(c.Request.Context(), p, in)
		c.Header("Cache-Control", "no-store")
		respond(c, 200, out, err)
	}))
	api.POST("/admin/recycle", protected(func(c *gin.Context, p Principal) {
		var in recycleCommand
		if len(c.Request.URL.Query()) != 0 {
			respond(c, 0, nil, errInput)
			return
		}
		if !readJSON(c, &in) {
			return
		}
		out, err := s.recycle(c.Request.Context(), p, c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	}))
	page := func(trash bool) endpoint {
		return func(c *gin.Context, p Principal) {
			for name, v := range c.Request.URL.Query() {
				if len(v) != 1 || name != "before" && (!trash || name != "kind") {
					respond(c, 0, nil, errInput)
					return
				}
			}
			before, err := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
			if err != nil || before < 0 {
				respond(c, 0, nil, errInput)
				return
			}
			if trash {
				rows, err := s.trash(c.Request.Context(), p, c.Query("kind"), before)
				respond(c, 200, gin.H{"items": rows}, err)
				return
			}
			rows, err := s.repo.closedCases(c.Request.Context(), p.School, before)
			respond(c, 200, gin.H{"items": rows}, err)
		}
	}
	api.GET("/admin/recycle", protected(page(true)))
	api.GET("/admin/closed-cases", permit(ResolveCase, page(false), "before"))
	api.POST("/admin/publish/reset", permit(ManageCatalog, func(c *gin.Context, p Principal) {
		var in publishReset
		if !readJSON(c, &in) {
			return
		}
		out, err := s.resetPublish(c.Request.Context(), p, c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	}))
	api.GET("/admin/managers", permit(ManageAdmins, func(c *gin.Context, p Principal) {
		if c.Query("deleted") != "" && c.Query("deleted") != "true" && c.Query("deleted") != "false" {
			respond(c, 0, nil, errInput)
			return
		}
		rows, err := s.managers(c.Request.Context(), p, c.Query("deleted") == "true")
		respond(c, 200, gin.H{"items": rows}, err)
	}, "deleted"))
	api.POST("/admin/managers", permit(ManageAdmins, func(c *gin.Context, p Principal) {
		var in managerChange
		if !readJSON(c, &in) {
			return
		}
		out, err := s.changeManager(c.Request.Context(), p, c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	}))
	api.GET("/admin/dashboard", permit(ReadStatistics, func(c *gin.Context, p Principal) {
		out, err := s.dashboard(c.Request.Context(), p, c.Query("date"))
		respond(c, 200, out, err)
	}, "date"))
	api.GET("/admin/orders", permit(ReadOrders, func(c *gin.Context, p Principal) {
		var filter consoleFilter
		if c.ShouldBindQuery(&filter) != nil {
			respond(c, 0, nil, errInput)
			return
		}
		rows, err := s.consoleOrders(c.Request.Context(), p, filter)
		respond(c, 200, gin.H{"items": rows}, err)
	}, "q", "kind", "state", "before"))
	api.GET("/admin/orders/:id", permit(ReadOrders, func(c *gin.Context, p Principal) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			respond(c, 0, nil, errInput)
			return
		}
		out, err := s.consoleOrder(c.Request.Context(), p, id)
		respond(c, 200, out, err)
	}))
	api.GET("/admin/roster/imports", permit(ImportRoster, func(c *gin.Context, p Principal) {
		rows, err := s.repo.batches(c.Request.Context(), p.School)
		respond(c, 200, gin.H{"items": rows}, err)
	}))
	api.POST("/admin/roster", permit(RestrictAccount, func(c *gin.Context, p Principal) {
		if err := s.recordAccess(p); err != nil {
			respond(c, 0, nil, err)
			return
		}
		var in studentCreate
		if !readJSON(c, &in) {
			return
		}
		out, err := s.createStudentRecord(c.Request.Context(), p, c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	}))
	record := permit(RestrictAccount, func(c *gin.Context, p Principal) {
		if err := s.recordAccess(p); err != nil {
			respond(c, 0, nil, err)
			return
		}
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			respond(c, 0, nil, errInput)
			return
		}
		c.Header("Cache-Control", "no-store")
		if c.Request.Method == "GET" {
			out, err := s.studentRecord(c.Request.Context(), p, id)
			respond(c, 200, out, err)
			return
		}
		var in recordChange
		if !readJSON(c, &in) {
			return
		}
		out, err := s.updateStudentRecord(c.Request.Context(), p, id, c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	})
	api.GET("/admin/roster/:id", record)
	api.POST("/admin/roster/:id", record)
	api.POST("/admin/roster/:id/status", permit(ManageAdmins, func(c *gin.Context, p Principal) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			respond(c, 0, nil, errInput)
			return
		}
		var in rosterStatusChange
		if !readJSON(c, &in) {
			return
		}
		out, err := s.changeRosterStatus(c.Request.Context(), p, id, c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	}))
	api.POST("/admin/catalog/delete", permit(ManageCatalog, func(c *gin.Context, p Principal) {
		var in catalogRemoval
		if !readJSON(c, &in) {
			return
		}
		out, err := s.deleteCatalog(c.Request.Context(), p, c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	}))
	api.POST("/admin/campuses/:code/delete", permit(ManageAdmins, func(c *gin.Context, p Principal) {
		var in campusRemoval
		if !readJSON(c, &in) {
			return
		}
		out, err := s.deleteCampus(c.Request.Context(), p, c.Param("code"), c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	}))
	api.POST("/admin/roster/:id/document", permit(RestrictAccount, func(c *gin.Context, p Principal) {
		c.Header("Cache-Control", "no-store")
		if err := s.recordAccess(p); err != nil {
			respond(c, 0, nil, err)
			return
		}
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			respond(c, 0, nil, errInput)
			return
		}
		var in documentRequest
		if !readJSON(c, &in) {
			return
		}
		result, err := s.revealStudentDocument(c.Request.Context(), p, id, in)
		respond(c, 200, result, err)
	}))
	api.GET("/admin/logs", permit(ReadLogs, func(c *gin.Context, p Principal) {
		rows, err := s.repo.logs(c.Request.Context(), p.School)
		respond(c, 200, gin.H{"items": rows}, err)
	}))
	list := func(history bool) endpoint {
		return func(c *gin.Context, p Principal) {
			items, err := s.repo.publishVersions(c.Request.Context(), p.School, history)
			respond(c, 200, gin.H{"items": items}, err)
		}
	}
	api.GET("/admin/publish", permit(ManageCatalog, list(true)))
	api.GET("/publish", student(list(false)))
	api.POST("/admin/publish", permit(ManageCatalog, func(c *gin.Context, p Principal) {
		var in publishCopy
		if !readJSON(c, &in) {
			return
		}
		out, err := s.publishCopy(c.Request.Context(), p, c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	}))
}
