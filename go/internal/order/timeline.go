package order

import (
	"context"
	"time"
)

type Milestone struct {
	Version   int       `json:"version"`
	State     string    `json:"state"`
	Kind      string    `json:"kind"`
	ByMe      bool      `json:"byMe"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s Service) Timeline(ctx context.Context, a Actor, id int64, before int) ([]Milestone, error) {
	if id <= 0 || before < 0 {
		return nil, ErrInput
	}
	return s.repo.timeline(ctx, a, id, before)
}

func (r repository) timeline(ctx context.Context, a Actor, id int64, before int) ([]Milestone, error) {
	db := r.db.WithContext(ctx)
	var exists bool
	if err := db.Raw("SELECT EXISTS(SELECT 1 FROM orders WHERE school=? AND id=? AND ? IN(payer_id,provider_id))", a.School, id, a.ID).Scan(&exists).Error; err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrMissing
	}
	// 旧事件只有状态。本人收到过的业务通知可补充取货、改约等同状态动作。
	items := []Milestone{}
	q := db.Table("order_events e").Joins("JOIN orders o ON o.id=e.order_id").
		Joins("LEFT JOIN notifications n ON n.school=o.school AND n.account_id=? AND n.event_key='order:'||o.id||':'||e.version", a.ID).
		Where("o.school=? AND o.id=? AND ? IN(o.payer_id,o.provider_id)", a.School, id, a.ID)
	if before > 0 {
		q = q.Where("e.version<?", before)
	}
	err := q.Select("e.version,e.state,coalesce(n.kind,e.state) AS kind,coalesce(e.actor_id=?,false) AS by_me,e.created_at", a.ID).Order("e.version DESC").Limit(50).Scan(&items).Error
	return items, err
}
