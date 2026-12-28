package identity

import (
	"context"
	"strings"
	"time"

	"campushub/internal/market"
	"campushub/internal/request"
	"campushub/internal/skill"
)

// 仅允许从业务模块删除，不能指定学校、操作人或任意表名。
var recycleGrants = map[string]Action{
	"order": ReadOrders, "case": ResolveCase, "audit": AuditWallet, "finding": AuditWallet,
	"batch": ImportRoster, "campaign": ManagePromotion,
	"skill": ModerateContent, "post": ModerateContent, "errand": ModerateContent,
}

type recycleCommand struct {
	Kind      string `json:"kind"`
	TargetID  int64  `json:"targetId,string"`
	Action    string `json:"action"`
	RemovalID int64  `json:"removalId,string,omitempty"`
	Version   int    `json:"version,omitempty"`
	Reason    string `json:"reason"`
}
type recycleReceipt struct {
	RemovalID int64 `json:"removalId,string"`
	Affected  int   `json:"affected"`
}
type trashItem struct {
	RemovalID int64     `json:"removalId,string"`
	Affected  int       `json:"affected"`
	TargetID  int64     `json:"targetId,string"`
	ActorID   int64     `json:"actorId,string"`
	Reason    string    `json:"reason"`
	DeletedAt time.Time `json:"deletedAt"`
}
type closedCase struct {
	ID         int64     `json:"id,string"`
	OrderID    int64     `json:"orderId,string"`
	Title      string    `json:"title"`
	Decision   string    `json:"decision"`
	ResolvedAt time.Time `json:"resolvedAt"`
}

func (s *Service) recycleAccess(p Principal, kind string) error {
	permission, ok := recycleGrants[kind]
	if !ok {
		return errInput
	}
	return p.Authorize(s.school, permission)
}
func (s *Service) trash(ctx context.Context, p Principal, kind string, before int64) ([]trashItem, error) {
	if err := s.recycleAccess(p, kind); err != nil {
		return nil, err
	}
	if before < 0 {
		return nil, errInput
	}
	return s.repo.trash(ctx, p.School, kind, before)
}
func (r repository) trash(ctx context.Context, school, kind string, before int64) ([]trashItem, error) {
	items := []trashItem{}
	q := r.db.WithContext(ctx).Table("admin_trash").Select("id AS removal_id,target_id,actor_id,deleted_at,reason,affected").Where("school=? AND kind=?", school, kind)
	if before > 0 {
		q = q.Where("id<?", before)
	}
	err := q.Order("id DESC").Limit(50).Scan(&items).Error
	return items, err
}
func (r repository) closedCases(ctx context.Context, school string, before int64) ([]closedCase, error) {
	items := []closedCase{}
	q := r.db.WithContext(ctx).Table("cases c").Select("c.id,c.order_id,t.title,c.decision,c.resolved_at").
		Joins("JOIN service_titles t ON t.school=c.school AND t.id=c.order_id").
		Where("c.school=? AND c.resolved_at IS NOT NULL AND NOT EXISTS (SELECT FROM admin_trash a WHERE a.school=c.school AND a.kind='case' AND a.target_id=c.id)", school)
	if before > 0 {
		q = q.Where("c.id<?", before)
	}
	err := q.Order("c.id DESC").Limit(50).Scan(&items).Error
	return items, err
}

