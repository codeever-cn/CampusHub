package order

import (
	"campushub/internal/promotion"
	"campushub/internal/wallet"
	"context"
	"gorm.io/gorm"
	"time"
)

type Booking struct {
	QuoteID string    `json:"quoteId,omitempty"`
	SkillID int64     `json:"skillId,string"`
	Version int       `json:"version"`
	Start   time.Time `json:"start"`
}
type offer struct {
	ProviderID, PriceFen       int64
	Title, Content, Tag, Place string
	EndsAt                     time.Time
}

func (s Service) Book(ctx context.Context, a Actor, key string, in Booking) (Result, error) {
	if in.SkillID <= 0 || in.Version <= 0 || in.Start.IsZero() {
		return Result{}, ErrInput
	}
	return s.write(ctx, a, key, "booking", in, func(r repository) (Result, error) {
		card, err := r.offer(a, in)
		if err != nil {
			return Result{}, err
		}
		if card.ProviderID == a.ID {
			return Result{}, ErrForbidden
		}
		if err = r.eligible(a); err != nil {
			return Result{}, err
		}
		if err = r.eligible(Actor{a.School, card.ProviderID}); err != nil {
			return Result{}, err
		}
		out, err := r.book(a, in, card)
		if err != nil {
			return Result{}, err
		}
		q, err := promotion.Redeem(r.db, a.buyer(), out.ID, card.PriceFen, promotion.Subject{Kind: "skill", ID: in.SkillID, Version: in.Version}, in.QuoteID)
		if err != nil {
			return Result{}, err
		}
		if err = wallet.Freeze(r.db, a.owner(), out.ID, q.PayableFen); err != nil {
			if err == wallet.ErrLimit {
				balance, e := wallet.NewService(r.db).Balance(ctx, a.owner())
				if e != nil {
					return Result{}, e
				}
				return Result{}, Shortfall{q.PayableFen - balance.AvailableFen}
			}
			return Result{}, err
		}
		return out, r.event(out, a.ID, "booking")
	})
}

func (r repository) offer(a Actor, in Booking) (offer, error) {
	var out offer
	res := r.db.Raw(`SELECT s.provider_id,s.price_fen,s.title,s.content,s.tag,t.ends_at,c.name||' · '||b.area||' · '||b.name AS place
 FROM skills s JOIN skill_slots t ON s.school=t.school AND s.id=t.skill_id
 JOIN buildings b ON s.school=b.school AND s.building=b.code
 JOIN campuses c ON c.school=b.school AND c.code=b.campus_code
 WHERE s.school=? AND s.id=? AND s.version=? AND s.active AND b.enabled AND c.enabled AND t.starts_at=? AND t.starts_at>clock_timestamp() FOR SHARE OF s,b,c`, a.School, in.SkillID, in.Version, in.Start).Scan(&out)
	if res.Error == nil && res.RowsAffected == 0 {
		return out, ErrConflict
	}
	return out, res.Error
}

func (r repository) book(a Actor, in Booking, c offer) (Result, error) {
	var out Result
	err := r.db.Raw("INSERT INTO orders(school,payer_id,provider_id,deadline,amount_fen) VALUES (?,?,?,?,?) RETURNING id,state,version", a.School, a.ID, c.ProviderID, in.Start, c.PriceFen).Scan(&out).Error
	if err != nil {
		return out, err
	}
	err = r.db.Exec(`INSERT INTO bookings(school,order_id,skill_id,skill_version,title,content,tag,place,starts_at,ends_at)
 VALUES(?,?,?,?,?,?,?,?,?,?)`, a.School, out.ID, in.SkillID, in.Version, c.Title, c.Content, c.Tag, c.Place, in.Start, c.EndsAt).Error
	if err != nil {
		return out, err
	}
	return out, r.terms(a, out.ID, 1, in.Start, c.EndsAt, true)
}

