package order

import (
	"context"
	"strings"
	"unicode/utf8"

	"campushub/internal/credit"
	"campushub/internal/wallet"
)

type Statement struct {
	Courier      bool   `json:"courier"`
	SchoolReview bool   `json:"schoolReview"`
	Payer        bool   `json:"payer"`
	Note         string `json:"note"`
	Evidence     string `json:"evidence,omitempty"`
}
type Case struct {
	Courier      bool        `json:"courier"`
	HasCourier   bool        `json:"hasCourier"`
	DeliveryID   int64       `json:"deliveryId,string,omitempty"`
	Picked       bool        `json:"picked"`
	DeliveryFen  int64       `json:"deliveryFen,omitempty"`
	Kind         string      `json:"kind"`
	SchoolReview bool        `json:"schoolReview"`
	Payer        bool        `json:"payer"`
	Statements   []Statement `json:"statements" gorm:"serializer:json"`
	ID           int64       `json:"id,string"`
	OrderID      int64       `json:"orderId,string"`
	Version      int         `json:"version"`
	Title        string      `json:"title"`
	Reason       string      `json:"reason"`
	Evidence     string      `json:"evidence,omitempty"`
	AmountFen    int64       `json:"amountFen"`
}
type Resolution struct {
	Returned       bool   `json:"returned,omitempty"`
	Freight        string `json:"freight,omitempty"`
	Responsibility string `json:"responsibility"`
	Decision       string `json:"decision"`
	Reason         string `json:"reason"`
	Version        int    `json:"version"`
}

func (r repository) open(row record, a Actor, in Action) error {
	reason := strings.TrimSpace(in.Note)
	if reason == "" || utf8.RuneCountInString(reason) > 500 || in.EvidenceID < 0 {
		return ErrInput
	}
	proofOrder := row.ID
	if in.ID != 0 {
		proofOrder = in.ID
	}
	res := r.db.Exec(`INSERT INTO cases(school,order_id,opened_by,reason,evidence_id,delivery_id)
 SELECT ?,?,?,?,NULLIF(?::bigint,0),NULLIF(?::bigint,?::bigint) WHERE ?::bigint=0 OR EXISTS(SELECT FROM messages WHERE school=? AND order_id=? AND id=?)`, a.School, row.ID, a.ID, reason, in.EvidenceID, proofOrder, row.ID, in.EvidenceID, a.School, proofOrder, in.EvidenceID)
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrInput
	}
	return res.Error
}

func (r repository) supplement(row record, a Actor, in Action) error {
	note := strings.TrimSpace(in.Note)
	if note == "" || utf8.RuneCountInString(note) > 500 || in.EvidenceID < 0 {
		return ErrInput
	}
	proofOrder := row.ID
	if in.ID != 0 {
		proofOrder = in.ID
	}
	res := r.db.Exec(`INSERT INTO case_statements(school,order_id,case_id,version,author_id,note,evidence_id,delivery_id)
 SELECT school,order_id,id,?,?,?,NULLIF(?::bigint,0),NULLIF(?::bigint,?::bigint) FROM cases
 WHERE school=? AND order_id=? AND decision IS NULL AND
 (?::bigint=0 OR EXISTS(SELECT FROM messages WHERE school=? AND order_id=? AND id=?))`,
		row.Version+1, a.ID, note, in.EvidenceID, proofOrder, row.ID, a.School, row.ID, in.EvidenceID, a.School, proofOrder, in.EvidenceID)
	if res.Error == nil && res.RowsAffected != 1 {
		return ErrInput
	}
	return res.Error
}
func (s Service) Cases(ctx context.Context, a Actor) ([]Case, error) {
	return s.repo.pending(ctx, a.School)
}
func (r repository) pending(ctx context.Context, school string) ([]Case, error) {
	rows := []Case{}
	err := r.db.WithContext(ctx).Raw(`SELECT c.id,c.order_id,o.version,e.kind,e.title,c.reason,m.body AS evidence,o.amount_fen-coalesce(sub.amount_fen,0) AS amount_fen,g.child_id AS delivery_id,g.picked_at IS NOT NULL AS picked,g.fee_fen AS delivery_fen,co.provider_id IS NOT NULL AS has_courier,
 c.opened_by=co.provider_id AS courier,c.opened_by NOT IN (o.payer_id,o.provider_id,coalesce(co.provider_id,0)) AS school_review,c.opened_by=o.payer_id AS payer,
 COALESCE((SELECT json_agg(json_build_object('courier',coalesce(s.author_id=co.provider_id,false),'schoolReview',s.author_id NOT IN (o.payer_id,o.provider_id,coalesce(co.provider_id,0)),'payer',s.author_id=o.payer_id,'note',s.note,'evidence',proof.body) ORDER BY s.version)
 FROM case_statements s LEFT JOIN messages proof ON proof.school=s.school AND proof.order_id=s.proof_order_id AND proof.id=s.evidence_id
 WHERE s.case_id=c.id),'[]') AS statements
 FROM cases c JOIN orders o ON o.id=c.order_id JOIN service_titles e ON e.id=o.id
 LEFT JOIN subsidies sub ON sub.order_id=o.id AND NOT sub.reversal
 LEFT JOIN deliveries g ON g.sale_id=o.id LEFT JOIN orders co ON co.id=g.child_id
 LEFT JOIN messages m ON m.school=c.school AND m.order_id=c.proof_order_id AND m.id=c.evidence_id
 WHERE c.school=? AND c.decision IS NULL ORDER BY c.id LIMIT 100`, school).Scan(&rows).Error
	return rows, err
}

