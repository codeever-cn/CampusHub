package promotion

import (
	"campushub/internal/request"
	"context"
)

func (r repository) create(a Actor, d Draft) (Result, error) {
	var out Result
	err := r.db.Raw(`INSERT INTO campaigns(school,campus,title,body,scope,position,starts_at,ends_at,threshold_fen,value_fen,quota,per_user,cover)
 SELECT school,code,?,?,?,?,?,?,?,?,?,?,? FROM campuses WHERE school=? AND code=? AND enabled RETURNING id,version`, d.Title, d.Body, d.Scope, d.Position, d.Start, d.End, d.ThresholdFen, d.ValueFen, d.Quota, d.PerUser, d.Cover, a.School, d.Campus).Scan(&out).Error
	if err != nil {
		return out, err
	}
	if out.ID == 0 {
		return out, ErrInput
	}
	return out, r.log(a, out, d.Reason)
}
func (r repository) update(a Actor, id int64, d Change) (Result, error) {
	var out Result
	err := r.db.Raw("UPDATE campaigns SET position=?,enabled=?,cover=coalesce(nullif(?,''),cover),version=version+1 WHERE school=? AND id=? AND version=? AND NOT EXISTS (SELECT FROM admin_trash x WHERE x.school=campaigns.school AND x.kind='campaign' AND x.target_id=campaigns.id) RETURNING id,version", d.Position, *d.Enabled, d.Cover, a.School, id, d.Version).Scan(&out).Error
	if err != nil {
		return out, err
	}
	if out.ID == 0 {
		return out, request.ErrConflict
	}
	return out, r.log(a, out, d.Reason)
}
func (r repository) log(a Actor, c Result, reason string) error {
	return r.db.Exec("INSERT INTO campaign_events(school,campaign_id,actor_id,version,position,enabled,reason) SELECT school,id,?,version,position,enabled,? FROM campaigns WHERE school=? AND id=?", a.ID, reason, a.School, c.ID).Error
}
func (r repository) lockRule(a Actor, id int64) (Banner, error) {
	var c Banner
	err := r.db.Raw(`SELECT b.id,b.per_user,b.quota FROM campaigns b JOIN campuses p ON p.school=b.school AND p.code=b.campus
 WHERE b.school=? AND b.id=? AND b.scope<>'activity' AND b.enabled AND p.enabled AND b.starts_at<=clock_timestamp() AND b.ends_at>clock_timestamp() FOR UPDATE OF b`, a.School, id).Scan(&c).Error
	if err != nil {
		return c, err
	}
	if c.ID == 0 {
		return c, ErrExpired
	}
	// 取得行锁后使用新快照统计，排除并发超发。
	err = r.db.Raw("SELECT count(*) AS claimed,count(*) FILTER(WHERE owner_id=?) AS mine FROM coupons WHERE school=? AND campaign_id=?", a.ID, a.School, id).Row().Scan(&c.Claimed, &c.Mine)
	return c, err
}
func (r repository) issue(a Actor, id int64) (Result, error) {
	var out Result
	err := r.db.Raw("INSERT INTO coupons(school,campaign_id,owner_id) SELECT school,id,? FROM campaigns WHERE school=? AND id=? AND enabled AND ends_at>clock_timestamp() RETURNING id", a.ID, a.School, id).Scan(&out).Error
	if err == nil && out.ID == 0 {
		err = ErrExpired
	}
	return out, err
}
func (s Service) List(ctx context.Context, a Actor, campus string, id int64, admin bool) ([]Banner, error) {
	items := []Banner{}
	if id < 0 || !admin && campus == "" && id == 0 {
		return items, ErrInput
	}
	q := s.repo.db.WithContext(ctx).Table("campaigns b").Joins("JOIN campuses p ON b.school=p.school AND b.campus=p.code").Where("b.school=? AND NOT EXISTS (SELECT FROM admin_trash x WHERE x.school=b.school AND x.kind='campaign' AND x.target_id=b.id)", a.School)
	if id > 0 {
		q = q.Where("b.id=?", id)
	}
	if !admin {
		q = q.Where("b.enabled AND p.enabled AND b.starts_at<=now() AND b.ends_at>now()")
	}
	if campus != "" {
		q = q.Where("b.campus=?", campus)
	}
	extra := ""
	if admin {
		extra = `(SELECT count(*) FROM coupons WHERE campaign_id=b.id AND order_id IS NOT NULL) AS used,
 (SELECT coalesce(sum(s.amount_fen),0) FROM coupons c JOIN subsidies s ON s.order_id=c.order_id AND NOT s.reversal WHERE c.campaign_id=b.id) AS subsidy_fen,`
	}
	err := q.Select(extra+`b.id,b.version,coalesce(nullif(b.cover,''),'lake') AS cover,b.campus,b.title,b.body,b.scope,b.position,b.starts_at AS start,b.ends_at AS "end",b.threshold_fen,b.value_fen,b.quota,b.per_user,b.enabled,
 (SELECT count(*) FROM coupons WHERE campaign_id=b.id) AS claimed,(SELECT count(*) FROM coupons WHERE campaign_id=b.id AND owner_id=?) AS mine`, a.ID).Order("b.position,b.id DESC").Limit(100).Scan(&items).Error
	return items, err
}
func (s Service) Coupons(ctx context.Context, a Actor) ([]Coupon, error) {
	rows := []Coupon{}
	err := s.repo.db.WithContext(ctx).Raw(`SELECT u.id,b.title,b.campus,b.scope,b.ends_at AS "end",b.threshold_fen,b.value_fen,
 CASE WHEN u.order_id IS NOT NULL THEN 'used' WHEN b.ends_at<=now() THEN 'expired' ELSE 'available' END AS state
 FROM coupons u JOIN campaigns b ON b.id=u.campaign_id WHERE u.school=? AND u.owner_id=? ORDER BY u.id DESC LIMIT 100`, a.School, a.ID).Scan(&rows).Error
	return rows, err
}
func (s Service) History(ctx context.Context, a Actor, order int64) ([]Entry, error) {
	rows := []Entry{}
	if order < 0 {
		return nil, ErrInput
	}
	q := s.repo.db.WithContext(ctx).Table("coupons u").Joins("LEFT JOIN subsidies s ON s.coupon_id=u.id").Where("u.school=?", a.School)
	if order > 0 {
		q = q.Where("s.order_id=?", order)
	}
	err := q.Select("u.id AS coupon_id,u.campaign_id,u.claimed_at,s.order_id,s.amount_fen,s.reversal,s.created_at").Order("coalesce(s.created_at,u.claimed_at) DESC,u.id DESC").Limit(100).Scan(&rows).Error
	return rows, err
}
