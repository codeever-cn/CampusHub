package order

import (
	"campushub/internal/market"
	"campushub/internal/promotion"
	"campushub/internal/request"
	"campushub/internal/wallet"
	"context"
	"gorm.io/gorm"
	"strings"
	"time"
	"unicode/utf8"
)

type Sale struct {
	DeliveryID  int64  `json:"deliveryId,string,omitempty"`
	OrderID     int64  `json:"orderId,string"`
	Version     int    `json:"version"`
	State       string `json:"state"`
	GoodsFen    int64  `json:"goodsFen"`
	DeliveryFen int64  `json:"deliveryFen"`
	DiscountFen int64  `json:"discountFen"`
	FrozenFen   int64  `json:"frozenFen"`
}

func (s Service) Purchase(ctx context.Context, a Actor, key string, in market.Purchase) (Sale, error) {
	var out Sale
	if !validKey.MatchString(key) || in.ItemID <= 0 || in.Version <= 0 {
		return out, ErrInput
	}
	switch in.DeliveryMode {
	case "errand":
		in.Instructions = strings.TrimSpace(in.Instructions)
		if in.DeliveryFen <= 0 || in.DeliveryFen > wallet.MaxFen || in.Deadline == nil || in.Destination == "" || in.Instructions == "" || strings.ContainsRune(in.Instructions+in.Destination, 0) || utf8.RuneCountInString(in.Instructions) > 500 {
			return out, ErrInput
		}
	case "meet", "pickup":
		if in.DeliveryFen != 0 || in.Deadline != nil || in.Destination != "" || in.Instructions != "" {
			return out, ErrInput
		}
	default:
		return out, ErrInput
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		out, err = request.Once(tx, request.Key{School: a.School, ActorID: a.ID, Action: "sale", RequestID: key}, in, func() (Sale, error) {
			r := repository{tx}
			item, err := market.Reserve(tx, a.School, a.ID, in)
			if err != nil {
				return Sale{}, err
			}
			if err = r.eligible(a); err != nil {
				return Sale{}, err
			}
			if err = r.eligible(Actor{a.School, item.AuthorID}); err != nil {
				return Sale{}, err
			}
			if item.PriceFen > wallet.MaxFen-in.DeliveryFen || in.Deadline != nil && !in.Deadline.After(time.Now()) {
				return Sale{}, ErrInput
			}
			total := item.PriceFen + in.DeliveryFen
			result, err := r.sale(a, in, item)
			if err != nil {
				return Sale{}, err
			}
			sale := Sale{OrderID: result.ID, Version: result.Version, State: result.State, GoodsFen: item.PriceFen, DeliveryFen: in.DeliveryFen, FrozenFen: total}
			if in.DeliveryMode == "errand" {
				child, e := r.insert(a, Publish{Title: "闲置配送", Category: "delivery", Pickup: item.Origin, Destination: in.Destination, Details: in.Instructions, AmountFen: in.DeliveryFen, Deadline: *in.Deadline})
				if e != nil {
					return Sale{}, e
				}
				if e = r.linkDelivery(a, sale, child); e != nil {
					return Sale{}, e
				}
				sale.DeliveryID = child.ID
			}
			q, err := promotion.Redeem(tx, a.buyer(), result.ID, total, promotion.Subject{Kind: "sale", ID: in.ItemID, Version: in.Version, DeliveryFen: in.DeliveryFen}, in.QuoteID)
			if err != nil {
				return Sale{}, err
			}
			sale.DiscountFen, sale.FrozenFen = q.DiscountFen, q.PayableFen
			if err = wallet.Freeze(tx, a.owner(), result.ID, q.PayableFen); err != nil {
				if err == wallet.ErrLimit {
					balance, e := wallet.NewService(tx).Balance(ctx, a.owner())
					if e != nil {
						return Sale{}, e
					}
					return Sale{}, Shortfall{q.PayableFen - balance.AvailableFen}
				}
				return Sale{}, err
			}
			return sale, r.event(result, a.ID, "sale")
		})
		return err
	})
	return out, err
}

func (s Service) ModeratePost(ctx context.Context, a Actor, key string, in market.Removal) (market.Result, error) {
	var out market.Result
	in.Reason = strings.TrimSpace(in.Reason)
	if in.ID <= 0 || in.Version <= 0 || !validKey.MatchString(key) || in.Reason == "" || utf8.RuneCountInString(in.Reason) > 500 || strings.ContainsRune(in.Reason, 0) {
		return out, ErrInput
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		out, err = request.Once(tx, request.Key{School: a.School, ActorID: a.ID, Action: "moderate-post", RequestID: key}, in, func() (market.Result, error) {
			r := repository{tx}
			// 和收货、取消保持相同顺序，先锁订单再锁商品。锁后复核交易编号。
			id, err := r.pendingSale(a.School, in.ID)
			if err != nil {
				return market.Result{}, err
			}
			var row record
			if id != 0 {
				row, err = r.lock(a.School, id)
				if err != nil {
					return market.Result{}, err
				}
			}
			result, err := market.Remove(tx, market.Actor{School: a.School, ID: a.ID}, in)
			if err != nil {
				return result, err
			}
			current, err := r.pendingSale(a.School, in.ID)
			if err != nil {
				return result, err
			}
			if current != id {
				return result, ErrConflict
			}
			if id == 0 {
				return result, nil
			}
			group, err := r.group(a.School, id)
			if err != nil {
				return result, err
			}
			if group != nil {
				action := Action{Note: in.Reason}
				if row.State == "disputed" {
					err = r.supplement(row, a, action)
				} else {
					err = r.pauseGroup(group, a, action)
				}
				if err != nil {
					return result, err
				}
				_, err = r.saveGroup(group, a.ID, id, false)
				return result, err
			}
			if row.State == "disputed" {
				err = r.supplement(row, a, Action{Note: in.Reason})
			} else {
				err = r.pause(&row, a, Action{Note: in.Reason})
			}
			if err != nil {
				return result, err
			}
			_, err = r.save(row, a.ID, false)
			return result, err
		})
		return err
	})
	return out, err
}
func (r repository) pendingSale(school string, id int64) (int64, error) {
	var current int64
	err := r.db.Raw(`SELECT o.id FROM sales s JOIN orders o ON o.school=s.school AND s.order_id=o.id
 WHERE s.school=? AND s.item_id=? AND o.state IN ('active','submitted','cancelling','disputed') ORDER BY o.id DESC LIMIT 1`, school, id).Scan(&current).Error
	return current, err
}
func (r repository) sale(a Actor, in market.Purchase, item market.Item) (Result, error) {
	var out Result
	err := r.db.Raw(`INSERT INTO orders(school,payer_id,provider_id,amount_fen,state)
 VALUES (?,?,?,?,'active') RETURNING id,state,version`, a.School, a.ID, item.AuthorID, item.PriceFen+in.DeliveryFen).Scan(&out).Error
	if err != nil {
		return out, err
	}
	err = r.db.Exec(`INSERT INTO sales(school,order_id,item_id,delivery_mode,title,details,place)
 VALUES(?,?,?,?,?,?,?)`, a.School, out.ID, in.ItemID, in.DeliveryMode, item.Title, item.Condition+" · "+item.Body, item.Place).Error
	return out, err
}
