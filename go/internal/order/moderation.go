package order

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"campushub/internal/wallet"
)

type Moderation struct {
	ID      int64  `json:"id,string"`
	Version int    `json:"version"`
	Reason  string `json:"reason"`
}
type ModerationFilter struct {
	ID       int64  `form:"id"`
	Before   int64  `form:"before"`
	Category string `form:"category"`
	State    string `form:"state"`
}
type Task struct {
	Result
	Title      string     `json:"title"`
	Category   string     `json:"category"`
	AmountFen  int64      `json:"amountFen"`
	PayerID    int64      `json:"payerId,string"`
	ProviderID int64      `json:"providerId,string,omitempty"`
	Reason     string     `json:"reason,omitempty"`
	ActorID    int64      `json:"actorId,string,omitempty"`
	ChangedAt  *time.Time `json:"changedAt,omitempty"`
}

func (s Service) Tasks(ctx context.Context, a Actor, f ModerationFilter) ([]Task, error) {
	if f.ID < 0 || f.Before < 0 {
		return nil, ErrInput
	}
	switch f.Category {
	case "", "pickup", "buy", "other":
	default:
		return nil, ErrInput
	}
	switch f.State {
	case "", "open", "active", "submitted", "cancelling", "cancelled", "expired", "completed", "disputed":
	default:
		return nil, ErrInput
	}
	return s.repo.tasks(ctx, a.School, f)
}
func (r repository) tasks(ctx context.Context, school string, f ModerationFilter) ([]Task, error) {
	rows := []Task{}
	q := r.db.WithContext(ctx).Table("orders o").Joins("JOIN errands e ON e.school=o.school AND e.id=o.id").
		Joins("LEFT JOIN LATERAL (SELECT reason,actor_id,created_at FROM moderation_log WHERE school=o.school AND order_id=o.id ORDER BY version DESC LIMIT 1) l ON true").
		Where("o.school=? AND e.category<>'delivery' AND NOT EXISTS (SELECT FROM admin_trash x WHERE x.school=o.school AND x.kind='errand' AND x.target_id=o.id)", school)
	if f.ID > 0 {
		q = q.Where("o.id=?", f.ID)
	}
	if f.Before > 0 {
		q = q.Where("o.id<?", f.Before)
	}
	if f.Category != "" {
		q = q.Where("e.category=?", f.Category)
	}
	if f.State != "" {
		q = q.Where("o.state=?", f.State)
	}
	err := q.Select("o.id,o.version,o.state,e.category,e.title,o.amount_fen,o.payer_id,o.provider_id,l.reason,l.actor_id,l.created_at AS changed_at").Order("o.id DESC").Limit(50).Scan(&rows).Error
	return rows, err
}

func (r repository) pause(row *record, a Actor, in Action) error {
	if err := r.open(*row, a, in); err != nil {
		return err
	}
	if row.State != "cancelling" {
		row.ResumeState = row.State
	}
	row.CancelBy = 0
	row.State = "disputed"
	return nil
}

func (s Service) Moderate(ctx context.Context, a Actor, key string, in Moderation) (Result, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if in.ID <= 0 || in.Version <= 0 || in.Reason == "" || utf8.RuneCountInString(in.Reason) > 500 || strings.ContainsRune(in.Reason, 0) {
		return Result{}, ErrInput
	}
	out, err := s.write(ctx, a, key, "content.moderate", in, func(r repository) (Result, error) {
		row, err := r.lock(a.School, in.ID)
		if err != nil {
			return Result{}, err
		}
		if row.Booking || row.Sale || row.Delivery {
			return Result{}, ErrMissing
		}
		if row.Version != in.Version {
			return Result{}, ErrConflict
		}
		previous := row.State
		switch previous {
		case "open":
			if row.Expired {
				return Result{}, ErrConflict
			}
			row.State = "cancelled"
			err = wallet.Release(r.db, wallet.Owner{School: a.School, ID: row.PayerID}, row.ID, row.AmountFen)
		case "active", "submitted", "cancelling":
			err = r.pause(&row, a, Action{Note: in.Reason})
		default:
			return Result{}, ErrConflict
		}
		if err != nil {
			return Result{}, err
		}
		result, err := r.save(row, a.ID, false)
		if err != nil {
			return Result{}, err
		}
		return result, r.logModeration(a, result, previous, in.Reason)
	})
	if err == wallet.ErrHold {
		if e := s.repo.flag(ctx, a.School, in.ID); e != nil {
			return Result{}, e
		}
	}
	return out, err
}
func (r repository) logModeration(a Actor, result Result, previous, reason string) error {
	return r.db.Exec(`INSERT INTO moderation_log(school,order_id,version,actor_id,reason,previous_state,state)
 VALUES(?,?,?,?,?,?,?)`, a.School, result.ID, result.Version, a.ID, reason, previous, result.State).Error
}
