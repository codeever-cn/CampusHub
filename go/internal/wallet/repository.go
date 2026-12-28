package wallet

import (
	"campushub/internal/message"
	"context"
	"gorm.io/gorm"
)

type repository struct{ db *gorm.DB }

func (r repository) balance(ctx context.Context, o Owner) (Balance, error) {
	var b Balance
	err := r.db.WithContext(ctx).Raw(`SELECT coalesce(sum(available_fen),0) AS available_fen,
 coalesce(sum(available_fen) FILTER(WHERE source='income'),0) AS withdrawable_fen,
 coalesce(sum(available_fen) FILTER(WHERE source='topup'),0) AS topup_fen,
 coalesce(sum(frozen_fen),0) AS frozen_fen FROM funds WHERE school=? AND owner_id=?`, o.School, o.ID).Scan(&b).Error
	return b, err
}

func (r repository) lock(o Owner) error {
	if err := r.db.Exec("INSERT INTO wallets(school,owner_id) VALUES (?,?) ON CONFLICT DO NOTHING", o.School, o.ID).Error; err != nil {
		return err
	}
	return r.db.Exec("SELECT owner_id FROM wallets WHERE school=? AND owner_id=? FOR UPDATE", o.School, o.ID).Error
}

func (r repository) topup(o Owner, amount int64) (int64, error) {
	var id int64
	err := r.db.Raw("INSERT INTO funds(school,owner_id,source,original_fen,available_fen) VALUES (?,?,'topup',?,?) RETURNING id", o.School, o.ID, amount, amount).Scan(&id).Error
	return id, err
}

func (r repository) appendEntry(o Owner, fundID int64, kind string, delta, before int64) (Receipt, error) {
	receipt := Receipt{FundID: fundID, AvailableFen: before + delta}
	err := r.db.Raw(`INSERT INTO ledger(school,owner_id,fund_id,kind,delta_fen,before_fen,after_fen)
 VALUES (?,?,?,?,?,?,?) RETURNING id`, o.School, o.ID, fundID, kind, delta, before, receipt.AvailableFen).Scan(&receipt.EntryID).Error
	if err == nil {
		err = message.Notify(r.db, o.School, o.ID, kind, "wallet", receipt.EntryID)
	}
	return receipt, err
}

func (r repository) entries(ctx context.Context, o Owner, kind string, before, id int64) ([]Entry, error) {
	items := []Entry{}
	// 闲置货款和配送费共用根订单号。先匹配配送员，避免把运费计为卖家售款。
	q := r.db.WithContext(ctx).Table("ledger").Select(`ledger.*,
 CASE WHEN kind='topup' THEN (SELECT available_fen FROM funds WHERE funds.id=ledger.fund_id) ELSE 0 END AS refundable_fen,
 CASE WHEN kind='income' THEN CASE
 WHEN EXISTS (SELECT FROM deliveries d JOIN orders child ON child.id=d.child_id AND child.school=d.school
              WHERE d.school=ledger.school AND d.sale_id=ledger.order_id AND child.provider_id=ledger.owner_id) THEN 'errand'
 WHEN EXISTS (SELECT FROM sales WHERE school=ledger.school AND order_id=ledger.order_id) THEN 'sale'
 WHEN EXISTS (SELECT FROM bookings WHERE school=ledger.school AND order_id=ledger.order_id) THEN 'skill'
 WHEN EXISTS (SELECT FROM errands WHERE school=ledger.school AND id=ledger.order_id) THEN 'errand'
 END END AS business`).Where("school=? AND owner_id=?", o.School, o.ID)
	if kind != "" {
		q = q.Where("kind=?", kind)
	}
	if before > 0 {
		q = q.Where("id<?", before)
	}
	if id > 0 {
		q = q.Where("id=?", id)
	}
	err := q.Order("id DESC").Limit(30).Find(&items).Error
	return items, err
}
