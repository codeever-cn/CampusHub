package skill

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"campushub/internal/request"
	"gorm.io/gorm"
)

type Moderation struct {
	Release bool   `json:"release"`
	ID      int64  `json:"id,string"`
	Version int    `json:"version"`
	Reason  string `json:"reason"`
}
type Query struct {
	ID     int64  `form:"id"`
	Before int64  `form:"before"`
	Tag    string `form:"tag"`
	State  string `form:"state"`
}
type Listing struct {
	Result
	Title      string     `json:"title"`
	Content    string     `json:"content"`
	Tag        string     `json:"tag"`
	PriceFen   int64      `json:"priceFen"`
	ProviderID int64      `json:"providerId,string"`
	ActorID    int64      `json:"actorId,string,omitempty"`
	Reason     string     `json:"reason,omitempty"`
	ChangedAt  *time.Time `json:"changedAt,omitempty"`
}

func (s Service) Listings(ctx context.Context, school string, f Query) ([]Listing, error) {
	if f.ID < 0 || f.Before < 0 || f.State != "" && f.State != "active" && f.State != "hidden" {
		return nil, ErrInput
	}
	return s.repo.listings(ctx, school, f)
}
func (r repository) listings(ctx context.Context, school string, f Query) ([]Listing, error) {
	rows := []Listing{}
	q := r.db.WithContext(ctx).Table("skills s").Where("s.school=? AND NOT EXISTS (SELECT FROM admin_trash x WHERE x.school=s.school AND x.kind='skill' AND x.target_id=s.id)", school).
		Joins("LEFT JOIN LATERAL (SELECT reason,actor_id,created_at FROM skill_moderations WHERE school=s.school AND skill_id=s.id ORDER BY version DESC LIMIT 1) l ON true")
	if f.ID > 0 {
		q = q.Where("s.id=?", f.ID)
	}
	if f.Before > 0 {
		q = q.Where("s.id<?", f.Before)
	}
	if f.Tag != "" {
		q = q.Where("s.tag=?", f.Tag)
	}
	if f.State != "" {
		q = q.Where("s.active=?", f.State == "active")
	}
	err := q.Select("s.id,s.title,s.content,s.tag,s.price_fen,s.provider_id,s.active,s.locked,s.version,l.reason,l.actor_id,l.created_at AS changed_at").Order("s.id DESC").Limit(50).Scan(&rows).Error
	return rows, err
}
func (s Service) Moderate(ctx context.Context, school string, actor int64, key string, in Moderation) (Result, error) {
	var out Result
	in.Reason = strings.TrimSpace(in.Reason)
	if !keyFormat.MatchString(key) || in.ID <= 0 || in.Version <= 0 || in.Reason == "" || utf8.RuneCountInString(in.Reason) > 500 || strings.ContainsRune(in.Reason, 0) {
		return out, ErrInput
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		out, err = request.Once(tx, request.Key{School: school, ActorID: actor, Action: "skill.moderate", RequestID: key}, in, func() (Result, error) {
			return (repository{tx}).moderate(school, actor, in)
		})
		return err
	})
	return out, err
}

// WithdrawForArchive 在回收站事务内复用校方下架及待接预约解冻流程。
func WithdrawForArchive(tx *gorm.DB, school string, actor int64, in Moderation) error {
	in.Release = false
	_, err := (repository{tx}).moderate(school, actor, in)
	return err
}

func (r repository) moderate(school string, actor int64, in Moderation) (Result, error) {
	var owner int64
	if err := r.db.Raw("SELECT provider_id FROM skills WHERE school=? AND id=? FOR UPDATE", school, in.ID).Scan(&owner).Error; err != nil {
		return Result{}, err
	}
	if owner == 0 {
		return Result{}, ErrUnavailable
	}
	if err := r.checkArchive(school, in.ID); err != nil {
		return Result{}, err
	}
	var out Result
	if in.Release {
		res := r.db.Raw("UPDATE skills SET locked=false,version=version+1 WHERE school=? AND id=? AND version=? AND locked RETURNING id,active,version,locked", school, in.ID, in.Version).Scan(&out)
		if res.Error != nil {
			return Result{}, res.Error
		}
		if res.RowsAffected != 1 {
			return Result{}, ErrConflict
		}
	} else {
		var err error
		out, err = r.change(school, owner, Change{ID: in.ID, Version: in.Version, Hide: true})
		if err != nil {
			return Result{}, err
		}
		if err = r.db.Exec("UPDATE skills SET locked=true WHERE school=? AND id=?", school, in.ID).Error; err != nil {
			return Result{}, err
		}
		out.Locked = true
	}
	err := r.db.Exec("INSERT INTO skill_moderations(school,skill_id,version,actor_id,reason,released) VALUES (?,?,?,?,?,?)", school, in.ID, out.Version, actor, in.Reason, in.Release).Error
	return out, err
}