func (s *Service) recycle(ctx context.Context, p Principal, key string, in recycleCommand) (recycleReceipt, error) {
	var out recycleReceipt
	if err := s.recycleAccess(p, in.Kind); err != nil {
		return out, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if !identifier.MatchString(key) || !recordText(in.Reason, 200) || in.TargetID <= 0 {
		return out, errInput
	}
	switch in.Action {
	case "delete":
		versioned := in.Kind == "campaign" || in.Kind == "post" || in.Kind == "skill" || in.Kind == "errand"
		if in.RemovalID != 0 || in.Version < 0 || versioned != (in.Version > 0) {
			return out, errInput
		}
	case "restore":
		if in.RemovalID <= 0 || in.Version != 0 {
			return out, errInput
		}
	default:
		return out, errInput
	}
	err := s.repo.transaction(ctx, func(r repository) error {
		var err error
		out, err = request.Once(r.db, request.Key{School: p.School, ActorID: p.ID, Action: "admin.recycle", RequestID: key}, in, func() (recycleReceipt, error) {
			if in.Kind == "batch" {
				if err := r.lockRosterSchool(p.School); err != nil {
					return recycleReceipt{}, err
				}
			}
			if in.Action == "restore" {
				return r.restoreItem(p, in)
			}
			return r.removeItem(p, in)
		})
		return err
	})
	return out, err
}

// 在同一事务中锁定实际目标，检查学校、终态与版本，再更新展示状态和审计记录。
func (r repository) removeItem(p Principal, in recycleCommand) (recycleReceipt, error) {
	var out recycleReceipt
	var query string
	switch in.Kind {
	case "order":
		query = "SELECT state IN ('completed','cancelled','expired') AS eligible FROM orders WHERE school=? AND id=? FOR UPDATE"
	case "case":
		query = "SELECT resolved_at IS NOT NULL AS eligible FROM cases WHERE school=? AND id=? FOR UPDATE"
	case "audit":
		query = `SELECT o.state IN ('completed','cancelled','expired') AS eligible FROM wallet_audits w
   JOIN orders o ON o.school=w.school AND o.id=w.order_id WHERE w.school=? AND w.id=? AND w.conclusion<>'' FOR UPDATE OF o`
	case "finding":
		query = `SELECT o.state IN ('completed','cancelled','expired') AND EXISTS
   (SELECT FROM wallet_audits w WHERE w.school=o.school AND w.order_id=o.id AND w.conclusion<>'' AND w.created_at>=c.detected_at) AS eligible
   FROM reconciliation_cases c JOIN orders o ON o.school=c.school AND o.id=c.order_id WHERE c.school=? AND c.order_id=? FOR UPDATE OF o`
	case "batch":
		query = "SELECT true AS eligible FROM import_batches WHERE school=? AND id=? FOR UPDATE"
	case "campaign":
		query = "SELECT true AS eligible,version FROM campaigns WHERE school=? AND id=? FOR UPDATE"
	case "post":
		query = "SELECT stock<>'reserved' AS eligible,version,visible AS active FROM posts WHERE school=? AND id=? FOR UPDATE"
	case "skill":
		query = "SELECT true AS eligible,version,active FROM skills WHERE school=? AND id=? FOR UPDATE"
	case "errand":
		query = `SELECT o.state IN ('completed','cancelled','expired') AS eligible,o.version FROM orders o
   JOIN errands e ON e.school=o.school AND e.id=o.id WHERE o.school=? AND o.id=? AND e.category<>'delivery' FOR UPDATE OF o`
	default:
		return out, errInput
	}
	var target struct {
		Eligible, Active bool
		Version          int
	}
	res := r.db.Raw(query, p.School, in.TargetID).Scan(&target)
	if res.Error != nil {
		return out, res.Error
	}
	if res.RowsAffected != 1 {
		return out, errMissing
	}
	if !target.Eligible || target.Version != in.Version {
		return out, errConflict
	}
	// 先完成业务下架。后续若写入回收站失败，下架和关联变更一并回滚。
	switch in.Kind {
	case "campaign":
		if err := r.db.Exec("UPDATE campaigns SET enabled=false,version=version+1 WHERE school=? AND id=?", p.School, in.TargetID).Error; err != nil {
			return out, err
		}
	case "post":
		if target.Active {
			if _, err := market.Remove(r.db, market.Actor{School: p.School, ID: p.ID}, market.Removal{ID: in.TargetID, Version: in.Version, Reason: in.Reason}); err != nil {
				return out, err
			}
		}
	case "skill":
		if target.Active {
			if err := skill.WithdrawForArchive(r.db, p.School, p.ID, skill.Moderation{ID: in.TargetID, Version: in.Version, Reason: in.Reason}); err != nil {
				return out, err
			}
		}
	}
	res = r.db.Raw(`INSERT INTO admin_removals(school,kind,target_id,actor_id,reason)
 VALUES(?,?,?,?,?) ON CONFLICT DO NOTHING RETURNING id AS removal_id,affected`, p.School, in.Kind, in.TargetID, p.ID, in.Reason).Scan(&out)
	if res.Error != nil {
		return out, res.Error
	}
	if res.RowsAffected != 1 {
		return out, errConflict
	}
	if in.Kind == "batch" {
		n, err := r.changeBatchRows(p, in, out.RemovalID)
		if err != nil {
			return out, err
		}
		out.Affected = n
		return out, r.db.Exec("UPDATE admin_removals SET affected=? WHERE school=? AND id=?", n, p.School, out.RemovalID).Error
	}
	return out, nil
}

func (r repository) restoreItem(p Principal, in recycleCommand) (recycleReceipt, error) {
	var out recycleReceipt
	res := r.db.Raw(`UPDATE admin_removals SET restored_at=clock_timestamp(),restored_by=?,restore_reason=?
 WHERE school=? AND kind=? AND target_id=? AND id=? AND restored_at IS NULL RETURNING id AS removal_id,affected`,
		p.ID, in.Reason, p.School, in.Kind, in.TargetID, in.RemovalID).Scan(&out)
	if res.Error != nil {
		return out, res.Error
	}
	if res.RowsAffected != 1 {
		return out, errConflict
	}
	// 恢复管理记录不自动投放、重新公开或解除违规限制。
	if in.Kind == "batch" {
		n, err := r.changeBatchRows(p, in, out.RemovalID)
		out.Affected = n
		return out, err
	}
	return out, nil
}

// 只恢复本次批量删除且版本未再改变的名册。跳过绑定、待重核和单独删除的学生。
func (r repository) changeBatchRows(p Principal, in recycleCommand, removal int64) (int, error) {
	deleting := in.Action == "delete"
	res := r.db.Exec(`WITH changed AS (
 UPDATE roster r SET deleted_at=CASE WHEN ? THEN now() ELSE NULL END,version=version+1
 WHERE r.school=? AND r.batch_id=? AND r.account_id IS NULL
 AND NOT EXISTS (SELECT FROM accounts a WHERE a.school=r.school AND a.role='student' AND a.number=r.number)
 AND ((? AND r.deleted_at IS NULL) OR (NOT ? AND r.deleted_at IS NOT NULL AND EXISTS
   (SELECT FROM student_record_events e WHERE e.school=r.school AND e.roster_id=r.roster_id AND e.version=r.version AND e.action='delete' AND e.removal_id=?)))
 RETURNING school,roster_id,version)
 INSERT INTO student_record_events(school,roster_id,version,actor_id,identity_changed,reason,action,removal_id)
 SELECT school,roster_id,version,?,false,?,?,? FROM changed`, deleting, p.School, in.TargetID, deleting, deleting, removal, p.ID, in.Reason, in.Action, removal)
	return int(res.RowsAffected), res.Error
}
