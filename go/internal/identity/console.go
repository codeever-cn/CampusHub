package identity

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"campushub/internal/admin"
	"gorm.io/gorm"
)

type consoleFilter struct {
	Query  string `form:"q"`
	Before int64  `form:"before"`
	State  string `form:"state"`
	Kind   string `form:"kind"`
	ID     int64  `form:"-"`
}
type orderSummary struct {
	ID          int64       `json:"id,string"`
	State       string      `json:"state"`
	Title       string      `json:"title"`
	Kind        string      `json:"kind"`
	CreatedAt   time.Time   `json:"createdAt"`
	PayerID     int64       `json:"payerId,string"`
	ProviderID  int64       `json:"providerId,string,omitempty"`
	LinkedID    int64       `json:"linkedId,string,omitempty"`
	GrossFen    int64       `json:"grossFen"`
	FeeFen      int64       `json:"feeFen"`
	DiscountFen int64       `json:"discountFen"`
	Picked      bool        `json:"picked"`
	Events      []orderStep `json:"events,omitempty" gorm:"-"`
}
type orderStep struct {
	State     string    `json:"state"`
	CreatedAt time.Time `json:"createdAt"`
}

const consoleKind = "CASE WHEN child.child_id IS NULL THEN t.kind ELSE 'delivery' END"

func (s *Service) consoleOrders(ctx context.Context, p Principal, f consoleFilter) ([]orderSummary, error) {
	f.Query = strings.TrimSpace(f.Query)
	if f.Before < 0 || utf8.RuneCountInString(f.Query) > 60 || strings.ContainsRune(f.Query, 0) ||
		!slices.Contains([]string{"", "errand", "skill", "sale", "delivery"}, f.Kind) ||
		!slices.Contains([]string{"", "open", "active", "submitted", "cancelling", "completed", "cancelled", "expired", "disputed"}, f.State) {
		return nil, errInput
	}
	return s.repo.orderSummaries(ctx, p.School, f)
}
func (s *Service) consoleOrder(ctx context.Context, p Principal, id int64) (orderSummary, error) {
	rows, err := s.repo.orderSummaries(ctx, p.School, consoleFilter{ID: id})
	if err != nil {
		return orderSummary{}, err
	}
	if len(rows) == 0 {
		return orderSummary{}, errMissing
	}
	result := rows[0]
	result.Events, err = s.repo.orderSteps(ctx, p.School, id)
	return result, err
}
func (r repository) orderSteps(ctx context.Context, school string, id int64) ([]orderStep, error) {
	out := []orderStep{}
	err := r.db.WithContext(ctx).Raw(`SELECT e.state,e.created_at FROM order_events e JOIN orders o ON o.id=e.order_id
 WHERE o.school=? AND o.id=? ORDER BY e.version DESC LIMIT 100`, school, id).Scan(&out).Error
	return out, err
}
func (r repository) orderSummaries(ctx context.Context, school string, f consoleFilter) ([]orderSummary, error) {
	out := []orderSummary{}
	q := r.db.WithContext(ctx).Table("orders o").
		Joins("JOIN service_titles t ON t.id=o.id AND t.school=o.school").
		Joins("LEFT JOIN deliveries child ON child.child_id=o.id").
		Joins("LEFT JOIN deliveries sale ON sale.sale_id=o.id").
		Joins("LEFT JOIN subsidies sub ON sub.order_id=o.id AND NOT sub.reversal").
		Where("o.school=? AND NOT EXISTS (SELECT FROM admin_trash x WHERE x.school=o.school AND x.kind='order' AND x.target_id=o.id)", school)
	if f.ID != 0 {
		q = q.Where("o.id=?", f.ID)
	}
	if f.Before != 0 {
		q = q.Where("o.id<?", f.Before)
	}
	if f.Kind != "" {
		q = q.Where(consoleKind+"=?", f.Kind)
	}
	if f.State != "" {
		q = q.Where("o.state=?", f.State)
	}
	if f.Query != "" {
		q = q.Where("(o.id::text=? OR strpos(lower(t.title),lower(?))>0)", f.Query, f.Query)
	}
	err := q.Select(`o.id,o.state,t.title,o.created_at,o.payer_id,o.provider_id,o.amount_fen AS gross_fen,
 CASE WHEN NOT EXISTS(SELECT FROM admin_trash x WHERE x.school=o.school AND x.kind='order' AND x.target_id=coalesce(child.sale_id,sale.child_id))
 THEN coalesce(child.sale_id,sale.child_id) END AS linked_id,sale.fee_fen,sub.amount_fen AS discount_fen,
 coalesce(child.picked_at,sale.picked_at) IS NOT NULL AS picked,` + consoleKind + " AS kind").Order("o.id DESC").Limit(50).Scan(&out).Error
	return out, err
}

