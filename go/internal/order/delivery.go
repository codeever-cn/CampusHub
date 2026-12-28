package order

import (
	"strings"
	"unicode/utf8"

	"campushub/internal/wallet"
)

func (r repository) linkDelivery(a Actor, sale Sale, child Result) error {
	if err := r.db.Exec("INSERT INTO deliveries(school,sale_id,child_id,goods_fen,fee_fen) VALUES (?,?,?,?,?)", a.School, sale.OrderID, child.ID, sale.GoodsFen, sale.DeliveryFen).Error; err != nil {
		return err
	}
	return r.event(child, a.ID, "")
}

type deliveryGroup struct {
	Sale, Child      record
	GoodsFen, FeeFen int64
	Picked           bool
}

// 关联在创建交易时一次写入。无论从哪个入口操作，都先锁闲置单，再锁配送单。
// 取货和取消等可变信息必须在取得两把锁之后再读。
func (r repository) group(school string, id int64) (*deliveryGroup, error) {
	var ids struct{ SaleID, ChildID int64 }
	if err := r.db.Raw("SELECT sale_id,child_id FROM deliveries WHERE school=? AND (sale_id=? OR child_id=?)", school, id, id).Scan(&ids).Error; err != nil || ids.SaleID == 0 {
		return nil, err
	}
	root, err := r.lock(school, ids.SaleID)
	if err != nil {
		return nil, err
	}
	child, err := r.lock(school, ids.ChildID)
	if err != nil {
		return nil, err
	}
	g := &deliveryGroup{Sale: root, Child: child}
	var data struct {
		GoodsFen, FeeFen int64
		Picked           bool
	}
	if err = r.db.Raw("SELECT goods_fen,fee_fen,picked_at IS NOT NULL AS picked FROM deliveries WHERE school=? AND sale_id=? AND child_id=?", school, root.ID, child.ID).Scan(&data).Error; err != nil {
		return nil, err
	}
	g.GoodsFen, g.FeeFen, g.Picked = data.GoodsFen, data.FeeFen, data.Picked
	if !root.Sale || child.PayerID != root.PayerID || root.ProviderID == child.ProviderID || child.AmountFen != g.FeeFen || root.AmountFen != g.GoodsFen+g.FeeFen {
		return nil, ErrConflict
	}
	return g, nil
}

func (r repository) saveGroup(g *deliveryGroup, actor, requested int64, accepting bool) (Result, error) {
	root, err := r.save(g.Sale, actor, false)
	if err != nil {
		return Result{}, err
	}
	g.Child.Delivery = true
	child, err := r.save(g.Child, actor, accepting)
	if err != nil {
		return Result{}, err
	}
	if requested == child.ID {
		return child, nil
	}
	return root, nil
}

func (r repository) acceptDelivery(g *deliveryGroup, a Actor) error {
	root, child := &g.Sale, &g.Child
	if a.ID == root.PayerID || a.ID == root.ProviderID {
		return ErrForbidden
	}
	if root.State != "active" || child.State != "open" || child.Expired {
		return ErrConflict
	}
	for _, id := range []int64{a.ID, root.PayerID, root.ProviderID} {
		if err := r.eligible(Actor{a.School, id}); err != nil {
			return err
		}
	}
	child.ProviderID = a.ID
	child.State = "active"
	root.Notification = "delivery_accepted"
	return nil
}

func (r repository) dispatch(g *deliveryGroup, a Actor, in Action) error {
	root, child := &g.Sale, &g.Child
	if a.ID != child.ProviderID {
		return ErrForbidden
	}
	if root.State != "active" || child.State != "active" {
		return ErrConflict
	}
	if in.Action == "pickup" {
		if g.Picked {
			return ErrConflict
		}
		root.Notification, child.Notification = "picked_up", "picked_up"
		return r.db.Exec("UPDATE deliveries SET picked_at=clock_timestamp() WHERE sale_id=?", root.ID).Error
	}
	if !g.Picked {
		return ErrConflict
	}
	note := strings.TrimSpace(in.Note)
	if note == "" || utf8.RuneCountInString(note) > 500 || strings.ContainsRune(note, 0) {
		return ErrInput
	}
	if err := r.delivery(*child, note); err != nil {
		return err
	}
	root.State, child.State = "submitted", "submitted"
	return nil
}

func (r repository) confirmDelivery(g *deliveryGroup, a Actor) error {
	root, child := &g.Sale, &g.Child
	if a.ID != root.PayerID {
		return ErrForbidden
	}
	if !g.Picked || root.State != "submitted" || child.State != "submitted" {
		return ErrConflict
	}
	seller := wallet.Payout{Owner: wallet.Owner{School: a.School, ID: root.ProviderID}, AmountFen: g.GoodsFen}
	courier := wallet.Payout{Owner: wallet.Owner{School: a.School, ID: child.ProviderID}, AmountFen: g.FeeFen}
	if err := wallet.Split(r.db, a.owner(), root.ID, root.AmountFen, seller, courier); err != nil {
		return err
	}
	root.State, child.State = "completed", "completed"
	return nil
}

func (r repository) pauseGroup(g *deliveryGroup, a Actor, in Action) error {
	root, child := &g.Sale, &g.Child
	if root.State != "active" && root.State != "submitted" && root.State != "cancelling" {
		return ErrConflict
	}
	if err := r.pause(root, a, in); err != nil {
		return err
	}
	if child.State != "cancelling" {
		child.ResumeState = child.State
	}
	child.CancelBy = 0
	child.State = "disputed"
	return nil
}
