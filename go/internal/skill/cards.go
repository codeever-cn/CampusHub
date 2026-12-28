package skill

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"campushub/internal/request"
	"campushub/internal/wallet"
	"gorm.io/gorm"
)

var (
	ErrInput     = errors.New("invalid_input")
	ErrConflict  = errors.New("state_conflict")
	ErrForbidden = errors.New("forbidden")
	keyFormat    = regexp.MustCompile("^[A-Za-z0-9_-]{1,96}$")
)

type Slot struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}
type Change struct {
	ID       int64  `json:"id,string,omitempty"`
	Version  int    `json:"version"`
	Hide     bool   `json:"hide"`
	Title    string `json:"title"`
	Content  string `json:"content"`
	PriceFen int64  `json:"priceFen"`
	Tag      string `json:"tag"`
	Building string `json:"building"`
	Slots    []Slot `json:"slots"`
}
type Result struct {
	Locked  bool  `json:"locked"`
	ID      int64 `json:"id,string"`
	Version int   `json:"version"`
	Active  bool  `json:"active"`
}
type Card struct {
	Result
	Title    string `json:"title"`
	Content  string `json:"content"`
	PriceFen int64  `json:"priceFen"`
	Tag      string `json:"tag"`
	Building string `json:"building"`
	Campus   string `json:"campus"`
	Area     string `json:"area"`
	Place    string `json:"place"`
	Nickname string `json:"nickname"`
	Credit   int    `json:"credit"`
	Mine     bool   `json:"mine"`
	Saved    bool   `json:"saved"`
	Slots    []Slot `json:"slots" gorm:"serializer:json"`
}
type Filter struct {
	ID       int64      `form:"id"`
	Before   int64      `form:"before"`
	Mine     bool       `form:"mine"`
	Tag      string     `form:"tag"`
	Search   string     `form:"search"`
	Campus   string     `form:"campus"`
	Building string     `form:"building"`
	Area     string     `form:"area"`
	Min      int64      `form:"minFen"`
	Max      int64      `form:"maxFen"`
	Credit   int        `form:"minCredit"`
	At       *time.Time `form:"at"`
}

func (s Service) Tags(ctx context.Context, school string) ([]string, error) {
	names := []string{}
	err := s.repo.db.WithContext(ctx).Table("skill_tags").Where("school=? AND enabled", school).Order("name").Pluck("name", &names).Error
	return names, err
}

func (s Service) Cards(ctx context.Context, school string, user int64, f Filter) ([]Card, error) {
	if f.ID < 0 || f.Before < 0 || f.Min < 0 || f.Max < 0 || f.Max != 0 && f.Max < f.Min || f.Credit < 0 || f.Credit > 100 {
		return nil, ErrInput
	}
	return s.repo.cards(ctx, school, user, f)
}

func (s Service) Change(ctx context.Context, school string, user int64, key string, in Change) (Result, error) {
	var out Result
	in.Title = strings.TrimSpace(in.Title)
	in.Content = strings.TrimSpace(in.Content)
	if !keyFormat.MatchString(key) || in.ID < 0 || in.Version < 0 || (in.Version == 0) != (in.ID == 0) || in.Hide && in.ID == 0 {
		return out, ErrInput
	}
	if !in.Hide {
		if in.Title == "" || utf8.RuneCountInString(in.Title) > 60 || in.Content == "" || utf8.RuneCountInString(in.Content) > 500 || strings.ContainsRune(in.Title+in.Content+in.Tag+in.Building, 0) || in.PriceFen <= 0 || in.PriceFen > wallet.MaxFen || len(in.Slots) == 0 {
			return out, ErrInput
		}
		sort.Slice(in.Slots, func(i, j int) bool { return in.Slots[i].Start.Before(in.Slots[j].Start) })
		for i := range in.Slots {
			slot := &in.Slots[i]
			slot.Start = slot.Start.UTC().Truncate(time.Microsecond)
			slot.End = slot.End.UTC().Truncate(time.Microsecond)
			if !slot.End.After(slot.Start) || i > 0 && slot.Start.Before(in.Slots[i-1].End) {
				return out, ErrInput
			}
		}
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		out, err = request.Once(tx, request.Key{School: school, ActorID: user, Action: "skill-card", RequestID: key}, in, func() (Result, error) {
			if !in.Hide && !in.Slots[0].Start.After(time.Now()) {
				return Result{}, ErrInput
			}
			return (repository{tx}).change(school, user, in)
		})
		return err
	})
	return out, err
}
