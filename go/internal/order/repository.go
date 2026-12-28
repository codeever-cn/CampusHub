package order

import (
	"campushub/internal/credit"
	"campushub/internal/market"
	"campushub/internal/message"
	"context"
	"gorm.io/gorm"
	"time"
)

func (r repository) eligible(a Actor) error {
	var id int64
	err := r.db.Raw(`SELECT id FROM accounts WHERE school=? AND id=? AND role='student' AND verified_at IS NOT NULL AND NOT must_change_password AND (restricted_until IS NULL OR restricted_until<=now()) FOR SHARE`, a.School, a.ID).Scan(&id).Error
	if err == nil && id == 0 {
		return ErrForbidden
	}
	return err
}
func (r repository) insert(a Actor, in Publish) (Result, error) {
	var out Result
	err := r.db.Raw(`INSERT INTO orders(school,payer_id,deadline,amount_fen)
 SELECT ?,?,?,? FROM buildings b JOIN buildings d ON d.school=b.school AND b.campus_code=d.campus_code
 JOIN campuses c ON c.school=b.school AND c.code=b.campus_code
 WHERE b.school=? AND b.code=? AND d.code=? AND b.enabled AND d.enabled AND c.enabled
 RETURNING id,state,version`, a.School, a.ID, in.Deadline, in.AmountFen, a.School, in.Pickup, in.Destination).Scan(&out).Error
	if err != nil {
		return out, err
	}
	if out.ID == 0 {
		return out, ErrInput
	}
	err = r.db.Exec("INSERT INTO errands(id,school,title,category,pickup,destination,details) VALUES (?,?,?,?,?,?,?)", out.ID, a.School, in.Title, in.Category, in.Pickup, in.Destination, in.Details).Error
	return out, err
}
func (r repository) event(out Result, actor int64, kind string) error {
	if err := r.db.Exec("INSERT INTO order_events(order_id,version,state,actor_id) VALUES (?,?,?,NULLIF(?::bigint,0))", out.ID, out.Version, out.State, actor).Error; err != nil {
		return err
	}
	if kind == "" {
		kind = out.State
	}
	return message.OrderEvent(r.db, out.ID, out.Version, kind)
}
func (r repository) lock(school string, id int64) (record, error) {
	var row record
	err := r.db.Raw("SELECT *,EXISTS(SELECT FROM deliveries WHERE sale_id=orders.id) AS has_delivery,EXISTS(SELECT FROM deliveries WHERE child_id=orders.id) AS delivery,EXISTS(SELECT FROM sales WHERE order_id=orders.id) AS sale,EXISTS(SELECT FROM bookings WHERE order_id=orders.id) AS booking,deadline<=clock_timestamp() AS expired FROM orders WHERE school=? AND id=? FOR UPDATE", school, id).Scan(&row).Error
	if err == nil && row.ID == 0 {
		return row, ErrMissing
	}
	return row, err
}
func (r repository) delivery(row record, note string) error {
	if row.Sale {
		return r.db.Exec("UPDATE sales SET note=? WHERE order_id=?", note, row.ID).Error
	}
	if row.Booking {
		return r.db.Exec("UPDATE bookings SET note=? WHERE order_id=?", note, row.ID).Error
	}
	id := row.ID
	return r.db.Exec("UPDATE errands SET note=? WHERE id=?", note, id).Error
}
func (r repository) save(row record, actor int64, accept bool) (Result, error) {
	res := r.db.Exec(`UPDATE orders SET state=?,version=version+1,provider_id=NULLIF(?::bigint,0),resume_state=?,cancel_by=NULLIF(?::bigint,0)
 WHERE school=? AND id=? AND version=? AND (NOT ? OR deadline>clock_timestamp())`, row.State, row.ProviderID, row.ResumeState, row.CancelBy, row.School, row.ID, row.Version, accept)
	if res.Error != nil {
		return Result{}, res.Error
	}
	if res.RowsAffected != 1 {
		return Result{}, ErrConflict
	}
	if row.Sale && (row.State == "completed" || row.State == "cancelled") {
		if err := market.Finish(r.db, row.School, row.ID, row.State == "completed"); err != nil {
			return Result{}, err
		}
	}
	if row.State == "completed" {
		payer := row.PayerID
		if row.Delivery {
			payer = 0
		} // 买家仅在闲置根单获得一次完成奖励。
		if err := credit.Outcome(r.db, row.School, row.ID, payer, row.ProviderID, 0, ""); err != nil {
			return Result{}, err
		}
	}
	row.Version++
	return row.Result, r.event(row.Result, actor, row.Notification)
}
func (r repository) flag(ctx context.Context, school string, id int64) error {
	return r.db.WithContext(ctx).Exec("INSERT INTO reconciliation_cases(school,order_id) VALUES (?,?) ON CONFLICT DO NOTHING", school, id).Error
}
func (r repository) due(ctx context.Context, school string) ([]int64, error) {
	var ids []int64
	err := r.db.WithContext(ctx).Raw("SELECT id FROM orders o WHERE school=? AND (state='open' OR (state='cancelling' AND resume_state='open')) AND deadline<=now() ORDER BY EXISTS(SELECT 1 FROM reconciliation_cases c WHERE c.school=o.school AND c.order_id=o.id), deadline,id LIMIT 100", school).Scan(&ids).Error
	return ids, err
}

