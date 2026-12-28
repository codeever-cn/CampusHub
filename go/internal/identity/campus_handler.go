package identity

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"campushub/internal/admin"
	"campushub/internal/credit"
	"campushub/internal/order"
	"campushub/internal/skill"
	"campushub/internal/wallet"

	"github.com/gin-gonic/gin"
)

func (s *Service) registerCampus(api *gin.RouterGroup) {
	// 单实例按分钟清空计数，仅在内存中保留摘要，来源采用直连地址。
	var mu sync.Mutex
	var window int64
	hits := make(map[string]int)
	allow := func(c *gin.Context, number string) bool {
		mu.Lock()
		defer mu.Unlock()
		now := time.Now().Unix() / 60
		if window != now {
			clear(hits)
			window = now
		}
		source := s.mac("source", c.Request.RemoteAddr, c.FullPath())
		if host, _, err := net.SplitHostPort(c.Request.RemoteAddr); err == nil {
			source = s.mac("source", host, c.FullPath())
		}
		account := s.mac("account", strings.TrimSpace(number), c.FullPath())
		hits[source]++
		if hits[source] > 120 || hits[account] >= 15 {
			c.JSON(429, gin.H{"code": "rate_limited"})
			return false
		}
		hits[account]++
		return true
	}
	api.POST("/register", func(c *gin.Context) {
		var in registration
		if !readJSON(c, &in) {
			return
		}
		if !allow(c, in.Number) {
			return
		}
		err := s.registerStudent(c.Request.Context(), in)
		respond(c, 201, gin.H{"verified": true, "mustChangePassword": false}, err)
	})
	login := func(role string) gin.HandlerFunc {
		return func(c *gin.Context) {
			var in campusLogin
			if !readJSON(c, &in) {
				return
			}
			if !allow(c, in.Number) {
				return
			}
			result, err := s.campusLogin(c.Request.Context(), in, role)
			respond(c, 200, result, err)
		}
	}
	api.POST("/login", login("student"))
	api.POST("/admin/login", login("admin"))
	protected := func(next endpoint) gin.HandlerFunc {
		return func(c *gin.Context) {
			token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
			if !ok {
				respond(c, 0, nil, errSession)
				return
			}
			p, err := s.RequireActor(c.Request.Context(), token)
			if err != nil {
				respond(c, 0, nil, err)
				return
			}
			next(c, p)
		}
	}
	student := func(next endpoint) gin.HandlerFunc {
		return protected(func(c *gin.Context, p Principal) {
			if err := p.Authorize(s.school, ViewSelf); err != nil {
				respond(c, 0, nil, err)
				return
			}
			if p.Role != "student" || !p.Verified {
				respond(c, 0, nil, errForbidden)
				return
			}
			next(c, p)
		})
	}
	s.consoleRoutes(api, student, protected)
	s.messageRoutes(api, student)
	api.GET("/credit", student(func(c *gin.Context, p Principal) {
		before, err := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
		if err != nil || before < 0 {
			respond(c, 0, nil, errInput)
			return
		}
		id, err := strconv.ParseInt(c.DefaultQuery("id", "0"), 10, 64)
		if err != nil || id < 0 {
			respond(c, 0, nil, errInput)
			return
		}
		out, err := credit.History(c.Request.Context(), s.repo.db, p.School, p.ID, before, id)
		respond(c, 200, out, err)
	}))
	api.GET("/orders/:id/timeline", student(func(c *gin.Context, p Principal) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		before, parseErr := strconv.Atoi(c.DefaultQuery("before", "0"))
		if err != nil || parseErr != nil {
			respond(c, 0, nil, errInput)
			return
		}
		items, err := s.orders.Timeline(c.Request.Context(), order.Actor{School: p.School, ID: p.ID}, id, before)
		respond(c, 200, gin.H{"items": items}, err)
	}))
	api.POST("/orders/:id/reviews", student(func(c *gin.Context, p Principal) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			respond(c, 0, nil, errInput)
			return
		}
		var in order.Review
		if !readJSON(c, &in) {
			return
		}
		out, err := s.orders.Review(c.Request.Context(), order.Actor{School: p.School, ID: p.ID}, c.GetHeader("Idempotency-Key"), id, in)
		respond(c, 201, out, err)
	}))
	api.GET("/admin/restrictions", protected(func(c *gin.Context, p Principal) {
		var f studentFilter
		if c.ShouldBindQuery(&f) != nil {
			respond(c, 0, nil, errInput)
			return
		}
		page, err := s.students(c.Request.Context(), p, f)
		respond(c, 200, page, err)
	}))
	api.POST("/admin/restrictions", protected(func(c *gin.Context, p Principal) {
		var in restriction
		if !readJSON(c, &in) {
			return
		}
		out, err := s.restrict(c.Request.Context(), p, c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	}))
	moderator := func(next endpoint) gin.HandlerFunc {
		return protected(func(c *gin.Context, p Principal) {
			if err := p.Authorize(s.school, ModerateContent); err != nil {
				respond(c, 0, nil, err)
				return
			}
			next(c, p)
		})
	}
	s.marketRoutes(api, student, moderator)
	s.promotionRoutes(api, student, protected)
	statistics := admin.NewService(s.repo.db)
	api.GET("/admin/statistics", protected(func(c *gin.Context, p Principal) {
		if err := p.Authorize(s.school, ReadStatistics); err != nil {
			respond(c, 0, nil, err)
			return
		}
		for field, values := range c.Request.URL.Query() {
			if field != "date" || len(values) != 1 || values[0] == "" {
				respond(c, 0, nil, errInput)
				return
			}
		}
		out, err := statistics.Daily(c.Request.Context(), p.School, c.Query("date"))
		if err == admin.ErrDate {
			err = errInput
		}
		respond(c, 200, out, err)
	}))
	audit := func(next endpoint) gin.HandlerFunc {
		return protected(func(c *gin.Context, p Principal) {
			if err := p.Authorize(s.school, AuditWallet); err != nil {
				respond(c, 0, nil, err)
				return
			}
			next(c, p)
		})
	}
	api.GET("/admin/reconciliations", audit(func(c *gin.Context, p Principal) {
		if _, ok := c.GetQuery("orderId"); !ok {
			rows, err := s.wallet.Findings(c.Request.Context(), p.School)
			respond(c, 200, gin.H{"items": rows}, err)
			return
		}
		id, err := strconv.ParseInt(c.Query("orderId"), 10, 64)
		if err != nil || id <= 0 {
			respond(c, 0, nil, errInput)
			return
		}
		out, err := s.wallet.Reconcile(c.Request.Context(), wallet.Owner{School: p.School, ID: p.ID}, id)
		respond(c, 200, out, err)
	}))
	api.POST("/admin/reconciliations", audit(func(c *gin.Context, p Principal) {
		var in wallet.Conclusion
		if !readJSON(c, &in) {
			return
		}
		out, err := s.wallet.Record(c.Request.Context(), wallet.Owner{School: p.School, ID: p.ID}, c.GetHeader("Idempotency-Key"), in)
		respond(c, 201, out, err)
	}))
	api.GET("/admin/skills", moderator(func(c *gin.Context, p Principal) {
		var f skill.Query
		if c.ShouldBindQuery(&f) != nil {
			respond(c, 0, nil, errInput)
			return
		}
		rows, err := s.skills.Listings(c.Request.Context(), p.School, f)
		respond(c, 200, gin.H{"items": rows}, err)
	}))
	api.POST("/admin/skills", moderator(func(c *gin.Context, p Principal) {
		var in skill.Moderation
		if !readJSON(c, &in) {
			return
		}
		out, err := s.skills.Moderate(c.Request.Context(), p.School, p.ID, c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	}))
	api.GET("/admin/moderations", moderator(func(c *gin.Context, p Principal) {
		var f order.ModerationFilter
		if c.ShouldBindQuery(&f) != nil {
			respond(c, 0, nil, errInput)
			return
		}
		rows, err := s.orders.Tasks(c.Request.Context(), order.Actor{School: p.School, ID: p.ID}, f)
		respond(c, 200, gin.H{"items": rows}, err)
	}))
	api.POST("/admin/moderations", moderator(func(c *gin.Context, p Principal) {
		var in order.Moderation
		if !readJSON(c, &in) {
			return
		}
		out, err := s.orders.Moderate(c.Request.Context(), order.Actor{School: p.School, ID: p.ID}, c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	}))
	api.GET("/admin/catalog", protected(func(c *gin.Context, p Principal) {
		out, err := s.catalog(c.Request.Context(), p)
		respond(c, 200, out, err)
	}))
	api.POST("/admin/catalog", protected(func(c *gin.Context, p Principal) {
		var in catalogChange
		if !readJSON(c, &in) {
			return
		}
		out, err := s.changeCatalog(c.Request.Context(), p, c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	}))
	resolver := func(next endpoint) gin.HandlerFunc {
		return protected(func(c *gin.Context, p Principal) {
			if err := p.Authorize(s.school, ResolveCase); err != nil {
				respond(c, 0, nil, err)
				return
			}
			next(c, p)
		})
	}
	api.GET("/admin/cases", resolver(func(c *gin.Context, p Principal) {
		rows, err := s.orders.Cases(c.Request.Context(), order.Actor{School: p.School, ID: p.ID})
		respond(c, 200, gin.H{"items": rows}, err)
	}))
	api.POST("/admin/cases/:id/resolve", resolver(func(c *gin.Context, p Principal) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			respond(c, 0, nil, errInput)
			return
		}
		var in order.Resolution
		if !readJSON(c, &in) {
			return
		}
		out, err := s.orders.Resolve(c.Request.Context(), order.Actor{School: p.School, ID: p.ID}, c.GetHeader("Idempotency-Key"), id, in)
		respond(c, 200, out, err)
	}))
	for path, personal := range map[string]bool{"/hall": false, "/orders": true} {
		api.GET(path, student(func(c *gin.Context, p Principal) {
			var filter order.Filter
			if c.ShouldBindQuery(&filter) != nil {
				respond(c, 0, nil, errInput)
				return
			}
			items, err := s.orders.List(c.Request.Context(), order.Actor{School: p.School, ID: p.ID}, filter, personal)
			respond(c, 200, gin.H{"items": items}, err)
		}))
	}
	api.POST("/bookings", student(func(c *gin.Context, p Principal) {
		var in order.Booking
		if !readJSON(c, &in) {
			return
		}
		out, err := s.orders.Book(c.Request.Context(), order.Actor{School: p.School, ID: p.ID}, c.GetHeader("Idempotency-Key"), in)
		if short, ok := err.(order.Shortfall); ok {
			c.JSON(422, gin.H{"code": short.Error(), "shortfallFen": short.Fen})
			return
		}
		respond(c, 201, out, err)
	}))
	api.POST("/errands", student(func(c *gin.Context, p Principal) {
		var in order.Publish
		if !readJSON(c, &in) {
			return
		}
		out, err := s.orders.Publish(c.Request.Context(), order.Actor{School: p.School, ID: p.ID}, c.GetHeader("Idempotency-Key"), in)
		if short, ok := err.(order.Shortfall); ok {
			c.JSON(422, gin.H{"code": short.Error(), "shortfallFen": short.Fen})
			return
		}
		respond(c, 201, out, err)
	}))
	api.POST("/orders/:id/actions", student(func(c *gin.Context, p Principal) {
		var in order.Action
		if !readJSON(c, &in) {
			return
		}
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil {
			respond(c, 0, nil, errInput)
			return
		}
		in.ID = id
		out, err := s.orders.Act(c.Request.Context(), order.Actor{School: p.School, ID: p.ID}, c.GetHeader("Idempotency-Key"), in)
		respond(c, 200, out, err)
	}))
	api.GET("/wallet", student(func(c *gin.Context, p Principal) {
		b, err := s.wallet.Balance(c.Request.Context(), wallet.Owner{School: p.School, ID: p.ID})
		result := struct {
			wallet.Balance
			RetryScope string `json:"retryScope"`
		}{b, s.mac("wallet-retry", strconv.FormatInt(p.ID, 10))}
		respond(c, 200, result, err)
	}))
	api.GET("/wallet/entries", student(func(c *gin.Context, p Principal) {
		before, err := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
		if err != nil {
			respond(c, 0, nil, errInput)
			return
		}
		id, err := strconv.ParseInt(c.DefaultQuery("id", "0"), 10, 64)
		if err != nil {
			respond(c, 0, nil, errInput)
			return
		}
		items, err := s.wallet.Entries(c.Request.Context(), wallet.Owner{School: p.School, ID: p.ID}, c.Query("kind"), before, id)
		respond(c, 200, gin.H{"items": items}, err)
	}))
	for path, kind := range map[string]string{"/wallet/refunds": "refund", "/wallet/withdrawals": "withdrawal"} {
		api.POST(path, student(func(c *gin.Context, p Principal) {
			var in wallet.Debit
			if !readJSON(c, &in) {
				return
			}
			result, err := s.wallet.Debit(c.Request.Context(), wallet.Owner{School: p.School, ID: p.ID}, c.GetHeader("Idempotency-Key"), kind, in)
			respond(c, 201, result, err)
		}))
	}
	api.POST("/wallet/topups", student(func(c *gin.Context, p Principal) {
		var in struct {
			AmountFen int64 `json:"amountFen"`
		}
		if !readJSON(c, &in) {
			return
		}
		data, err := s.wallet.Topup(c.Request.Context(), wallet.Owner{School: p.School, ID: p.ID}, c.GetHeader("Idempotency-Key"), in.AmountFen)
		respond(c, 201, data, err)
	}))
	api.GET("/skill-tags", student(func(c *gin.Context, p Principal) {
		names, err := s.skills.Tags(c.Request.Context(), p.School)
		respond(c, 200, gin.H{"items": names}, err)
	}))
	api.GET("/skills", student(func(c *gin.Context, p Principal) {
		var f skill.Filter
		if c.ShouldBindQuery(&f) != nil {
			respond(c, 0, nil, errInput)
			return
		}
		rows, err := s.skills.Cards(c.Request.Context(), p.School, p.ID, f)
		respond(c, 200, gin.H{"items": rows}, err)
	}))
	api.POST("/skills", student(func(c *gin.Context, p Principal) {
		var in skill.Change
		if !readJSON(c, &in) {
			return
		}
		result, err := s.skills.Change(c.Request.Context(), p.School, p.ID, c.GetHeader("Idempotency-Key"), in)
		status := 200
		if in.ID == 0 {
			status = 201
		}
		respond(c, status, result, err)
	}))
	api.GET("/favorites", student(func(c *gin.Context, p Principal) {
		items, err := s.skills.Favorites(c.Request.Context(), p.School, p.ID)
		respond(c, 200, gin.H{"items": items}, err)
	}))
	api.POST("/favorites", student(func(c *gin.Context, p Principal) {
		var in struct {
			SkillID int64 `json:"skillId,string"`
			Saved   *bool `json:"saved"`
		}
		if !readJSON(c, &in) {
			return
		}
		if in.SkillID <= 0 || in.Saved == nil {
			respond(c, 0, nil, errInput)
			return
		}
		err := s.skills.SetFavorite(c.Request.Context(), p.School, p.ID, in.SkillID, *in.Saved)
		if err == skill.ErrUnavailable {
			err = errMissing
		}
		respond(c, 200, gin.H{"saved": *in.Saved}, err)
	}))
	api.GET("/campuses", student(func(c *gin.Context, p Principal) {
		items, err := s.campuses.List(c.Request.Context(), p.School)
		respond(c, 200, gin.H{"items": items}, err)
	}))
	api.PATCH("/me", student(func(c *gin.Context, p Principal) {
		var in profilePatch
		if !readJSON(c, &in) {
			return
		}
		result, err := s.updateProfile(c.Request.Context(), p, in)
		respond(c, 200, result, err)
	}))
	api.POST("/logout", protected(func(c *gin.Context, p Principal) {
		token := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
		respond(c, 204, nil, s.logout(c.Request.Context(), token))
	}))
	api.POST("/password/change", protected(func(c *gin.Context, p Principal) {
		var in passwordChange
		if !readJSON(c, &in) {
			return
		}
		respond(c, 204, nil, s.changePassword(c.Request.Context(), p, in))
	}))
	api.POST("/admin/roster/imports", protected(func(c *gin.Context, p Principal) {
		if err := p.Authorize(s.school, ImportRoster); err != nil {
			respond(c, 0, nil, err)
			return
		}
		var in importRequest
		dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 5<<20))
		dec.DisallowUnknownFields()
		if c.ContentType() != "application/json" || dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
			respond(c, 0, nil, errInput)
			return
		}
		result, err := s.importRoster(c.Request.Context(), p, in)
		if e, ok := err.(rowError); ok {
			status := 400
			if e.Code == "roster_conflict" {
				status = 409
			}
			c.JSON(status, e)
			return
		}
		respond(c, 200, result, err)
	}))
}
