package order

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"campushub/internal/message"
	"campushub/internal/promotion"
	"campushub/internal/request"
	"campushub/internal/wallet"
	"gorm.io/gorm"
)

var (
	ErrInput     = errors.New("invalid_input")
	ErrForbidden = errors.New("forbidden")
	ErrMissing   = errors.New("not_found")
	ErrConflict  = errors.New("state_conflict")
	validKey     = regexp.MustCompile("^[a-zA-Z0-9_-]{1,96}$")
)

type Service struct{ repo repository }
type repository struct{ db *gorm.DB }

func NewService(db *gorm.DB) Service { return Service{repository{db}} }

type Actor struct {
	School string
	ID     int64
}

type Shortfall struct{ Fen int64 }

func (e Shortfall) Error() string { return "insufficient_balance" }

func (a Actor) owner() wallet.Owner { return wallet.Owner{School: a.School, ID: a.ID} }

func (a Actor) buyer() promotion.Actor { return promotion.Actor{School: a.School, ID: a.ID} }

type Publish struct {
	QuoteID     string    `json:"quoteId,omitempty"`
	Title       string    `json:"title"`
	Category    string    `json:"category"`
	Pickup      string    `json:"pickup"`
	Destination string    `json:"destination"`
	Details     string    `json:"details"`
	AmountFen   int64     `json:"amountFen"`
	Deadline    time.Time `json:"deadline"`
}
type Action struct {
	Start      time.Time `json:"start"`
	End        time.Time `json:"end"`
	EvidenceID int64     `json:"evidenceId,string,omitempty"`
	ID         int64     `json:"-"`
	Action     string    `json:"action"`
	Version    int       `json:"version"`
	Note       string    `json:"note"`
}
type Result struct {
	ID      int64  `json:"id,string"`
	State   string `json:"state"`
	Version int    `json:"version"`
}
type record struct {
	Notification string
	Sale         bool
	Delivery     bool
	HasDelivery  bool
	Booking      bool
	AmountFen    int64
	Result
	School                        string
	PayerID, ProviderID, CancelBy int64
	ResumeState                   string
	Expired                       bool
}

