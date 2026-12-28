package market

import "context"

func (r repository) list(ctx context.Context, a Actor, f Filter, moderator bool) ([]Post, error) {
	rows := []Post{}
	q := r.db.WithContext(ctx).Table("posts p").Where("p.school=?", a.School).
		Joins("JOIN accounts u ON u.school=p.school AND u.id=p.author_id").
		Joins("LEFT JOIN profiles pr ON pr.school=p.school AND pr.account_id=p.author_id").
		Joins("LEFT JOIN campuses c ON c.school=p.school AND c.code=p.campus")
	cols := `p.id,p.version,p.visible,p.kind,p.body,p.title,p.condition,p.campus,c.name AS campus_name,p.price_fen,p.meet,p.pickup,p.origin,
 CASE WHEN p.kind='item' THEN p.stock ELSE '' END AS stock,pr.nickname,p.author_id=? AS mine,p.created_at`
	if moderator {
		q = q.Where("NOT EXISTS (SELECT FROM admin_trash x WHERE x.school=p.school AND x.kind='post' AND x.target_id=p.id)").Joins("LEFT JOIN post_removals l ON l.school=p.school AND l.post_id=p.id")
		cols += ",l.reason,l.actor_id,l.created_at AS changed_at"
	} else if f.Mine {
		q = q.Where("p.author_id=?", a.ID)
	} else {
		q = q.Where("p.visible AND (p.kind='talk' OR (c.enabled AND (u.restricted_until IS NULL OR u.restricted_until<=now())))")
	}
	if f.Kind != "" {
		q = q.Where("p.kind=?", f.Kind)
	}
	if f.Campus != "" {
		q = q.Where("p.campus=?", f.Campus)
	}
	if f.ID > 0 {
		q = q.Where("p.id=?", f.ID)
	}
	if f.Before > 0 {
		q = q.Where("p.id<?", f.Before)
	}
	switch f.State {
	case "visible", "hidden":
		q = q.Where("p.visible=?", f.State == "visible")
	case "available", "reserved", "sold":
		q = q.Where("p.kind='item' AND p.stock=?", f.State)
	}
	err := q.Select(cols, a.ID).Order("p.id DESC").Limit(50).Scan(&rows).Error
	return rows, err
}

func (r repository) publish(a Actor, d Draft) (Result, error) {
	var out Result
	var user int64
	if err := r.db.Raw(`SELECT id FROM accounts WHERE school=? AND id=? AND role='student' AND verified_at IS NOT NULL
 AND NOT must_change_password AND (restricted_until IS NULL OR restricted_until<=now()) FOR SHARE`, a.School, a.ID).Scan(&user).Error; err != nil {
		return out, err
	}
	if user == 0 {
		return out, ErrForbidden
	}
	if d.Kind == "item" {
		var campus string
		if err := r.db.Raw("SELECT code FROM campuses WHERE school=? AND code=? AND enabled FOR SHARE", a.School, d.Campus).Scan(&campus).Error; err != nil {
			return out, err
		}
		if d.Origin != "" {
			var found string
			if err := r.db.Raw("SELECT code FROM buildings WHERE school=? AND campus_code=? AND code=? AND enabled FOR SHARE", a.School, d.Campus, d.Origin).Scan(&found).Error; err != nil {
				return out, err
			}
			if found == "" {
				return out, ErrInput
			}
		}
		if campus == "" {
			return out, ErrInput
		}
	}
	err := r.db.Raw(`INSERT INTO posts(school,author_id,kind,body,title,condition,campus,price_fen,meet,pickup,origin)
 VALUES(?,?,?,?,?,?,NULLIF(?,''),?,?,?,NULLIF(?,'')) RETURNING id,visible,version`, a.School, a.ID, d.Kind, d.Body, d.Title, d.Condition, d.Campus, d.PriceFen, d.Meet, d.Pickup, d.Origin).Scan(&out).Error
	return out, err
}

func (r repository) hide(a Actor, in Removal, moderator bool) (Result, error) {
	var out Result
	err := r.db.Raw("SELECT id,visible,version FROM posts WHERE school=? AND id=? AND (? OR author_id=?) FOR UPDATE", a.School, in.ID, moderator, a.ID).Scan(&out).Error
	if err != nil {
		return out, err
	}
	if out.ID == 0 {
		return out, ErrMissing
	}
	if !out.Visible || out.Version != in.Version {
		return out, ErrConflict
	}
	err = r.db.Raw("UPDATE posts SET visible=false,version=version+1 WHERE school=? AND id=? RETURNING id,visible,version", a.School, in.ID).Scan(&out).Error
	if err != nil {
		return out, err
	}
	err = r.db.Exec("INSERT INTO post_removals(school,post_id,actor_id,version,reason) VALUES(?,?,?,?,?)", a.School, in.ID, a.ID, out.Version, in.Reason).Error
	return out, err
}
