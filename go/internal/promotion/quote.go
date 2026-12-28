package promotion

import (
	"campushub/internal/message"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"gorm.io/gorm"
	"time"
)

type Subject struct {
	Kind        string `json:"kind"`
	ID          int64  `json:"id,string,omitempty"`
	Version     int    `json:"version,omitempty"`
	Pickup      string `json:"pickup,omitempty"`
	AmountFen   int64  `json:"amountFen,omitempty"`
	DeliveryFen int64  `json:"deliveryFen,omitempty"`
}
type Quote struct {
	QuoteID     string     `json:"quoteId"`
	GrossFen    int64      `json:"grossFen"`
	DeliveryFen int64      `json:"deliveryFen"`
	DiscountFen int64      `json:"discountFen"`
	PayableFen  int64      `json:"payableFen"`
	CouponID    int64      `json:"couponId,string,omitempty"`
	End         *time.Time `json:"end,omitempty"`
}

func (s Service) Preview(ctx context.Context, a Actor, in Subject) (Quote, error) {
	return (repository{s.repo.db.WithContext(ctx)}).quote(a, in, false)
}

type product struct {
	Campus   string
	PriceFen int64
}

func (r repository) product(a Actor, in Subject, commit bool) (product, error) {
	var p product
	switch in.Kind {
	case "errand":
		if in.DeliveryFen != 0 || in.Pickup == "" || in.ID != 0 || in.Version != 0 || in.AmountFen <= 0 || in.AmountFen > maxFen {
			return p, ErrInput
		}
		err := r.db.Raw("SELECT campus_code AS campus FROM buildings WHERE school=? AND code=? AND enabled", a.School, in.Pickup).Scan(&p).Error
		p.PriceFen = in.AmountFen
		return p, err
	case "sale", "skill":
		if in.Pickup != "" || in.ID <= 0 || in.Version <= 0 || in.AmountFen != 0 || in.DeliveryFen < 0 {
			return p, ErrInput
		}
		if in.Kind == "skill" {
			if in.DeliveryFen != 0 {
				return p, ErrInput
			}
			err := r.db.Raw("SELECT b.campus_code AS campus,s.price_fen FROM skills s JOIN buildings b ON b.school=s.school AND b.code=s.building WHERE s.school=? AND s.id=? AND s.version=? AND s.provider_id<>? AND s.active AND b.enabled", a.School, in.ID, in.Version, a.ID).Scan(&p).Error
			return p, err
		}
		// 提交时 Reserve 已在同一事务中锁定商品并递增版本。
		state, v := "available", in.Version
		if commit {
			state, v = "reserved", v+1
		}
		err := r.db.Raw("SELECT campus,price_fen FROM posts WHERE school=? AND id=? AND version=? AND kind='item' AND stock=? AND author_id<>? AND visible AND (?::bigint=0 OR origin IS NOT NULL)", a.School, in.ID, v, state, a.ID, in.DeliveryFen).Scan(&p).Error
		return p, err
	default:
		return p, ErrInput
	}
}
func (r repository) quote(a Actor, in Subject, commit bool) (Quote, error) {
	var q Quote
	p, err := r.product(a, in, commit)
	if err != nil {
		return q, err
	}
	if p.Campus == "" {
		return q, ErrChanged
	}
	if in.DeliveryFen > maxFen-p.PriceFen {
		return q, ErrInput
	}
	// 先按实际可抵扣额排序，再按到期时间和实例编号决定同额券的优先级。
	sql := `SELECT u.id AS coupon_id,least(c.value_fen,?::bigint-1) AS discount_fen,c.ends_at AS "end"
 FROM coupons u JOIN campaigns c ON c.id=u.campaign_id
 WHERE u.school=? AND u.owner_id=? AND u.order_id IS NULL AND c.campus=? AND c.scope IN ('all',?)
 AND c.starts_at<=clock_timestamp() AND c.ends_at>clock_timestamp() AND c.threshold_fen<=? AND ?::bigint>1
 ORDER BY discount_fen DESC,c.ends_at,u.id LIMIT 1`
	if commit {
		sql += " FOR UPDATE OF u"
	}
	if err = r.db.Raw(sql, p.PriceFen, a.School, a.ID, p.Campus, in.Kind, p.PriceFen, p.PriceFen).Scan(&q).Error; err != nil {
		return q, err
	}
	q.GrossFen = p.PriceFen + in.DeliveryFen
	q.DeliveryFen = in.DeliveryFen
	q.PayableFen = q.GrossFen - q.DiscountFen
	data, err := json.Marshal([]any{a, in, p, q})
	if err != nil {
		return q, err
	}
	q.QuoteID = fmt.Sprintf("%x", sha256.Sum256(data))
	return q, nil
}

// Redeem 与下单共享事务。没有可用券时允许旧端原价下单，有优惠必须确认对应报价。
func Redeem(tx *gorm.DB, a Actor, order, gross int64, in Subject, quoteID string) (Quote, error) {
	r := repository{tx}
	q, err := r.quote(a, in, true)
	if err != nil {
		return q, err
	}
	if q.GrossFen != gross || quoteID != q.QuoteID && (q.CouponID != 0 || quoteID != "") {
		return q, ErrChanged
	}
	if q.CouponID == 0 {
		return q, nil
	}
	res := tx.Exec(`UPDATE coupons u SET order_id=? FROM campaigns b WHERE u.id=? AND u.school=? AND u.owner_id=? AND u.order_id IS NULL AND b.id=u.campaign_id AND b.ends_at>clock_timestamp()`, order, q.CouponID, a.School, a.ID)
	if res.Error != nil {
		return q, res.Error
	}
	if res.RowsAffected != 1 {
		return q, ErrChanged
	}
	if err = tx.Exec("INSERT INTO subsidies(school,order_id,coupon_id,owner_id,reversal,amount_fen) VALUES(?,?,?,?,false,?)", a.School, order, q.CouponID, a.ID, q.DiscountFen).Error; err != nil {
		return q, err
	}
	return q, message.Notify(tx, a.School, a.ID, "coupon_used", "order", order)
}

// Subsidy 仅按已核销记录提供补贴。取消时释放券并追加冲销，过期券由有效期过滤。
func Subsidy(tx *gorm.DB, a Actor, order int64, reverse bool) (int64, error) {
	var row struct{ CouponID, AmountFen int64 }
	if err := tx.Raw("SELECT coupon_id,amount_fen FROM subsidies WHERE school=? AND order_id=? AND owner_id=? AND NOT reversal", a.School, order, a.ID).Scan(&row).Error; err != nil {
		return 0, err
	}
	if row.CouponID == 0 || !reverse {
		return row.AmountFen, nil
	}
	res := tx.Exec("UPDATE coupons SET order_id=NULL WHERE school=? AND id=? AND owner_id=? AND order_id=?", a.School, row.CouponID, a.ID, order)
	if res.Error != nil {
		return 0, res.Error
	}
	if res.RowsAffected != 1 {
		return 0, ErrChanged
	}
	if err := tx.Exec("INSERT INTO subsidies(school,order_id,coupon_id,owner_id,reversal,amount_fen) VALUES(?,?,?,?,true,?)", a.School, order, row.CouponID, a.ID, row.AmountFen).Error; err != nil {
		return 0, err
	}
	return row.AmountFen, message.Notify(tx, a.School, a.ID, "coupon_reversed", "order", order)
}
