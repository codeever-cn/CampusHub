package credit

import (
	"campushub/internal/message"
	"context"
	"gorm.io/gorm"
	"time"
)

type Event struct {
	ID          int64     `json:"id,string"`
	OrderID     int64     `json:"orderId,string"`
	Kind        string    `json:"kind"`
	Previous    int       `json:"previous"`
	Score       int       `json:"score"`
	Stars       int       `json:"stars,omitempty"`
	Text        string    `json:"text,omitempty"`
	RuleVersion int       `json:"ruleVersion"`
	CreatedAt   time.Time `json:"createdAt"`
}
type Summary struct {
	Score int     `json:"score"`
	Items []Event `json:"items"`
}

func History(ctx context.Context, db *gorm.DB, school string, user, before, id int64) (Summary, error) {
	out := Summary{Items: []Event{}}
	db = db.WithContext(ctx)
	err := db.Raw("SELECT coalesce((SELECT score FROM credit_scores WHERE school=? AND account_id=?),80)", school, user).Scan(&out.Score).Error
	if err != nil {
		return out, err
	}
	q := db.Table("credit_events e").Joins("LEFT JOIN reviews r ON e.kind='review' AND r.school=e.school AND r.id=e.source_id AND r.recipient_id=e.account_id").Where("e.school=? AND e.account_id=?", school, user)
	if id > 0 {
		q = q.Where("e.id=?", id)
	}
	if before > 0 {
		q = q.Where("e.id<?", before)
	}
	err = q.Select("e.id,e.order_id,e.previous,e.score,e.kind,e.created_at,e.rule_version,r.stars,r.body AS text").Order("e.id DESC").Limit(50).Scan(&out.Items).Error
	return out, err
}

// 调用方已锁定订单，信用、通知与订单共用事务。双方按固定顺序加锁。
func Outcome(tx *gorm.DB, school string, order, payer, provider, caseID int64, responsibility string) error {
	kind, delta, source := "completion", 1, order
	if caseID > 0 {
		kind, delta, source = "violation", -5, caseID
		switch responsibility {
		case "payer":
			provider = 0
		case "provider":
			payer = 0
		case "both":
		default:
			return nil
		}
	}
	for _, user := range []int64{min(payer, provider), max(payer, provider)} {
		if user != 0 {
			if err := apply(tx, school, user, order, source, kind, delta); err != nil {
				return err
			}
		}
	}
	return nil
}

func Rating(tx *gorm.DB, school string, user, order, review int64, stars int) error {
	delta := 0
	if stars >= 4 {
		delta = 1
	} else if stars <= 2 {
		delta = -1
	}
	return apply(tx, school, user, order, review, "review", delta)
}

func apply(tx *gorm.DB, school string, user, order, source int64, kind string, delta int) error {
	if err := tx.Exec("INSERT INTO credit_scores(school,account_id) VALUES (?,?) ON CONFLICT DO NOTHING", school, user).Error; err != nil {
		return err
	}
	var score int
	if err := tx.Raw("SELECT score FROM credit_scores WHERE school=? AND account_id=? FOR UPDATE", school, user).Scan(&score).Error; err != nil {
		return err
	}
	next := min(100, max(0, score+delta))
	var event int64
	res := tx.Raw(`INSERT INTO credit_events(school,account_id,order_id,kind,source_id,previous,score)
 VALUES(?,?,?,?,?,?,?) ON CONFLICT DO NOTHING RETURNING id`, school, user, order, kind, source, score, next).Scan(&event)
	if res.Error != nil || res.RowsAffected == 0 {
		return res.Error
	}
	if err := tx.Exec("UPDATE credit_scores SET score=? WHERE school=? AND account_id=?", next, school, user).Error; err != nil {
		return err
	}
	return message.Notify(tx, school, user, kind, "credit", event)
}