// CancelPending 由技能卡下架事务调用，卡片先加锁，再逐笔复核待接状态。
func CancelPending(tx *gorm.DB, school string, user, card int64) error {
	r := repository{tx}
	var ids []int64
	if err := tx.Raw(`SELECT o.id FROM orders o JOIN bookings b ON b.order_id=o.id
 WHERE o.school=? AND b.skill_id=? AND o.provider_id=? AND o.state='open' ORDER BY o.payer_id,o.id FOR UPDATE OF o`, school, card, user).Scan(&ids).Error; err != nil {
		return err
	}
	for _, id := range ids {
		row, err := r.lock(school, id)
		if err != nil {
			return err
		}
		if err = wallet.Release(tx, wallet.Owner{School: school, ID: row.PayerID}, id, row.AmountFen); err != nil {
			return err
		}
		row.State = "cancelled"
		if _, err = r.save(row, user, false); err != nil {
			return err
		}
	}
	return nil
}

func (r repository) terms(a Actor, id int64, version int, start, end time.Time, accepted bool) error {
	return r.db.Exec("INSERT INTO booking_terms(school,order_id,version,author_id,starts_at,ends_at,accepted) VALUES(?,?,?,?,?,?,?)", a.School, id, version, a.ID, start, end, accepted).Error
}

func (r repository) schedule(row record, a Actor, in Action) error {
	if !row.Booking || row.State != "active" && in.Action != "accept" {
		return ErrConflict
	}
	if in.Action == "dismiss" {
		var actor int64
		if err := r.db.Raw("SELECT author_id FROM booking_terms WHERE order_id=? AND version=? AND NOT accepted", row.ID, row.Version).Scan(&actor).Error; err != nil {
			return err
		}
		if actor == 0 {
			return ErrConflict
		}
		return nil
	}
	var ids []int64
	// 锁定双方账号后用新的查询快照检查排期，避免两个服务同时被接受。
	if err := r.db.Raw(`SELECT id FROM accounts WHERE school=? AND id IN (?,?) AND verified_at IS NOT NULL AND NOT must_change_password
 AND (restricted_until IS NULL OR restricted_until<=now()) ORDER BY id FOR NO KEY UPDATE`, row.School, row.PayerID, row.ProviderID).Scan(&ids).Error; err != nil {
		return err
	}
	if len(ids) != 2 {
		return ErrForbidden
	}
	var term struct {
		AuthorID         int64
		StartsAt, EndsAt time.Time
	}
	switch in.Action {
	case "reschedule":
		if !in.Start.After(time.Now()) || !in.End.After(in.Start) {
			return ErrInput
		}
		return r.terms(a, row.ID, row.Version+1, in.Start, in.End, false)
	case "accept":
		if err := r.db.Raw("SELECT starts_at,ends_at FROM bookings WHERE order_id=?", row.ID).Scan(&term).Error; err != nil {
			return err
		}
	case "approve":
		if err := r.db.Raw("SELECT author_id,starts_at,ends_at FROM booking_terms WHERE order_id=? AND version=? AND NOT accepted", row.ID, row.Version).Scan(&term).Error; err != nil {
			return err
		}
		if term.AuthorID == a.ID {
			return ErrForbidden
		}
	}
	if !term.StartsAt.After(time.Now()) {
		return ErrConflict
	}
	var clash bool
	if err := r.db.Raw(`SELECT EXISTS(SELECT FROM bookings b JOIN orders o ON o.id=b.order_id
 WHERE o.school=? AND o.id<>? AND o.state IN ('active','submitted','disputed','cancelling','completed')
 AND (o.provider_id IN (?,?) OR o.payer_id IN (?,?)) AND b.starts_at<? AND b.ends_at>?)`,
		row.School, row.ID, row.ProviderID, row.PayerID, row.ProviderID, row.PayerID, term.EndsAt, term.StartsAt).Scan(&clash).Error; err != nil {
		return err
	}
	if clash {
		return ErrConflict
	}
	if in.Action == "approve" {
		if err := r.db.Exec("UPDATE bookings SET starts_at=?,ends_at=? WHERE order_id=?", term.StartsAt, term.EndsAt, row.ID).Error; err != nil {
			return err
		}
		return r.db.Exec("UPDATE booking_terms SET accepted=true WHERE order_id=? AND version=?", row.ID, row.Version).Error
	}
	return nil
}
