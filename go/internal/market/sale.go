package market

import (
	"gorm.io/gorm"
	"time"
)

type Purchase struct {
	QuoteID      string     `json:"quoteId,omitempty"`
	ItemID       int64      `json:"itemId,string"`
	Version      int        `json:"version"`
	DeliveryMode string     `json:"deliveryMode"`
	Destination  string     `json:"destination,omitempty"`
	Instructions string     `json:"instructions,omitempty"`
	DeliveryFen  int64      `json:"deliveryFen,omitempty"`
	Deadline     *time.Time `json:"deadline,omitempty"`
}
type Item struct {
	AuthorID, PriceFen                           int64
	Version                                      int
	Visible, Meet, Pickup                        bool
	Title, Condition, Body, Place, Stock, Origin string
}

// Reserve 只在创建订单的同一事务中执行。失败时调用方回滚库存与冻结。
func Reserve(tx *gorm.DB, school string, buyer int64, in Purchase) (Item, error) {
	var item Item
	err := tx.Raw(`SELECT p.author_id,p.price_fen,p.version,p.visible,p.meet,p.pickup,p.origin,p.title,p.condition,p.body,p.stock,c.name AS place
 FROM posts p JOIN campuses c ON p.school=c.school AND p.campus=c.code
 WHERE p.school=? AND p.id=? AND p.kind='item' AND c.enabled FOR UPDATE OF p FOR SHARE OF c`, school, in.ItemID).Scan(&item).Error
	if err != nil {
		return item, err
	}
	if !item.Visible {
		return item, ErrMissing
	}
	if item.AuthorID == buyer {
		return item, ErrForbidden
	}
	if item.Stock != "available" || item.Version != in.Version {
		return item, ErrConflict
	}
	if !(in.DeliveryMode == "meet" && item.Meet || in.DeliveryMode == "pickup" && item.Pickup || in.DeliveryMode == "errand" && item.Origin != "") {
		return item, ErrInput
	}
	res := tx.Exec("UPDATE posts SET stock='reserved',version=version+1 WHERE school=? AND id=? AND stock='available' AND version=?", school, in.ItemID, in.Version)
	if res.Error == nil && res.RowsAffected != 1 {
		return item, ErrConflict
	}
	return item, res.Error
}
func Finish(tx *gorm.DB, school string, order int64, sold bool) error {
	state := "available"
	if sold {
		state = "sold"
	}
	res := tx.Exec(`UPDATE posts p SET stock=?,version=p.version+1 FROM sales s
 WHERE s.school=? AND s.order_id=? AND p.school=s.school AND p.id=s.item_id AND p.stock='reserved'`, state, school, order)
	if res.Error == nil && res.RowsAffected != 1 {
		return ErrConflict
	}
	return res.Error
}