type dayPoint struct {
	Date      string `json:"date"`
	Created   int64  `json:"created"`
	Completed int64  `json:"completed"`
	Verified  int64  `json:"verified"`
	IncomeFen int64  `json:"incomeFen"`
	OpenCases int64  `json:"openCases"`
}
type distribution struct {
	Name  string `json:"name"`
	Total int64  `json:"total"`
}
type consoleMetrics struct {
	dayPoint
	Trend    []dayPoint     `json:"trend"`
	Kinds    []distribution `json:"kinds"`
	Areas    []distribution `json:"areas"`
	Finished admin.Daily    `json:"finished"`
}

func (s *Service) dashboard(ctx context.Context, p Principal, date string) (consoleMetrics, error) {
	// 日报、趋势和分布共享只读快照，避免刷新期间新订单导致图表合计不一致。
	var out consoleMetrics
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		out, err = (repository{tx}).consoleSnapshot(ctx, p.School, date)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return out, err
}

func (r repository) consoleSnapshot(ctx context.Context, school, date string) (consoleMetrics, error) {
	var out consoleMetrics
	daily, err := admin.NewService(r.db).Daily(ctx, school, date)
	if err == admin.ErrDate {
		return out, errInput
	}
	if err != nil {
		return out, err
	}
	start, _ := time.ParseInLocation(time.DateOnly, daily.Date, time.FixedZone("CST", 8*3600))
	out.Finished = daily
	out.Trend, err = r.series(ctx, school, start)
	if err != nil {
		return out, err
	}
	if len(out.Trend) != 7 {
		return out, errConflict
	}
	out.dayPoint = out.Trend[6]
	out.Kinds, out.Areas, err = r.distribution(ctx, school, start)
	return out, err
}
func (r repository) series(ctx context.Context, school string, start time.Time) ([]dayPoint, error) {
	rows := []dayPoint{}
	err := r.db.WithContext(ctx).Raw(`WITH periods AS (
 SELECT ?::timestamptz - n*interval '24 hours' AS lo, ?::text AS school FROM generate_series(0,6) n
 ), days AS (SELECT *,lo+interval '24 hours' AS hi FROM periods)
 SELECT to_char(lo AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD') AS date,
 (SELECT count(*) FROM orders WHERE school=d.school AND created_at>=lo AND created_at<hi) AS created,
 (SELECT count(DISTINCT e.order_id) FROM order_events e JOIN orders o ON o.id=e.order_id WHERE o.school=d.school AND e.state='completed' AND e.created_at>=lo AND e.created_at<hi) AS completed,
 (SELECT count(*) FROM accounts WHERE school=d.school AND role='student' AND verified_at>=lo AND verified_at<hi) AS verified,
 (SELECT coalesce(sum(delta_fen),0) FROM ledger WHERE school=d.school AND kind='income' AND created_at>=lo AND created_at<hi) AS income_fen,
 (SELECT count(DISTINCT order_id) FROM cases WHERE school=d.school AND created_at<hi AND (resolved_at IS NULL OR resolved_at>=hi)) AS open_cases
 FROM days d ORDER BY lo`, start, school).Scan(&rows).Error
	return rows, err
}
func (r repository) distribution(ctx context.Context, school string, start time.Time) ([]distribution, []distribution, error) {
	type bucket struct {
		Kind, Area string
		Total      int64
	}
	rows := []bucket{}
	// 按可识别的公共区域统计，不返回楼栋、定位或交接说明。
	err := r.db.WithContext(ctx).Raw(`SELECT `+consoleKind+` AS kind,coalesce(b.area, NULLIF(split_part(k.place,' · ',2),''),'未指定区域') AS area,count(*) AS total
 FROM orders o JOIN service_titles t ON t.id=o.id AND t.school=o.school
 LEFT JOIN deliveries child ON child.child_id=o.id
 LEFT JOIN errands e ON e.id=o.id
 LEFT JOIN bookings k ON k.order_id=o.id
 LEFT JOIN sales s ON s.order_id=o.id
 LEFT JOIN posts p ON p.id=s.item_id
 LEFT JOIN buildings b ON b.school=o.school AND b.code=coalesce(e.pickup,p.origin)
 WHERE o.school=? AND o.created_at>=? AND o.created_at<? GROUP BY 1,2`, school, start, start.Add(24*time.Hour)).Scan(&rows).Error
	fold := func(area bool) []distribution {
		counts := map[string]int64{}
		for _, b := range rows {
			key := b.Kind
			if area {
				key = b.Area
			}
			counts[key] += b.Total
		}
		result := []distribution{}
		for name, count := range counts {
			result = append(result, distribution{name, count})
		}
		slices.SortFunc(result, func(a, b distribution) int {
			if a.Total == b.Total {
				return strings.Compare(a.Name, b.Name)
			}
			if a.Total > b.Total {
				return -1
			}
			return 1
		})
		return result
	}
	return fold(false), fold(true), err
}