type Filter struct {
	State    string `form:"state"`
	ID       int64  `form:"id"`
	Campus   string `form:"campus"`
	Building string `form:"building"`
	Category string `form:"category"`
	Search   string `form:"search"`
	Sort     string `form:"sort"`
	Min      int64  `form:"minFen"`
	Max      int64  `form:"maxFen"`
	Before   int64  `form:"before"`
}
type Summary struct {
	DiscountFen    int64      `json:"discountFen,omitempty"`
	PayableFen     int64      `json:"payableFen,omitempty"`
	DeliveryID     int64      `json:"deliveryId,string,omitempty"`
	SaleID         int64      `json:"saleId,string,omitempty"`
	DeliveryState  string     `json:"deliveryState,omitempty"`
	Picked         bool       `json:"picked,omitempty"`
	GoodsFen       int64      `json:"goodsFen,omitempty"`
	DeliveryFen    int64      `json:"deliveryFen,omitempty"`
	Origin         string     `json:"origin,omitempty"`
	DeliveryMode   string     `json:"deliveryMode,omitempty"`
	Start          *time.Time `json:"start,omitempty"`
	End            *time.Time `json:"end,omitempty"`
	ProposedStart  *time.Time `json:"proposedStart,omitempty"`
	ProposedEnd    *time.Time `json:"proposedEnd,omitempty"`
	ProposedByMe   bool       `json:"proposedByMe"`
	CanReview      bool       `json:"canReview"`
	Reviewed       bool       `json:"reviewed"`
	Freight        string     `json:"freight,omitempty"`
	Responsibility string     `json:"responsibility,omitempty"`
	CaseID         int64      `json:"caseId,string,omitempty"`
	Decision       string     `json:"decision,omitempty"`
	Explanation    string     `json:"explanation,omitempty"`
	HasChat        bool       `json:"hasChat"`
	Result
	Title       string     `json:"title"`
	Category    string     `json:"category"`
	Pickup      string     `json:"pickup"`
	Destination string     `json:"destination"`
	Details     string     `json:"details,omitempty"`
	Note        string     `json:"note,omitempty"`
	AmountFen   int64      `json:"amountFen"`
	Deadline    *time.Time `json:"deadline,omitempty"`
	Mine        bool       `json:"mine"`
	Requested   bool       `json:"requested"`
}

func (s Service) List(ctx context.Context, a Actor, f Filter, personal bool) ([]Summary, error) {
	sorts := map[string]string{"": "o.deadline ASC", "asc": "o.amount_fen ASC", "desc": "o.amount_fen DESC", "type": "o.category ASC"}
	switch f.State {
	case "":
	case "open", "active", "submitted", "completed", "cancelled", "expired", "cancelling", "disputed":
		if !personal {
			return nil, ErrInput
		}
	default:
		return nil, ErrInput
	}
	sort, ok := sorts[f.Sort]
	if !ok || f.Min < 0 || f.Max < 0 || (f.Max != 0 && f.Max < f.Min) || f.Before < 0 {
		return nil, ErrInput
	}
	return s.repo.list(ctx, a, f, personal, sort)
}

