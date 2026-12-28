package identity

import (
	"context"
	"strings"

	"campushub/internal/request"
)

type catalogRemoval struct {
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	Version int    `json:"version"`
	Reason  string `json:"reason"`
}
type catalogRemoved struct {
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	Deleted bool   `json:"deleted"`
}

func (s *Service) deleteCatalog(ctx context.Context, p Principal, key string, in catalogRemoval) (catalogRemoved, error) {
	var out catalogRemoved
	if err := p.Authorize(s.school, ManageCatalog); err != nil {
		return out, err
	}
	in.Target = strings.TrimSpace(in.Target)
	in.Reason = strings.TrimSpace(in.Reason)
	if !identifier.MatchString(key) || in.Version <= 0 || !recordText(in.Reason, 500) {
		return out, errInput
	}
	switch in.Kind {
	case "building":
		if !identifier.MatchString(in.Target) {
			return out, errInput
		}
	case "word", "tag":
		if in.Target == "" || strings.ContainsRune(in.Target, 0) {
			return out, errInput
		}
	default:
		// 校区仍须通过独立的校级管理员接口删除。
		return out, errInput
	}
	err := s.repo.transaction(ctx, func(r repository) error {
		var err error
		out, err = request.Once(r.db, request.Key{School: p.School, ActorID: p.ID, Action: "catalog.delete", RequestID: key}, in, func() (catalogRemoved, error) {
			return r.removeCatalog(p, in)
		})
		return err
	})
	return out, err
}

func (r repository) removeCatalog(p Principal, in catalogRemoval) (catalogRemoved, error) {
	var out catalogRemoved
	if err := r.db.Exec("SELECT code FROM schools WHERE code=? FOR NO KEY UPDATE", p.School).Error; err != nil {
		return out, err
	}
	var query, archive string
	switch in.Kind {
	case "building":
		query = "SELECT name,enabled,version FROM buildings WHERE school=? AND code=? AND deleted_at IS NULL FOR UPDATE"
		archive = "UPDATE buildings SET deleted_at=now(),enabled=false,version=version+1 WHERE school=? AND code=?"
	case "word":
		query = "SELECT word AS name,enabled,version FROM filter_words WHERE school=? AND word=? AND deleted_at IS NULL FOR UPDATE"
		archive = "UPDATE filter_words SET deleted_at=now(),enabled=false,version=version+1 WHERE school=? AND word=?"
	case "tag":
		query = "SELECT name,enabled,version FROM skill_tags WHERE school=? AND name=? AND deleted_at IS NULL FOR UPDATE"
		archive = "UPDATE skill_tags SET deleted_at=now(),enabled=false,version=version+1 WHERE school=? AND name=?"
	default:
		return out, errInput
	}
	var row catalogItem
	res := r.db.Raw(query, p.School, in.Target).Scan(&row)
	if res.Error != nil {
		return out, res.Error
	}
	if res.RowsAffected == 0 {
		return out, errMissing
	}
	if row.Version != in.Version {
		return out, errConflict
	}
	if err := r.db.Exec(archive, p.School, in.Target).Error; err != nil {
		return out, err
	}
	if in.Kind == "building" {
		// 已锁定楼栋，新增外键引用需等待本事务。无引用时释放编码，避免空校区仍因已删除楼栋而无法删除。
		if err := r.db.Exec(`DELETE FROM buildings b WHERE b.school=? AND b.code=?
 AND NOT EXISTS (SELECT FROM profiles p WHERE p.school=b.school AND p.building_code=b.code)
 AND NOT EXISTS (SELECT FROM errands e WHERE e.school=b.school AND (e.pickup=b.code OR e.destination=b.code))
 AND NOT EXISTS (SELECT FROM skills s WHERE s.school=b.school AND s.building=b.code)
 AND NOT EXISTS (SELECT FROM posts t WHERE t.school=b.school AND t.origin=b.code)`, p.School, in.Target).Error; err != nil {
			return out, err
		}
	}
	err := r.db.Exec(`INSERT INTO catalog_log(school,actor_id,kind,target,name,reason,previous,enabled,version,deleted)
 VALUES(?,?,?,?,?,?,?,false,?,true)`, p.School, p.ID, in.Kind, in.Target, row.Name, in.Reason, row.Enabled, row.Version+1).Error
	return catalogRemoved{Kind: in.Kind, Target: in.Target, Deleted: true}, err
}
