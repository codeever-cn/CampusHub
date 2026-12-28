package wallet

import "gorm.io/gorm"

type Payout struct {
	Owner     Owner
	AmountFen int64
}

// Split 按根订单的一笔冻结分两次入账。调用方必须在任一错误时回滚整个订单事务。
func Split(tx *gorm.DB, payer Owner, order, expected int64, seller, courier Payout) error {
	return finish(tx, payer, []Payout{seller, courier}, order, expected, 0)
}

// PayFreight 退货后仅将运费付给配送员，货款恢复到原冻结来源。
func PayFreight(tx *gorm.DB, payer Owner, order, expected int64, courier Payout) error {
	if courier.AmountFen <= 0 || courier.AmountFen >= expected {
		return ErrInput
	}
	return finish(tx, payer, []Payout{courier}, order, expected, expected-courier.AmountFen)
}
func (r repository) income(payee Owner, order, total int64) error {
	tx := r.db
	dest, err := r.balance(tx.Statement.Context, payee)
	if err != nil {
		return err
	}
	if dest.AvailableFen+dest.FrozenFen > MaxFen-total {
		return ErrLimit
	}
	var id int64
	if err := tx.Raw("INSERT INTO funds(school,owner_id,source,original_fen,available_fen) VALUES (?,?,'income',?,?) RETURNING id", payee.School, payee.ID, total, total).Scan(&id).Error; err != nil {
		return err
	}
	return r.orderEntry(payee, id, order, "income", total, 0, dest.AvailableFen)
}