func (r repository) list(ctx context.Context, a Actor, f Filter, personal bool, sort string) ([]Summary, error) {
	items := []Summary{}
	q := r.db.WithContext(ctx).Table("hall_entries o").Where("o.school=?", a.School)
	cols := "o.id,o.version,'open' AS state,o.title,o.category,o.amount_fen,o.deadline,o.pickup,o.destination,o.owner_id=? AS mine"
	if personal {
		q = r.db.WithContext(ctx).Table("orders o").Where("o.school=?", a.School).
			Joins("LEFT JOIN errands e ON e.id=o.id LEFT JOIN buildings b ON b.school=o.school AND b.code=e.pickup LEFT JOIN buildings d ON d.school=o.school AND d.code=e.destination").
			Joins("LEFT JOIN deliveries g ON g.sale_id=o.id LEFT JOIN orders co ON co.id=g.child_id LEFT JOIN errands ce ON ce.id=co.id LEFT JOIN buildings origin ON origin.school=o.school AND origin.code=ce.pickup").
			Joins("LEFT JOIN subsidies sub ON sub.order_id=o.id AND NOT sub.reversal").
			Joins("LEFT JOIN deliveries link ON link.child_id=o.id").
			Joins("LEFT JOIN sales s ON s.order_id=o.id LEFT JOIN bookings k ON k.order_id=o.id LEFT JOIN booking_terms t ON t.order_id=o.id AND t.version=o.version AND NOT t.accepted")
		cols = `o.id,o.version,o.state,coalesce(e.title,k.title,s.title) AS title,coalesce(e.category,CASE WHEN k.order_id IS NOT NULL THEN 'skill' ELSE 'sale' END) AS category,s.delivery_mode,g.child_id AS delivery_id,CASE WHEN o.payer_id=? THEN sub.amount_fen END AS discount_fen,CASE WHEN o.payer_id=? AND link.sale_id IS NULL THEN o.amount_fen-coalesce(sub.amount_fen,0) END AS payable_fen,CASE WHEN o.payer_id=? THEN link.sale_id END AS sale_id,co.state AS delivery_state,
 (g.picked_at IS NOT NULL OR link.picked_at IS NOT NULL) AS picked,g.goods_fen,g.fee_fen AS delivery_fen,origin.name AS origin,o.amount_fen,o.deadline,
 coalesce(b.name,k.place,s.place) AS pickup,d.name AS destination,o.payer_id=? AS mine,k.starts_at AS start,k.ends_at AS "end",
 t.starts_at AS proposed_start,t.ends_at AS proposed_end,coalesce(t.author_id=?,false) AS proposed_by_me`
		if f.State != "" {
			q = q.Where("o.state=?", f.State)
		}
		if f.ID > 0 {
			q = q.Where("o.id=?", f.ID)
		}
		cols += ",o.provider_id IS NOT NULL AS has_chat,lc.id AS case_id,lc.decision,lc.freight,lc.explanation,lc.responsibility,rv.id IS NOT NULL AS reviewed,(o.state='completed' AND rv.id IS NULL AND ev.created_at+interval '168 hours'>now()) AS can_review"
		q = q.Joins("LEFT JOIN reviews rv ON rv.school=o.school AND rv.order_id=o.id AND rv.reviewer_id=?", a.ID).Joins("LEFT JOIN order_events ev ON ev.order_id=o.id AND ev.version=o.version")
		q = q.Joins("LEFT JOIN LATERAL (SELECT id,decision,freight,explanation,responsibility FROM cases WHERE order_id=coalesce(link.sale_id,o.id) AND school=o.school ORDER BY id DESC LIMIT 1) lc ON true")
		q = q.Where("(o.payer_id=? OR o.provider_id=?)", a.ID, a.ID).Select(cols+",coalesce(e.details,k.content,s.details) AS details,coalesce(e.note,k.note,s.note) AS note,coalesce(o.cancel_by=?,false) AS requested", a.ID, a.ID, a.ID, a.ID, a.ID, a.ID)
		if f.Before > 0 {
			q = q.Where("o.id<?", f.Before)
		}
	} else {
		q = q.Where("o.category<>'delivery' OR (o.owner_id<>? AND NOT EXISTS(SELECT FROM deliveries g JOIN orders seller ON seller.id=g.sale_id WHERE g.child_id=o.id AND seller.provider_id=?))", a.ID, a.ID)
		// 逐个候选检查发布资格。避免按每个校内账号重复扫描整个大厅。
		q = q.Select(cols, a.ID).Joins(`JOIN LATERAL (SELECT 1 FROM accounts p WHERE p.school=o.school AND p.id=o.owner_id
 AND p.verified_at IS NOT NULL AND NOT p.must_change_password AND (p.restricted_until IS NULL OR p.restricted_until<=now()) LIMIT 1) eligible ON true`)
		if f.Campus != "" {
			q = q.Where("o.campus_code=?", f.Campus)
		}
		if f.Building != "" {
			q = q.Where("(o.origin=? OR o.destination_code=?)", f.Building, f.Building)
		}
		if f.Category == "errand" {
			q = q.Where("o.category IN ?", []string{"pickup", "buy", "other", "delivery"})
		} else if f.Category != "" {
			q = q.Where("o.category=?", f.Category)
		}
		if f.Search != "" {
			q = q.Where("strpos(o.title,?)>0", f.Search)
		}
		if f.Max > 0 {
			q = q.Where("o.amount_fen<=?", f.Max)
		}
		q = q.Where("o.amount_fen>=?", f.Min).Order(sort)
		if f.Sort == "" {
			// 每种业务先过滤再按相同顺序各取 50 条，合并后取全局前 50。
			// 每个来源内编号唯一，跨来源同号再按类型打破平局。
			base := q.Order("o.id DESC").Limit(50).Session(&gorm.Session{})
			errands := base.Table("hall_errands o")
			skills := base.Table("hall_skills o")
			q = r.db.WithContext(ctx).Table("((?) UNION ALL (?)) o", errands, skills).Order(sort)
		}
	}
	err := q.Order("o.id DESC, category ASC").Limit(50).Scan(&items).Error
	return items, err
}
