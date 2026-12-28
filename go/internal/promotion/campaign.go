package promotion

import (
	"campushub/internal/request"
	"context"
	"errors"
	"gorm.io/gorm"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInput   = errors.New("invalid_input")
	ErrMissing = errors.New("not_found")
	ErrChanged = errors.New("quote_changed")
	ErrLimited = errors.New("claim_limit")
	ErrEmpty   = errors.New("coupon_exhausted")
	ErrExpired = errors.New("campaign_unavailable")
	validKey   = regexp.MustCompile("^[a-zA-Z0-9_-]{1,96}$")
)

const maxFen int64 = 1<<53 - 1

type Actor struct {
	School string
	ID     int64
}
type repository struct{ db *gorm.DB }
type Service struct{ repo repository }

func NewService(db *gorm.DB) Service { return Service{repository{db}} }

type Rule struct {
	Cover        string    `json:"cover,omitempty"`
	Campus       string    `json:"campus"`
	Title        string    `json:"title"`
	Body         string    `json:"body"`
	Scope        string    `json:"scope"`
	Position     int       `json:"position"`
	Start        time.Time `json:"start"`
	End          time.Time `json:"end"`
	ThresholdFen int64     `json:"thresholdFen"`
	ValueFen     int64     `json:"valueFen"`
	Quota        int       `json:"quota"`
	PerUser      int       `json:"perUser"`
}
type Draft struct {
	Rule
	Reason string `json:"reason"`
}
type Change struct {
	Cover    string `json:"cover,omitempty"`
	Version  int    `json:"version"`
	Position int    `json:"position"`
	Enabled  *bool  `json:"enabled"`
	Reason   string `json:"reason"`
}
type Result struct {
	ID      int64 `json:"id,string"`
	Version int   `json:"version,omitempty"`
}
type Banner struct {
	Used       int   `json:"used,omitempty"`
	SubsidyFen int64 `json:"subsidyFen,omitempty"`
	Result
	Rule
	Enabled bool `json:"enabled"`
	Claimed int  `json:"claimed"`
	Mine    int  `json:"mine"`
}
type Coupon struct {
	ID           int64     `json:"id,string"`
	Title        string    `json:"title"`
	Campus       string    `json:"campus"`
	Scope        string    `json:"scope"`
	State        string    `json:"state"`
	End          time.Time `json:"end"`
	ThresholdFen int64     `json:"thresholdFen"`
	ValueFen     int64     `json:"valueFen"`
}
type Entry struct {
	CouponID   int64      `json:"couponId,string"`
	CampaignID int64      `json:"campaignId,string"`
	OrderID    int64      `json:"orderId,string,omitempty"`
	ClaimedAt  time.Time  `json:"claimedAt"`
	AmountFen  int64      `json:"amountFen"`
	Reversal   bool       `json:"reversal"`
	CreatedAt  *time.Time `json:"createdAt,omitempty"`
}

func (s Service) write(ctx context.Context, a Actor, key, action string, in any, fn func(repository) (Result, error)) (Result, error) {
	var out Result
	if !validKey.MatchString(key) {
		return out, ErrInput
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		out, err = request.Once(tx, request.Key{School: a.School, ActorID: a.ID, Action: action, RequestID: key}, in, func() (Result, error) { return fn(repository{tx}) })
		return err
	})
	return out, err
}
func validCover(v string) bool {
	switch v {
	case "", "lake", "hall", "delivery", "clock", "garden":
		return true
	}
	return false
}
func validText(v string, limit int) bool {
	return strings.TrimSpace(v) != "" && !strings.ContainsRune(v, 0) && utf8.RuneCountInString(v) <= limit
}
func (s Service) Publish(ctx context.Context, a Actor, key string, d Draft) (Result, error) {
	if !validCover(d.Cover) || !validText(d.Title, 60) || !validText(d.Body, 1000) || !validText(d.Campus, 32) || !validText(d.Reason, 500) || d.Position < 0 || d.Position > 9999 || d.Start.IsZero() || !d.End.After(d.Start) {
		return Result{}, ErrInput
	}
	switch d.Scope {
	case "activity":
		if d.ThresholdFen != 0 || d.ValueFen != 0 || d.Quota != 0 || d.PerUser != 0 {
			return Result{}, ErrInput
		}
	case "all", "sale", "errand", "skill":
		if d.Quota > 2147483647 || d.PerUser <= 0 || d.PerUser > d.Quota || d.ValueFen <= 0 || d.ValueFen > maxFen || d.ThresholdFen < 0 || d.ThresholdFen > maxFen {
			return Result{}, ErrInput
		}
	default:
		return Result{}, ErrInput
	}
	return s.write(ctx, a, key, "campaign", d, func(r repository) (Result, error) {
		if !d.End.After(time.Now()) {
			return Result{}, ErrInput
		}
		return r.create(a, d)
	})
}
func (s Service) Update(ctx context.Context, a Actor, key string, id int64, d Change) (Result, error) {
	if !validCover(d.Cover) || id <= 0 || d.Version <= 0 || d.Position < 0 || d.Position > 9999 || d.Enabled == nil || !validText(d.Reason, 500) {
		return Result{}, ErrInput
	}
	return s.write(ctx, a, key, "campaign-change", struct {
		ID int64
		Change
	}{id, d}, func(r repository) (Result, error) {
		return r.update(a, id, d)
	})
}
func (s Service) Claim(ctx context.Context, a Actor, key string, id int64) (Result, error) {
	if id <= 0 {
		return Result{}, ErrInput
	}
	return s.write(ctx, a, key, "coupon-claim", id, func(r repository) (Result, error) {
		c, err := r.lockRule(a, id)
		if err != nil {
			return Result{}, err
		}
		if c.Mine >= c.PerUser {
			return Result{}, ErrLimited
		}
		if c.Claimed >= c.Quota {
			return Result{}, ErrEmpty
		}
		return r.issue(a, id)
	})
}
