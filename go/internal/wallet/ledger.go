package wallet

import (
	"campushub/internal/message"
	"campushub/internal/promotion"
	"campushub/internal/request"
	"context"
	"errors"
	"gorm.io/gorm"
	"sort"
)

var (
	ErrMissing = errors.New("not_found")
	ErrLimit   = errors.New("insufficient_balance")
	ErrHold    = errors.New("hold_conflict")
)

type source struct{ ID, Amount int64 }
type Debit struct {
	AmountFen int64 `json:"amountFen"`
	TopupID   int64 `json:"topupId,string,omitempty"`
}

func (s Service) Debit(ctx context.Context, o Owner, key, kind string, in Debit) (Receipt, error) {
	var out Receipt
	if !keyFormat.MatchString(key) || in.AmountFen <= 0 || in.AmountFen > MaxFen ||
		!((kind == "refund" && in.TopupID > 0) || (kind == "withdrawal" && in.TopupID == 0)) {
		return out, ErrInput
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		out, err = request.Once(tx, request.Key{School: o.School, ActorID: o.ID, Action: kind, RequestID: key}, in, func() (Receipt, error) {
			r := repository{tx}
			if err := r.lock(o); err != nil {
				return Receipt{}, err
			}
			return r.allocate(o, kind, in, 0)
		})
		return err
	})
	return out, err
}

func (r repository) sources(o Owner, kind string, id int64) ([]source, error) {
	q := r.db.Table("funds").Select("id, available_fen AS amount").Where("school=? AND owner_id=?", o.School, o.ID)
	switch kind {
	case "refund":
		q = q.Where("source='topup' AND id=?", id)
	case "withdrawal":
		q = q.Where("source='income' AND available_fen>0")
	case "freeze":
		q = q.Where("available_fen>0").Order("CASE WHEN source='topup' THEN 0 ELSE 1 END")
	}
	var rows []source
	err := q.Order("created_at,id").Scan(&rows).Error
	if err == nil && kind == "refund" && len(rows) == 0 {
		return nil, ErrMissing
	}
	return rows, err
}

// 调用方已锁定钱包。每个来源单独写流水，按充值优先、同类先进先出分摊。
func (r repository) allocate(o Owner, kind string, in Debit, order int64) (Receipt, error) {
	var out Receipt
	b, err := r.balance(r.db.Statement.Context, o)
	if err != nil {
		return out, err
	}
	if kind == "freeze" && b.AvailableFen < in.AmountFen {
		return out, ErrLimit
	}
	rows, err := r.sources(o, kind, in.TopupID)
	if err != nil {
		return out, err
	}
	remaining := in.AmountFen
	for _, row := range rows {
		n := min(remaining, row.Amount)
		if n == 0 {
			continue
		}
		if kind == "freeze" {
			err = r.db.Exec("INSERT INTO hold_parts(school,order_id,owner_id,fund_id,amount_fen) VALUES(?,?,?,?,?)", o.School, order, o.ID, row.ID, n).Error
			if err != nil {
				return out, err
			}
			err = r.db.Exec("UPDATE funds SET available_fen=available_fen-?, frozen_fen=frozen_fen+? WHERE id=?", n, n, row.ID).Error
		} else {
			err = r.db.Exec("UPDATE funds SET available_fen=available_fen-?, returned_fen=returned_fen+? WHERE id=?", n, n, row.ID).Error
		}
		if err != nil {
			return out, err
		}
		if order != 0 {
			err = r.orderEntry(o, row.ID, order, kind, -n, n, b.AvailableFen)
		} else {
			out, err = r.appendEntry(o, row.ID, kind, -n, b.AvailableFen)
		}
		if err != nil {
			return out, err
		}
		remaining -= n
		b.AvailableFen -= n
		if remaining == 0 {
			return out, nil
		}
	}
	return Receipt{}, ErrLimit
}

func (r repository) orderEntry(o Owner, fund, order int64, kind string, delta, frozen, before int64) error {
	var id int64
	err := r.db.Raw(`INSERT INTO ledger(school,owner_id,fund_id,order_id,kind,delta_fen,frozen_delta_fen,before_fen,after_fen)
 VALUES(?,?,?,?,?,?,?,?,?) RETURNING id`, o.School, o.ID, fund, order, kind, delta, frozen, before, before+delta).Scan(&id).Error
	if err != nil {
		return err
	}
	return message.Notify(r.db, o.School, o.ID, kind, "wallet", id)
}

