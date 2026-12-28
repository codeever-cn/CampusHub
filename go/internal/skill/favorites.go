package skill

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

type Favorite struct {
	SkillID   int64  `json:"skillId,string"`
	Title     string `json:"title"`
	Available bool   `json:"available"`
}
type Service struct{ repo repository }
type repository struct{ db *gorm.DB }

func NewService(db *gorm.DB) Service { return Service{repository{db}} }

var ErrUnavailable = errors.New("skill_unavailable")

// 失效项只返回编号，仍允许原收藏人移除。
func (s Service) Favorites(ctx context.Context, school string, owner int64) ([]Favorite, error) {
	return s.repo.favorites(ctx, school, owner)
}
func (r repository) favorites(ctx context.Context, school string, owner int64) ([]Favorite, error) {
	items := []Favorite{}
	err := r.db.WithContext(ctx).Raw(`SELECT f.skill_id, s.active AS available, CASE WHEN s.active THEN s.title ELSE '' END AS title
 FROM favorites f JOIN skills s ON s.school=f.school AND s.id=f.skill_id
 WHERE f.school=? AND f.owner_id=? ORDER BY f.created_at DESC,f.skill_id DESC`, school, owner).Scan(&items).Error
	return items, err
}

func (s Service) SetFavorite(ctx context.Context, school string, owner, id int64, save bool) error {
	if !save {
		return s.repo.remove(ctx, school, owner, id)
	}
	return s.repo.save(ctx, school, owner, id)
}
func (r repository) remove(ctx context.Context, school string, owner, id int64) error {
	return r.db.WithContext(ctx).Exec("DELETE FROM favorites WHERE school=? AND owner_id=? AND skill_id=?", school, owner, id).Error
}
func (r repository) save(ctx context.Context, school string, owner, id int64) error {
	var accessible bool
	err := r.db.WithContext(ctx).Raw(`WITH target AS (
 SELECT school,id FROM skills WHERE school=? AND id=? AND active FOR SHARE
 ), saved AS (
 INSERT INTO favorites(school,owner_id,skill_id) SELECT school,?,id FROM target ON CONFLICT DO NOTHING
 ) SELECT EXISTS(SELECT FROM target)`, school, id, owner).Scan(&accessible).Error
	if err == nil && !accessible {
		return ErrUnavailable
	}
	return err
}
