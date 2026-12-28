package market

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"campushub/internal/request"
	"campushub/internal/wallet"
	"gorm.io/gorm"
)

var (
	ErrInput     = errors.New("invalid_input")
	ErrMissing   = errors.New("not_found")
	ErrForbidden = errors.New("forbidden")
	ErrConflict  = errors.New("state_conflict")
	validKey     = regexp.MustCompile("^[A-Za-z0-9_-]{1,96}$")
)

type repository struct{ db *gorm.DB }
type Service struct{ repo repository }

func NewService(db *gorm.DB) Service { return Service{repository{db}} }

type Actor struct {
	School string
	ID     int64
}
type Draft struct {
	Kind      string `json:"kind"`
	Body      string `json:"body"`
	Title     string `json:"title,omitempty"`
	Condition string `json:"condition,omitempty"`
	Campus    string `json:"campus,omitempty"`
	PriceFen  int64  `json:"priceFen,omitempty"`
	Meet      bool   `json:"meet,omitempty"`
	Pickup    bool   `json:"pickup,omitempty"`
	Origin    string `json:"origin,omitempty"`
}
type Result struct {
	ID      int64 `json:"id,string"`
	Version int   `json:"version"`
	Visible bool  `json:"visible"`
}
type Post struct {
	Result
	Draft
	CampusName string     `json:"campusName,omitempty"`
	Nickname   string     `json:"nickname"`
	Mine       bool       `json:"mine"`
	Stock      string     `json:"stock,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	Reason     string     `json:"reason,omitempty"`
	ActorID    int64      `json:"actorId,string,omitempty"`
	ChangedAt  *time.Time `json:"changedAt,omitempty"`
}
type Filter struct {
	ID     int64  `form:"id"`
	Before int64  `form:"before"`
	Kind   string `form:"kind"`
	Campus string `form:"campus"`
	Mine   bool   `form:"mine"`
	State  string `form:"state"`
}

func (s Service) List(ctx context.Context, a Actor, f Filter, moderator bool) ([]Post, error) {
	if f.ID < 0 || f.Before < 0 || f.Kind != "" && f.Kind != "talk" && f.Kind != "item" {
		return nil, ErrInput
	}
	switch f.State {
	case "", "visible", "hidden", "available", "reserved", "sold":
	default:
		return nil, ErrInput
	}
	return s.repo.list(ctx, a, f, moderator)
}

func (s Service) Publish(ctx context.Context, a Actor, key string, d Draft) (Result, error) {
	d.Body = strings.TrimSpace(d.Body)
	d.Title = strings.TrimSpace(d.Title)
	d.Condition = strings.TrimSpace(d.Condition)
	if d.Body == "" || utf8.RuneCountInString(d.Body) > 1000 || strings.ContainsRune(d.Body+d.Title+d.Condition+d.Campus+d.Origin, 0) {
		return Result{}, ErrInput
	}
	switch d.Kind {
	case "talk":
		if d.Title != "" || d.Condition != "" || d.Campus != "" || d.PriceFen != 0 || d.Meet || d.Pickup || d.Origin != "" {
			return Result{}, ErrInput
		}
	case "item":
		if d.Title == "" || utf8.RuneCountInString(d.Title) > 60 || d.Condition == "" || utf8.RuneCountInString(d.Condition) > 30 || d.Campus == "" || d.PriceFen <= 0 || d.PriceFen > wallet.MaxFen || !d.Meet && !d.Pickup && d.Origin == "" {
			return Result{}, ErrInput
		}
	default:
		return Result{}, ErrInput
	}
	return s.write(ctx, a, key, "post", d, func(r repository) (Result, error) { return r.publish(a, d) })
}

func (s Service) write(ctx context.Context, a Actor, key, kind string, in any, fn func(repository) (Result, error)) (Result, error) {
	var out Result
	if !validKey.MatchString(key) {
		return out, ErrInput
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		out, err = request.Once(tx, request.Key{School: a.School, ActorID: a.ID, Action: kind, RequestID: key}, in, func() (Result, error) { return fn(repository{tx}) })
		return err
	})
	return out, err
}

type Removal struct {
	ID      int64  `json:"id,string"`
	Version int    `json:"version"`
	Reason  string `json:"reason"`
}

func (s Service) Hide(ctx context.Context, a Actor, key string, in Removal) (Result, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if in.ID <= 0 || in.Version <= 0 || utf8.RuneCountInString(in.Reason) > 500 || strings.ContainsRune(in.Reason, 0) {
		return Result{}, ErrInput
	}
	return s.write(ctx, a, key, "hide-post", in, func(r repository) (Result, error) { return r.hide(a, in, false) })
}

// Remove 在校方处置的外层订单事务中执行。
func Remove(tx *gorm.DB, a Actor, in Removal) (Result, error) {
	return (repository{tx}).hide(a, in, true)
}
