package wallet

import (
	"context"
	"errors"
	"regexp"
	"time"

	"campushub/internal/request"
	"gorm.io/gorm"
)

type Owner struct {
	School string
	ID     int64
}
type Service struct{ repo repository }

func NewService(db *gorm.DB) Service { return Service{repository{db}} }

type Balance struct {
	AvailableFen    int64 `json:"availableFen"`
	WithdrawableFen int64 `json:"withdrawableFen"`
	TopupFen        int64 `json:"topupFen"`
	FrozenFen       int64 `json:"frozenFen"`
}
type Entry struct {
	Business       string    `json:"business,omitempty" gorm:"->"`
	OrderID        *int64    `json:"orderId,string,omitempty"`
	FrozenDeltaFen int64     `json:"frozenDeltaFen"`
	RefundableFen  int64     `json:"refundableFen" gorm:"->"`
	ID             int64     `json:"id,string"`
	FundID         int64     `json:"fundId,string"`
	Kind           string    `json:"kind"`
	DeltaFen       int64     `json:"deltaFen"`
	BeforeFen      int64     `json:"beforeFen"`
	AfterFen       int64     `json:"afterFen"`
	CreatedAt      time.Time `json:"createdAt"`
}
type Receipt struct {
	FundID       int64 `json:"fundId,string"`
	EntryID      int64 `json:"entryId,string"`
	AvailableFen int64 `json:"availableFen"`
}

var ErrInput = errors.New("invalid_input")
var keyFormat = regexp.MustCompile("^[a-zA-Z0-9_-]{1,96}$")

// 两个客户端使用 JS 数值，所有整数分须可精确表示。
const MaxFen int64 = 1<<53 - 1

func (s Service) Balance(ctx context.Context, o Owner) (Balance, error) {
	return s.repo.balance(ctx, o)
}
func (s Service) Entries(ctx context.Context, o Owner, kind string, before, id int64) ([]Entry, error) {
	switch kind {
	case "", "topup", "freeze", "release", "income", "withdrawal", "refund", "settlement":
	default:
		return nil, ErrInput
	}
	if before < 0 || id < 0 {
		return nil, ErrInput
	}
	return s.repo.entries(ctx, o, kind, before, id)
}
func (s Service) Topup(ctx context.Context, o Owner, key string, amount int64) (Receipt, error) {
	var receipt Receipt
	if !keyFormat.MatchString(key) || amount <= 0 || amount > MaxFen {
		return receipt, ErrInput
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		receipt, err = request.Once(tx, request.Key{School: o.School, ActorID: o.ID, Action: "topup", RequestID: key}, amount, func() (Receipt, error) {
			r := repository{tx}
			if err := r.lock(o); err != nil {
				return Receipt{}, err
			}
			b, err := r.balance(ctx, o)
			if err != nil {
				return Receipt{}, err
			}
			if b.AvailableFen+b.FrozenFen > MaxFen-amount {
				return Receipt{}, ErrInput
			}
			id, err := r.topup(o, amount)
			if err != nil {
				return Receipt{}, err
			}
			return r.appendEntry(o, id, "topup", amount, b.AvailableFen)
		})
		return err
	})
	return receipt, err
}