// Freeze、Release、Settle 必须使用订单服务持有的事务，任何错误均由外层回滚。
func Freeze(tx *gorm.DB, o Owner, order, amount int64) error {
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok || order <= 0 || amount <= 0 || amount > MaxFen {
		return ErrInput
	}
	r := repository{tx}
	if err := r.lock(o); err != nil {
		return err
	}
	res := tx.Exec("INSERT INTO wallet_holds(school,owner_id,order_id,state) VALUES (?,?,?,'held') ON CONFLICT DO NOTHING", o.School, o.ID, order)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrHold
	}
	_, err := r.allocate(o, "freeze", Debit{AmountFen: amount}, order)
	return err
}
func Release(tx *gorm.DB, o Owner, order, expected int64) error {
	return finish(tx, o, nil, order, expected, expected)
}
func Settle(tx *gorm.DB, o, payee Owner, order, expected int64) error {
	return finish(tx, o, []Payout{{Owner: payee, AmountFen: expected}}, order, expected, 0)
}
func finish(tx *gorm.DB, o Owner, payouts []Payout, order, expected, refund int64) error {
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok || order <= 0 || expected <= 0 || expected > MaxFen || refund < 0 || refund > expected {
		return ErrInput
	}
	r := repository{tx}
	owners := []Owner{o}
	state := "released"
	if len(payouts) > 0 {
		state = "settled"
		left := expected - refund
		for _, p := range payouts {
			if p.Owner.School != o.School || p.Owner.ID <= 0 || p.AmountFen <= 0 || p.AmountFen > left {
				return ErrInput
			}
			left -= p.AmountFen
			owners = append(owners, p.Owner)
		}
		if left != 0 {
			return ErrInput
		}
		sort.Slice(owners, func(i, j int) bool { return owners[i].ID < owners[j].ID })
		for i := 1; i < len(owners); i++ {
			if owners[i].ID == owners[i-1].ID {
				return ErrInput
			}
		}
	}
	// 收款方按原价入账，付款方只消费实际冻结额，冲销与解冻同一事务提交。
	subsidy, err := promotion.Subsidy(tx, promotion.Actor{School: o.School, ID: o.ID}, order, refund > 0)
	if err != nil {
		return err
	}
	if subsidy >= expected || refund > 0 && subsidy >= refund {
		return ErrHold
	}
	expected -= subsidy
	if refund > 0 {
		refund -= subsidy
	}
	for _, owner := range owners {
		if err := r.lock(owner); err != nil {
			return err
		}
	}
	res := tx.Exec("UPDATE wallet_holds SET state=? WHERE school=? AND owner_id=? AND order_id=? AND state='held'", state, o.School, o.ID, order)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrHold
	}
	var parts []source
	if err := tx.Raw("SELECT h.fund_id AS id,h.amount_fen AS amount FROM hold_parts h JOIN funds f ON f.id=h.fund_id WHERE h.school=? AND h.order_id=? AND h.owner_id=? ORDER BY CASE WHEN f.source='topup' THEN 0 ELSE 1 END,f.created_at,f.id", o.School, order, o.ID).Scan(&parts).Error; err != nil {
		return err
	}
	remaining := expected
	for _, part := range parts {
		if part.Amount > remaining {
			return ErrHold
		}
		remaining -= part.Amount
	}
	if len(parts) == 0 || remaining != 0 {
		return ErrHold
	}
	b, err := r.balance(tx.Statement.Context, o)
	if err != nil {
		return err
	}
	// 退货只付运费时，按冻结时的充值优先、同类先进先出顺序消费，余款原路解冻。
	spend := expected - refund
	for _, part := range parts {
		n := part.Amount
		charge := min(n, spend)
		spend -= charge
		restore := n - charge
		if err := tx.Exec("UPDATE funds SET frozen_fen=frozen_fen-?,available_fen=available_fen+?,spent_fen=spent_fen+? WHERE id=?", n, restore, n-restore, part.ID).Error; err != nil {
			return err
		}
		if charge > 0 {
			if err := r.orderEntry(o, part.ID, order, "settlement", 0, -charge, b.AvailableFen); err != nil {
				return err
			}
		}
		if restore > 0 {
			if err := r.orderEntry(o, part.ID, order, "release", restore, -restore, b.AvailableFen); err != nil {
				return err
			}
		}
		b.AvailableFen += restore
	}
	for _, p := range payouts {
		if err := r.income(p.Owner, order, p.AmountFen); err != nil {
			return err
		}
	}
	return nil
}
