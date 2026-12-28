package skill

import (
	"campushub/internal/order"
	"context"
)

func (r repository) cards(ctx context.Context, school string, user int64, f Filter) ([]Card, error) {
	rows := []Card{}
	q := r.db.WithContext(ctx).Table("skills s").
		Joins("JOIN accounts a ON a.school=s.school AND a.id=s.provider_id").
		Joins("LEFT JOIN profiles p ON p.school=s.school AND p.account_id=s.provider_id").
		Joins("LEFT JOIN credit_scores cr ON cr.school=s.school AND cr.account_id=s.provider_id").
		Joins("LEFT JOIN buildings b ON b.school=s.school AND b.code=s.building").
		Joins("LEFT JOIN campuses c ON c.school=b.school AND c.code=b.campus_code").
		Joins("LEFT JOIN favorites fav ON fav.school=s.school AND fav.skill_id=s.id AND fav.owner_id=?", user).
		Where("s.school=?", school)
	if f.Mine {
		q = q.Where("s.provider_id=?", user)
	} else {
		q = q.Where(`s.active AND a.verified_at IS NOT NULL AND NOT a.must_change_password AND (a.restricted_until IS NULL OR a.restricted_until<=now())
 AND b.enabled AND c.enabled AND EXISTS(SELECT FROM skill_slots t WHERE t.school=s.school AND t.skill_id=s.id AND t.starts_at>now())`)
	}
	if f.ID > 0 {
		q = q.Where("s.id=?", f.ID)
	}
	if f.Before > 0 {
		q = q.Where("s.id<?", f.Before)
	}
	if f.Tag != "" {
		q = q.Where("s.tag=?", f.Tag)
	}
	if f.Search != "" {
		q = q.Where("strpos(s.title,?)>0", f.Search)
	}
	if f.Campus != "" {
		q = q.Where("c.code=?", f.Campus)
	}
	if f.Building != "" {
		q = q.Where("b.code=?", f.Building)
	}
	if f.Area != "" {
		q = q.Where("b.area=?", f.Area)
	}
	if f.Min > 0 {
		q = q.Where("s.price_fen>=?", f.Min)
	}
	if f.Max > 0 {
		q = q.Where("s.price_fen<=?", f.Max)
	}
	if f.Credit > 0 {
		q = q.Where("coalesce(cr.score,80)>=?", f.Credit)
	}
	if f.At != nil {
		q = q.Where("EXISTS(SELECT FROM skill_slots t WHERE t.school=s.school AND t.skill_id=s.id AND t.starts_at>now() AND t.starts_at<=? AND t.ends_at>?)", f.At, f.At)
	}
	err := q.Select(`s.id,s.title,s.active,s.locked,s.version,s.price_fen,s.tag,s.content,s.building,c.code AS campus,b.area,b.name AS place,
 p.nickname,coalesce(cr.score,80) AS credit,s.provider_id=? AS mine,fav.skill_id IS NOT NULL AS saved,
 coalesce((SELECT json_agg(json_build_object('start',t.starts_at,'end',t.ends_at) ORDER BY t.starts_at)
 FROM skill_slots t WHERE t.school=s.school AND t.skill_id=s.id AND t.starts_at>now()),'[]') AS slots`, user).Order("s.id DESC").Limit(50).Scan(&rows).Error
	return rows, err
}

func (r repository) checkArchive(school string, id int64) error {
	var removed bool
	if err := r.db.Raw("SELECT EXISTS(SELECT FROM admin_trash WHERE school=? AND kind='skill' AND target_id=?)", school, id).Scan(&removed).Error; err != nil {
		return err
	}
	if removed {
		return ErrUnavailable
	}
	return nil
}

func (r repository) change(school string, user int64, in Change) (Result, error) {
	var out Result
	if in.ID > 0 {
		if err := r.db.Raw("SELECT id,version,active,locked FROM skills WHERE school=? AND id=? AND provider_id=? FOR UPDATE", school, in.ID, user).Scan(&out).Error; err != nil {
			return out, err
		}
		if out.ID == 0 {
			return out, ErrUnavailable
		}
		if err := r.checkArchive(school, in.ID); err != nil {
			return out, err
		}
		if out.Locked {
			return out, ErrForbidden
		}
		if out.Version != in.Version || in.Hide && !out.Active {
			return out, ErrConflict
		}
	}
	if in.Hide {
		err := r.db.Raw("UPDATE skills SET active=false,version=version+1 WHERE school=? AND id=? RETURNING id,version,active", school, in.ID).Scan(&out).Error
		if err == nil {
			err = order.CancelPending(r.db, school, user, in.ID)
		}
		return out, err
	}
	var eligible int64
	if err := r.db.Raw("SELECT id FROM accounts WHERE school=? AND id=? AND role='student' AND verified_at IS NOT NULL AND NOT must_change_password AND (restricted_until IS NULL OR restricted_until<=now()) FOR SHARE", school, user).Scan(&eligible).Error; err != nil {
		return out, err
	}
	if eligible == 0 {
		return out, ErrForbidden
	}
	var building string
	err := r.db.Raw(`SELECT b.code FROM buildings b JOIN campuses c ON c.school=b.school AND c.code=b.campus_code
 JOIN skill_tags t ON t.school=b.school WHERE b.school=? AND b.code=? AND t.name=? AND t.enabled AND b.enabled AND c.enabled FOR SHARE`, school, in.Building, in.Tag).Scan(&building).Error
	if err != nil {
		return out, err
	}
	if building == "" {
		return out, ErrInput
	}
	if in.ID == 0 {
		err = r.db.Raw(`INSERT INTO skills(school,provider_id,title,content,price_fen,tag,building)
 VALUES(?,?,?,?,?,?,?) RETURNING id,version,active`, school, user, in.Title, in.Content, in.PriceFen, in.Tag, in.Building).Scan(&out).Error
	} else {
		err = r.db.Raw(`UPDATE skills SET title=?,content=?,price_fen=?,tag=?,building=?,active=true,version=version+1
 WHERE school=? AND id=? RETURNING id,version,active`, in.Title, in.Content, in.PriceFen, in.Tag, in.Building, school, in.ID).Scan(&out).Error
		if err == nil {
			err = r.db.Exec("DELETE FROM skill_slots WHERE school=? AND skill_id=?", school, in.ID).Error
		}
	}
	if err != nil {
		return out, err
	}
	for _, slot := range in.Slots {
		if err = r.db.Exec("INSERT INTO skill_slots(school,skill_id,starts_at,ends_at) VALUES(?,?,?,?)", school, out.ID, slot.Start, slot.End).Error; err != nil {
			return out, err
		}
	}
	return out, nil
}
