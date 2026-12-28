package order

import "campushub/internal/wallet"

func (r repository) groupAction(g *deliveryGroup, a Actor, in Action) (Result, error) {
	root, child := &g.Sale, &g.Child
	sub := in.ID == child.ID
	target := root
	if sub {
		target = child
	}
	if (in.Action != "accept" || !sub) && a.ID != target.PayerID && a.ID != target.ProviderID {
		return Result{}, ErrMissing
	}
	if in.Version != target.Version {
		return Result{}, ErrConflict
	}
	var err error
	switch in.Action {
	case "accept":
		if !sub {
			return Result{}, ErrForbidden
		}
		err = r.acceptDelivery(g, a)
	case "pickup", "submit":
		if !sub {
			return Result{}, ErrForbidden
		}
		err = r.dispatch(g, a, in)
	case "confirm":
		if sub {
			return Result{}, ErrForbidden
		}
		err = r.confirmDelivery(g, a)
	case "appeal", "supplement":
		if in.Action == "appeal" {
			err = r.pauseGroup(g, a, in)
		} else if root.State == "disputed" {
			err = r.supplement(*root, a, in)
		} else {
			return Result{}, ErrConflict
		}
	case "cancel", "agree", "reject", "withdraw":
		if sub {
			return Result{}, ErrForbidden
		}
		err = r.negotiate(g, a, in.Action)
	default:
		return Result{}, ErrForbidden
	}
	if err != nil {
		return Result{}, err
	}
	return r.saveGroup(g, a.ID, in.ID, in.Action == "accept")
}

func (r repository) negotiate(g *deliveryGroup, a Actor, action string) error {
	root, child := &g.Sale, &g.Child
	if g.Picked {
		return ErrConflict
	}
	if action == "cancel" {
		if root.State != "active" || child.State != "active" && child.State != "open" || child.State == "open" && child.Expired {
			return ErrConflict
		}
		root.ResumeState, root.CancelBy, root.State = root.State, a.ID, "cancelling"
		child.ResumeState, child.State = child.State, "cancelling"
		return nil
	}
	if root.State != "cancelling" || child.State != "cancelling" {
		return ErrConflict
	}
	if (action == "withdraw") != (root.CancelBy == a.ID) {
		return ErrForbidden
	}
	if action == "agree" {
		return r.cancelGroup(g)
	}
	root.State, root.ResumeState, root.CancelBy = root.ResumeState, "", 0
	child.State, child.ResumeState = child.ResumeState, ""
	return nil
}

func (r repository) cancelGroup(g *deliveryGroup) error {
	root := &g.Sale
	if err := wallet.Release(r.db, wallet.Owner{School: root.School, ID: root.PayerID}, root.ID, root.AmountFen); err != nil {
		return err
	}
	g.cancelled()
	return nil
}
func (g *deliveryGroup) cancelled() {
	for _, row := range []*record{&g.Sale, &g.Child} {
		row.State, row.ResumeState, row.CancelBy = "cancelled", "", 0
	}
}
