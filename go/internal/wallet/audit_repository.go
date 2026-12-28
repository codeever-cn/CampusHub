package wallet

import "campushub/internal/request"

func (r repository) checkVersion(school string, in Conclusion) error {
	var version int
	err := r.db.Raw("SELECT version FROM orders WHERE school=? AND id=? FOR SHARE", school, in.OrderID).Scan(&version).Error
	if err != nil {
		return err
	}
	if version == 0 {
		return ErrMissing
	}
	if version != in.Version {
		return request.ErrConflict
	}
	return nil
}
func (r repository) audit(actor Owner, p Report, note string) (AuditNote, error) {
	var out AuditNote
	if !p.Consistent {
		if err := r.db.Exec("INSERT INTO reconciliation_cases(school,order_id) VALUES(?,?) ON CONFLICT DO NOTHING", actor.School, p.OrderID).Error; err != nil {
			return out, err
		}
	}
	err := r.db.Raw(`INSERT INTO wallet_audits(school,order_id,actor_id,version,consistent,conclusion)
 VALUES(?,?,?,?,?,?) RETURNING id,version,conclusion,created_at`, actor.School, p.OrderID, actor.ID, p.Version, p.Consistent, note).Scan(&out).Error
	return out, err
}
func (r repository) inspect(school string, id int64) (Report, error) {
	var data struct {
		Report
		Hold, Freight string
		Valid         bool
	}
	err := r.db.Raw(`SELECT o.id AS order_id,o.state,o.version,o.amount_fen AS gross_fen,g.child_id AS delivery_id,g.fee_fen AS delivery_fen,
 h.state AS hold,paid.amount_fen AS discount_fen,rev.amount_fen AS reversed_fen,
 (SELECT freight FROM cases WHERE order_id=o.id AND decision='cancel' LIMIT 1) AS freight,
 (h.owner_id=o.payer_id AND (paid.order_id IS NULL OR (paid.owner_id=o.payer_id
 AND CASE WHEN rev.order_id IS NULL THEN u.order_id=o.id ELSE rev.coupon_id=paid.coupon_id AND rev.owner_id=o.payer_id AND u.order_id IS DISTINCT FROM o.id END))
 AND (g.child_id IS NULL OR (g.goods_fen+g.fee_fen=o.amount_fen AND child.amount_fen=g.fee_fen AND child.payer_id=o.payer_id
 AND (child.state=o.state OR (o.state='active' AND child.state='open'))
 AND NOT EXISTS(SELECT FROM wallet_holds WHERE school=o.school AND order_id=g.child_id)))) AS valid
 FROM orders o LEFT JOIN deliveries g ON g.sale_id=o.id LEFT JOIN orders child ON child.id=g.child_id
 LEFT JOIN wallet_holds h ON h.school=o.school AND h.order_id=o.id
 LEFT JOIN subsidies paid ON paid.order_id=o.id AND NOT paid.reversal
 LEFT JOIN subsidies rev ON rev.order_id=o.id AND rev.reversal
 LEFT JOIN coupons u ON u.id=paid.coupon_id
 WHERE o.school=? AND o.id=coalesce((SELECT sale_id FROM deliveries WHERE school=? AND child_id=?),?)`, school, school, id, id).Scan(&data).Error
	p := data.Report
	if err != nil {
		return p, err
	}
	if p.OrderID == 0 {
		return p, ErrMissing
	}
	p.Lines = []AuditLine{}
	p.Notes = []AuditNote{}
	p.Sources = []AuditSource{}
	err = r.db.Raw(`SELECT l.id,l.fund_id,l.kind,l.delta_fen,l.frozen_delta_fen,l.created_at,
 CASE l.owner_id WHEN o.payer_id THEN 'payer' WHEN o.provider_id THEN 'provider' WHEN c.provider_id THEN 'courier' ELSE 'unknown' END AS role
 FROM ledger l JOIN orders o ON o.id=l.order_id LEFT JOIN deliveries g ON g.sale_id=o.id LEFT JOIN orders c ON c.id=g.child_id
 WHERE l.school=? AND l.order_id=? ORDER BY l.id`, school, p.OrderID).Scan(&p.Lines).Error
	if err != nil {
		return p, err
	}
	err = r.db.Raw(`WITH involved AS (
 SELECT fund_id FROM ledger WHERE school=? AND order_id=? UNION SELECT fund_id FROM hold_parts WHERE school=? AND order_id=?
 )
 SELECT f.id AS fund_id,f.source,f.available_fen,f.frozen_fen,
 lines.computed_fen,lines.computed_frozen_fen,lines.charged_fen,parts.held_fen,parts.part_fen
 FROM involved i JOIN funds f ON f.id=i.fund_id
 CROSS JOIN LATERAL (
 SELECT sum(delta_fen) AS computed_fen,sum(frozen_delta_fen) AS computed_frozen_fen,
 sum(frozen_delta_fen) FILTER(WHERE kind='freeze' AND order_id=?) AS charged_fen
 FROM ledger WHERE school=f.school AND fund_id=f.id) lines
 CROSS JOIN LATERAL (
 SELECT sum(hp.amount_fen) FILTER(WHERE h.state='held') AS held_fen,
 sum(hp.amount_fen) FILTER(WHERE hp.order_id=?) AS part_fen
 FROM hold_parts hp JOIN wallet_holds h USING(school,order_id,owner_id) WHERE hp.school=f.school AND hp.fund_id=f.id) parts
 WHERE f.school=? ORDER BY f.id`, school, p.OrderID, school, p.OrderID, p.OrderID, p.OrderID, school).Scan(&p.Sources).Error
	if err != nil {
		return p, err
	}
	p.compare(data.Hold, data.Freight, data.Valid)
	err = r.db.Raw("SELECT id,version,conclusion,created_at FROM wallet_audits WHERE school=? AND order_id=? AND conclusion<>'' AND NOT EXISTS (SELECT FROM admin_trash x WHERE x.school=wallet_audits.school AND x.kind='audit' AND x.target_id=wallet_audits.id) ORDER BY id DESC LIMIT 50", school, p.OrderID).Scan(&p.Notes).Error
	return p, err
}
