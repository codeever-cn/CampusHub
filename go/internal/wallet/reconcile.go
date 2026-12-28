package wallet

import (
	"context"
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"

	"campushub/internal/request"
	"gorm.io/gorm"
)

type Finding struct {
	CanDelete  bool      `json:"canDelete"`
	OrderID    int64     `json:"orderId,string"`
	DetectedAt time.Time `json:"detectedAt"`
}
type AuditLine struct {
	ID             int64     `json:"id,string"`
	FundID         int64     `json:"fundId,string"`
	Role           string    `json:"role"`
	Kind           string    `json:"kind"`
	DeltaFen       int64     `json:"deltaFen"`
	FrozenDeltaFen int64     `json:"frozenDeltaFen"`
	CreatedAt      time.Time `json:"createdAt"`
}
type AuditSource struct {
	FundID            int64  `json:"fundId,string"`
	Source            string `json:"source"`
	AvailableFen      int64  `json:"availableFen"`
	FrozenFen         int64  `json:"frozenFen"`
	ComputedFen       int64  `json:"computedFen"`
	ComputedFrozenFen int64  `json:"computedFrozenFen"`
	HeldFen           int64  `json:"heldFen"`
	PartFen           int64  `json:"partFen"`
	ChargedFen        int64  `json:"chargedFen"`
	Consistent        bool   `json:"consistent"`
}
type AuditNote struct {
	ID         int64     `json:"id,string"`
	Version    int       `json:"version"`
	Conclusion string    `json:"conclusion"`
	CreatedAt  time.Time `json:"createdAt"`
}
type Conclusion struct {
	OrderID    int64  `json:"orderId,string"`
	Version    int    `json:"version"`
	Conclusion string `json:"conclusion"`
}
type Report struct {
	OrderID     int64         `json:"orderId,string"`
	DeliveryID  int64         `json:"deliveryId,string,omitempty"`
	State       string        `json:"state"`
	Version     int           `json:"version"`
	GrossFen    int64         `json:"grossFen"`
	DiscountFen int64         `json:"discountFen"`
	ReversedFen int64         `json:"reversedFen"`
	DeliveryFen int64         `json:"deliveryFen"`
	PaidFen     int64         `json:"paidFen"`
	FrozenFen   int64         `json:"frozenFen"`
	IncomeFen   int64         `json:"incomeFen"`
	Consistent  bool          `json:"consistent"`
	Sources     []AuditSource `json:"sources" gorm:"-"`
	Lines       []AuditLine   `json:"lines" gorm:"-"`
	Notes       []AuditNote   `json:"notes" gorm:"-"`
}

// 只输出本单的分录以及相关来源的汇总，不向核查端返回账号或其他订单详情。
func (s Service) Findings(ctx context.Context, school string) ([]Finding, error) {
	rows := []Finding{}
	err := s.repo.db.WithContext(ctx).Raw(`SELECT c.order_id,c.detected_at,o.state IN ('completed','cancelled','expired')
 AND EXISTS (SELECT FROM wallet_audits w WHERE w.school=c.school AND w.order_id=c.order_id AND w.conclusion<>'' AND w.created_at>=c.detected_at) AS can_delete
 FROM reconciliation_cases c JOIN orders o ON o.school=c.school AND o.id=c.order_id
 WHERE c.school=? AND NOT EXISTS (SELECT FROM admin_trash x WHERE x.school=c.school AND x.kind='finding' AND x.target_id=c.order_id)
 ORDER BY c.detected_at DESC LIMIT 100`, school).Scan(&rows).Error
	return rows, err
}
func (s Service) Reconcile(ctx context.Context, actor Owner, id int64) (Report, error) {
	var out Report
	if id <= 0 {
		return out, ErrInput
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		r := repository{tx}
		var err error
		out, err = r.inspect(actor.School, id)
		if err != nil {
			return err
		}
		_, err = r.audit(actor, out, "")
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	return out, err
}
func (s Service) Record(ctx context.Context, actor Owner, key string, in Conclusion) (AuditNote, error) {
	var out AuditNote
	in.Conclusion = strings.TrimSpace(in.Conclusion)
	if !keyFormat.MatchString(key) || in.OrderID <= 0 || in.Version <= 0 || in.Conclusion == "" || strings.ContainsRune(in.Conclusion, 0) || utf8.RuneCountInString(in.Conclusion) > 500 {
		return out, ErrInput
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		out, err = request.Once(tx, request.Key{School: actor.School, ActorID: actor.ID, Action: "audit-note", RequestID: key}, in, func() (AuditNote, error) {
			r := repository{tx}
			if err := r.checkVersion(actor.School, in); err != nil {
				return AuditNote{}, err
			}
			report, err := r.inspect(actor.School, in.OrderID)
			if err != nil {
				return AuditNote{}, err
			}
			if report.OrderID != in.OrderID || report.Version != in.Version {
				return AuditNote{}, request.ErrConflict
			}
			return r.audit(actor, report, in.Conclusion)
		})
		return err
	})
	return out, err
}

func (p *Report) compare(hold, freight string, valid bool) {
	expected := p.GrossFen - p.DiscountFen
	var frozen, released, parts, seller, runner int64
	for i := range p.Sources {
		f := &p.Sources[i]
		f.Consistent = f.AvailableFen == f.ComputedFen && f.FrozenFen == f.ComputedFrozenFen && f.FrozenFen == f.HeldFen && f.PartFen == f.ChargedFen
		valid = valid && f.Consistent
		parts += f.PartFen
	}
	for _, l := range p.Lines {
		p.FrozenFen += l.FrozenDeltaFen
		switch l.Kind {
		case "freeze":
			frozen += l.FrozenDeltaFen
			valid = valid && l.Role == "payer" && l.DeltaFen < 0 && l.DeltaFen == -l.FrozenDeltaFen
		case "release":
			released += l.DeltaFen
			valid = valid && l.Role == "payer" && l.DeltaFen > 0 && l.DeltaFen == -l.FrozenDeltaFen
		case "settlement":
			p.PaidFen -= l.FrozenDeltaFen
			valid = valid && l.Role == "payer" && l.DeltaFen == 0 && l.FrozenDeltaFen < 0
		case "income":
			valid = valid && l.DeltaFen > 0 && l.FrozenDeltaFen == 0
			if l.Role == "courier" {
				runner += l.DeltaFen
			} else if l.Role == "provider" {
				seller += l.DeltaFen
			} else {
				valid = false
			}
		default:
			valid = false
		}
	}
	p.IncomeFen = seller + runner
	valid = valid && parts == expected && frozen == expected && expected > 0
	switch p.State {
	case "completed":
		valid = valid && hold == "settled" && seller == p.GrossFen-p.DeliveryFen && runner == p.DeliveryFen && p.ReversedFen == 0 && p.FrozenFen == 0 && released == 0
	case "cancelled", "expired":
		fee := int64(0)
		status := "released"
		if freight == "pay" {
			fee = p.DeliveryFen
			status = "settled"
		}
		valid = valid && hold == status && seller == 0 && runner == fee && released == expected-fee && p.ReversedFen == p.DiscountFen && p.FrozenFen == 0
	default:
		valid = valid && hold == "held" && p.FrozenFen == expected && p.IncomeFen == 0 && p.ReversedFen == 0 && released == 0
	}
	p.Consistent = valid && p.PaidFen+p.DiscountFen-p.ReversedFen == p.IncomeFen+p.pendingSubsidy()
}
func (p Report) pendingSubsidy() int64 {
	if p.FrozenFen > 0 {
		return p.DiscountFen
	}
	return 0
}