func (r repository) caseOrder(a Actor, id int64) (int64, error) {
	var orderID int64
	err := r.db.Raw("SELECT order_id FROM cases WHERE school=? AND id=?", a.School, id).Scan(&orderID).Error
	if err == nil && orderID == 0 {
		return 0, ErrMissing
	}
	return orderID, err
}
func (r repository) closeCase(a Actor, id int64, in Resolution) error {
	res := r.db.Exec("UPDATE cases SET returned=?,freight=?,decision=?,responsibility=?,explanation=?,resolver_id=?,resolved_at=now() WHERE school=? AND id=? AND decision IS NULL", in.Returned, in.Freight, in.Decision, in.Responsibility, in.Reason, a.ID, a.School, id)
	if res.Error == nil && res.RowsAffected != 1 {
		return ErrConflict
	}
	return res.Error
}

// Resolve 由已核验 case.resolve 授权的入口调用，只接受同校案件。
func (s Service) Resolve(ctx context.Context, a Actor, key string, id int64, in Resolution) (Result, error) {
	switch in.Responsibility {
	case "none", "payer", "provider", "both", "courier":
	default:
		return Result{}, ErrInput
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if id <= 0 || in.Version <= 0 || in.Reason == "" || utf8.RuneCountInString(in.Reason) > 500 {
		return Result{}, ErrInput
	}
	var orderID int64
	out, err := s.write(ctx, a, key, "resolve", struct {
		ID         int64
		Resolution Resolution
	}{id, in}, func(r repository) (Result, error) {
		var err error
		orderID, err = r.caseOrder(a, id)
		if err != nil {
			return Result{}, err
		}
		row, err := r.lock(a.School, orderID)
		if err != nil {
			return Result{}, err
		}
		if row.State != "disputed" || row.Version != in.Version {
			return Result{}, ErrConflict
		}
		if row.HasDelivery {
			g, err := r.group(a.School, row.ID)
			if err != nil {
				return Result{}, err
			}
			if g == nil || g.Child.State != "disputed" {
				return Result{}, ErrConflict
			}
			return r.resolveGroup(g, a, id, in)
		}
		if row.Delivery || in.Returned || in.Freight != "" || in.Responsibility == "courier" {
			return Result{}, ErrInput
		}
		payer := wallet.Owner{School: a.School, ID: row.PayerID}
		switch in.Decision {
		case "continue":
			row.State = row.ResumeState
		case "cancel":
			row.State = "cancelled"
			err = wallet.Release(r.db, payer, row.ID, row.AmountFen)
		case "complete":
			if row.Booking || row.Sale {
				return Result{}, ErrForbidden
			}
			row.State = "completed"
			err = wallet.Settle(r.db, payer, wallet.Owner{School: a.School, ID: row.ProviderID}, row.ID, row.AmountFen)
		default:
			return Result{}, ErrInput
		}
		if err != nil {
			return Result{}, err
		}
		row.ResumeState = ""
		if err = r.closeCase(a, id, in); err != nil {
			return Result{}, err
		}
		if in.Decision == "cancel" {
			if err = credit.Outcome(r.db, a.School, row.ID, row.PayerID, row.ProviderID, id, in.Responsibility); err != nil {
				return Result{}, err
			}
		}
		return r.save(row, a.ID, false)
	})
	if err == wallet.ErrHold {
		if e := s.repo.flag(ctx, a.School, orderID); e != nil {
			return Result{}, e
		}
	}
	return out, err
}
