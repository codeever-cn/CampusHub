package order

import (
	"campushub/internal/credit"
	"campushub/internal/wallet"
)

func (r repository) resolveGroup(g *deliveryGroup, a Actor, id int64, in Resolution) (Result, error) {
	root, child := &g.Sale, &g.Child
	if in.Decision == "complete" {
		return Result{}, ErrForbidden
	}
	if in.Responsibility == "courier" && child.ProviderID == 0 {
		return Result{}, ErrInput
	}
	if in.Decision == "cancel" && g.Picked {
		if !in.Returned || (in.Freight != "refund" && in.Freight != "pay") {
			return Result{}, ErrInput
		}
	} else if in.Returned || in.Freight != "" {
		return Result{}, ErrInput
	}
	switch in.Decision {
	case "continue":
		root.State, root.ResumeState = root.ResumeState, ""
		child.State, child.ResumeState = child.ResumeState, ""
	case "cancel":
		if in.Freight == "pay" {
			owner := wallet.Owner{School: a.School, ID: root.PayerID}
			courier := wallet.Payout{Owner: wallet.Owner{School: a.School, ID: child.ProviderID}, AmountFen: g.FeeFen}
			if err := wallet.PayFreight(r.db, owner, root.ID, root.AmountFen, courier); err != nil {
				return Result{}, err
			}
			g.cancelled()
		} else if err := r.cancelGroup(g); err != nil {
			return Result{}, err
		}
		liable, role := root, in.Responsibility
		if role == "courier" {
			liable, role = child, "provider"
		}
		if err := credit.Outcome(r.db, a.School, liable.ID, liable.PayerID, liable.ProviderID, id, role); err != nil {
			return Result{}, err
		}
	default:
		return Result{}, ErrInput
	}
	if err := r.closeCase(a, id, in); err != nil {
		return Result{}, err
	}
	return r.saveGroup(g, a.ID, root.ID, false)
}
