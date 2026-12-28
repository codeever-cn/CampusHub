package order

import (
	"campushub/internal/credit"
	"campushub/internal/request"
	"context"
	"gorm.io/gorm"
	"strings"
	"unicode/utf8"
)

type Review struct {
	Stars int    `json:"stars"`
	Text  string `json:"text"`
}
type Receipt struct {
	ID int64 `json:"id,string"`
}

func (s Service) Review(ctx context.Context, a Actor, key string, id int64, in Review) (Receipt, error) {
	var out Receipt
	in.Text = strings.TrimSpace(in.Text)
	if !validKey.MatchString(key) || id <= 0 || in.Stars < 1 || in.Stars > 5 || utf8.RuneCountInString(in.Text) > 500 || strings.ContainsRune(in.Text, 0) {
		return out, ErrInput
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		out, err = request.Once(tx, request.Key{School: a.School, ActorID: a.ID, Action: "review", RequestID: key}, struct {
			OrderID int64
			Review
		}{id, in}, func() (Receipt, error) {
			r := repository{tx}
			row, err := r.lock(a.School, id)
			if err != nil {
				return Receipt{}, err
			}
			target := row.ProviderID
			if a.ID == row.ProviderID {
				target = row.PayerID
			} else if a.ID != row.PayerID {
				return Receipt{}, ErrMissing
			}
			if row.State != "completed" {
				return Receipt{}, ErrConflict
			}
			result, err := r.review(row, a, target, in)
			if err != nil {
				return Receipt{}, err
			}
			return result, credit.Rating(tx, a.School, target, id, result.ID, in.Stars)
		})
		return err
	})
	return out, err
}
func (r repository) review(row record, a Actor, target int64, in Review) (Receipt, error) {
	var out Receipt
	res := r.db.Raw(`INSERT INTO reviews(school,order_id,reviewer_id,recipient_id,stars,body)
 SELECT ?,?,?,?,?,? FROM order_events WHERE order_id=? AND version=? AND state='completed'
 AND created_at+interval '168 hours'>clock_timestamp() ON CONFLICT DO NOTHING RETURNING id`,
		a.School, row.ID, a.ID, target, in.Stars, in.Text, row.ID, row.Version).Scan(&out)
	if res.Error == nil && res.RowsAffected == 0 {
		return out, ErrConflict
	}
	return out, res.Error
}