func (s Service) write(ctx context.Context, a Actor, key, kind string, payload any, fn func(repository) (Result, error)) (Result, error) {
	var out Result
	if !validKey.MatchString(key) {
		return out, ErrInput
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		out, err = request.Once(tx, request.Key{School: a.School, ActorID: a.ID, Action: kind, RequestID: key}, payload, func() (Result, error) { return fn(repository{tx}) })
		return err
	})
	return out, err
}
func (s Service) Publish(ctx context.Context, a Actor, key string, in Publish) (Result, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Details = strings.TrimSpace(in.Details)
	if in.AmountFen <= 0 || in.AmountFen > wallet.MaxFen || in.Title == "" || utf8.RuneCountInString(in.Title) > 60 || in.Details == "" || utf8.RuneCountInString(in.Details) > 500 {
		return Result{}, ErrInput
	}
	switch in.Category {
	case "pickup", "buy", "other":
	default:
		return Result{}, ErrInput
	}
	return s.write(ctx, a, key, "publish", in, func(r repository) (Result, error) {
		if err := r.eligible(a); err != nil {
			return Result{}, err
		}
		if !in.Deadline.After(time.Now()) {
			return Result{}, ErrInput
		}
		out, err := r.insert(a, in)
		if err != nil {
			return Result{}, err
		}
		q, err := promotion.Redeem(r.db, a.buyer(), out.ID, in.AmountFen, promotion.Subject{Kind: "errand", Pickup: in.Pickup, AmountFen: in.AmountFen}, in.QuoteID)
		if err != nil {
			return Result{}, err
		}
		if err = wallet.Freeze(r.db, a.owner(), out.ID, q.PayableFen); err != nil {
			if err == wallet.ErrLimit {
				b, e := wallet.NewService(r.db).Balance(ctx, a.owner())
				if e != nil {
					return Result{}, e
				}
				return Result{}, Shortfall{q.PayableFen - b.AvailableFen}
			}
			return Result{}, err
		}
		return out, r.event(out, a.ID, "")
	})
}
func (s Service) Act(ctx context.Context, a Actor, key string, in Action) (Result, error) {
	if in.ID <= 0 || in.Version <= 0 {
		return Result{}, ErrInput
	}
	out, err := s.write(ctx, a, key, "order-action", struct {
		OrderID int64
		Command Action
	}{in.ID, in}, func(r repository) (Result, error) {
		g, err := r.group(a.School, in.ID)
		if err != nil {
			return Result{}, err
		}
		if g != nil {
			return r.groupAction(g, a, in)
		}
		row, err := r.lock(a.School, in.ID)
		if err != nil {
			return Result{}, err
		}
		if row.HasDelivery || row.Delivery || row.Version != in.Version {
			return Result{}, ErrConflict
		}
		payer := wallet.Owner{School: a.School, ID: row.PayerID}
		provider := wallet.Owner{School: a.School, ID: row.ProviderID}
		if (row.Sale || row.Booking || in.Action != "accept") && a.ID != row.PayerID && a.ID != row.ProviderID {
			return Result{}, ErrMissing
		}
		switch in.Action {
		case "decline":
			if !row.Booking || row.State != "open" || row.Expired {
				return Result{}, ErrConflict
			}
			if a.ID != row.ProviderID {
				return Result{}, ErrForbidden
			}
			row.State = "cancelled"
		case "approve", "reschedule", "dismiss":
			row.Notification = map[string]string{"reschedule": "reschedule_requested", "approve": "rescheduled", "dismiss": "reschedule_dismissed"}[in.Action]
			if err = r.schedule(row, a, in); err != nil {
				return Result{}, err
			}
		case "supplement":
			if row.State != "disputed" {
				return Result{}, ErrConflict
			}
			if err = r.supplement(row, a, in); err != nil {
				return Result{}, err
			}
		case "appeal":
			if row.State != "active" && row.State != "submitted" && row.State != "cancelling" {
				return Result{}, ErrConflict
			}
			if err = r.pause(&row, a, in); err != nil {
				return Result{}, err
			}
		case "accept":
			if a.ID == row.PayerID {
				return Result{}, ErrForbidden
			}
			if row.State != "open" || row.Expired {
				return Result{}, ErrConflict
			}
			if row.Booking {
				if err = r.schedule(row, a, in); err != nil {
					return Result{}, err
				}
				row.State = "active"
				break
			}
			if err = r.eligible(a); err != nil {
				return Result{}, err
			}
			if err = r.eligible(Actor{a.School, row.PayerID}); err != nil {
				return Result{}, err
			}
			row.ProviderID = a.ID
			row.State = "active"
		case "submit":
			if a.ID != row.ProviderID {
				return Result{}, ErrForbidden
			}
			if row.State != "active" {
				return Result{}, ErrConflict
			}
			note := strings.TrimSpace(in.Note)
			if note == "" || utf8.RuneCountInString(note) > 500 {
				return Result{}, ErrInput
			}
			if err = r.delivery(row, note); err != nil {
				return Result{}, err
			}
			row.State = "submitted"
		case "confirm":
			if a.ID != row.PayerID {
				return Result{}, ErrForbidden
			}
			if row.State != "submitted" {
				return Result{}, ErrConflict
			}
			if err = wallet.Settle(r.db, payer, provider, row.ID, row.AmountFen); err != nil {
				return Result{}, err
			}
			row.State = "completed"
		case "cancel":
			switch row.State {
			case "open":
				if a.ID != row.PayerID {
					return Result{}, ErrForbidden
				}
				if row.Expired {
					return Result{}, ErrConflict
				}
				row.State = "cancelled"
			case "active", "submitted":
				row.ResumeState, row.CancelBy, row.State = row.State, a.ID, "cancelling"
			default:
				return Result{}, ErrConflict
			}
		case "agree", "reject", "withdraw":
			if row.State != "cancelling" {
				return Result{}, ErrConflict
			}
			if (in.Action == "withdraw") != (row.CancelBy == a.ID) {
				return Result{}, ErrForbidden
			}
			row.State = row.ResumeState
			if in.Action == "agree" {
				row.State = "cancelled"
			}
			row.ResumeState, row.CancelBy = "", 0
		default:
			return Result{}, ErrInput
		}
		if row.State == "cancelled" {
			if err = wallet.Release(r.db, payer, row.ID, row.AmountFen); err != nil {
				return Result{}, err
			}
		}
		return r.save(row, a.ID, in.Action == "accept")
	})
	if err == wallet.ErrHold {
		if e := s.repo.flag(ctx, a.School, in.ID); e != nil {
			return Result{}, e
		}
	}
	return out, err
}

// Expire 使用与接单相同的行锁，事务内重新检查截止时间。
func (s Service) Expire(ctx context.Context, school string) error {
	ids, err := s.repo.due(ctx, school)
	if err != nil {
		return err
	}
	var first error
	for _, id := range ids {
		err = s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			r := repository{tx}
			g, err := r.group(school, id)
			if err != nil {
				return err
			}
			if g != nil {
				if !g.Child.Expired || !(g.Child.State == "open" || g.Child.State == "cancelling" && g.Child.ResumeState == "open") {
					return nil
				}
				if err = r.cancelGroup(g); err != nil {
					return err
				}
				_, err = r.saveGroup(g, 0, id, false)
				return err
			}
			row, err := r.lock(school, id)
			if err != nil || row.State != "open" || !row.Expired {
				return err
			}
			if err = wallet.Release(tx, wallet.Owner{School: school, ID: row.PayerID}, id, row.AmountFen); err != nil {
				return err
			}
			row.State = "expired"
			_, err = r.save(row, 0, false)
			return err
		})
		if err == wallet.ErrHold {
			if e := s.repo.flag(ctx, school, id); e != nil {
				err = e
			}
		}
		if err != nil && first == nil {
			first = err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if err := message.Remind(ctx, s.repo.db, school); err != nil {
		return errors.Join(first, err)
	}
	return first
}
