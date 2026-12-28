package identity

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"campushub/internal/request"
	"golang.org/x/crypto/bcrypt"
)

type managerRecord struct {
	ID                 int64      `json:"id,string"`
	Number             string     `json:"number"`
	SchoolAdmin        bool       `json:"schoolAdmin"`
	Disabled           bool       `json:"disabled"`
	DeletedAt          *time.Time `json:"deletedAt,omitempty"`
	MustChangePassword bool       `json:"mustChangePassword"`
	Version            int        `json:"version"`
	CreatedAt          time.Time  `json:"createdAt"`
	Permissions        []Action   `json:"permissions" gorm:"serializer:json"`
}

type managerChange struct {
	Action      string   `json:"action"`
	ID          int64    `json:"id,string"`
	Version     int      `json:"version"`
	Number      string   `json:"number"`
	Password    string   `json:"password"`
	Permissions []Action `json:"permissions"`
	Reason      string   `json:"reason"`
}
type managerReceipt struct {
	ID      int64 `json:"id,string"`
	Version int   `json:"version"`
}

// CreateSchoolAdmin 仅由本地初始化命令调用。账号已存在或本校已有校级管理员时拒绝。
func (s *Service) CreateSchoolAdmin(ctx context.Context, c Credentials) error {
	if !c.valid() || !validPassword(c.Password) {
		return errInput
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.repo.transaction(ctx, func(r repository) error {
		receipt, err := r.insertManager(c.School, c.Number, string(hash), true)
		if err != nil {
			return err
		}
		return r.managerEvent(c.School, receipt.ID, receipt, "bootstrap", "初始化校级管理员", businessGrants)
	})
}

func (r repository) insertManager(school, number, hash string, owner bool) (managerReceipt, error) {
	var out managerReceipt
	err := r.db.Raw(`INSERT INTO accounts(school,role,number,password_hash,school_admin,must_change_password)
 VALUES(?,'admin',?,?,?,true) ON CONFLICT DO NOTHING RETURNING id,admin_version AS version`, school, number, hash, owner).Scan(&out).Error
	if err == nil && out.ID == 0 {
		err = errDuplicate
	}
	return out, err
}

func (s *Service) managers(ctx context.Context, p Principal, deleted bool) ([]managerRecord, error) {
	if err := p.Authorize(s.school, ManageAdmins); err != nil {
		return nil, err
	}
	return s.repo.listManagers(ctx, s.school, deleted)
}

func (r repository) listManagers(ctx context.Context, school string, deleted bool) ([]managerRecord, error) {
	rows := []managerRecord{}
	err := r.db.WithContext(ctx).Raw(`SELECT a.id,a.number,a.school_admin,a.admin_disabled AS disabled,
 a.must_change_password,a.admin_version AS version,a.created_at,a.admin_deleted_at AS deleted_at,
 coalesce((SELECT json_agg(g.permission ORDER BY g.permission) FROM account_grants g
 WHERE g.school=a.school AND g.account_id=a.id),'[]') AS permissions
 FROM accounts a WHERE a.school=? AND a.role='admin' AND (a.admin_deleted_at IS NOT NULL)=? ORDER BY a.school_admin DESC,a.id`, school, deleted).Scan(&rows).Error
	for i := range rows {
		if rows[i].SchoolAdmin {
			rows[i].Permissions = businessGrants
		}
	}
	return rows, err
}

func (in *managerChange) valid() bool {
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || utf8.RuneCountInString(in.Reason) > 200 || strings.ContainsAny(in.Reason, "\x00\r\n") {
		return false
	}
	if in.Action == "create" {
		if in.ID != 0 || in.Version != 0 || !identifier.MatchString(in.Number) {
			return false
		}
	} else if in.ID <= 0 || in.Version <= 0 || in.Number != "" {
		return false
	}
	switch in.Action {
	case "create", "reset":
		if !validPassword(in.Password) || strings.ContainsRune(in.Password, 0) {
			return false
		}
	case "permissions", "enable", "disable", "delete", "restore":
		if in.Password != "" {
			return false
		}
	default:
		return false
	}
	if in.Action != "create" && in.Action != "permissions" {
		return in.Permissions == nil
	}
	if in.Permissions == nil || len(in.Permissions) > len(businessGrants) {
		return false
	}
	slices.Sort(in.Permissions)
	for i, v := range in.Permissions {
		if !slices.Contains(businessGrants, v) || i > 0 && v == in.Permissions[i-1] {
			return false
		}
	}
	return true
}

func (s *Service) changeManager(ctx context.Context, p Principal, key string, in managerChange) (managerReceipt, error) {
	var out managerReceipt
	if err := p.Authorize(s.school, ManageAdmins); err != nil {
		return out, err
	}
	if !identifier.MatchString(key) || !in.valid() {
		return out, errInput
	}
	if in.ID == p.ID {
		return out, errForbidden
	}
	// 幂等记录只使用带密钥的校验值参与请求比对，不保存口令或可登录的返回值。
	payload := in
	if in.Password != "" {
		payload.Password = s.mac("manager-change", key, in.Password)
	}
	err := s.repo.transaction(ctx, func(r repository) error {
		var err error
		out, err = request.Once(r.db, request.Key{School: s.school, ActorID: p.ID, Action: string(ManageAdmins), RequestID: key}, payload, func() (managerReceipt, error) {
			var hash []byte
			if in.Password != "" {
				hash, err = bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
				if err != nil {
					return managerReceipt{}, err
				}
			}
			return r.applyManager(p, in, string(hash))
		})
		return err
	})
	return out, err
}

func (r repository) applyManager(p Principal, in managerChange, hash string) (managerReceipt, error) {
	var out managerReceipt
	if in.Action == "create" {
		var err error
		out, err = r.insertManager(p.School, in.Number, hash, false)
		if err != nil {
			return out, err
		}
	} else {
		var target struct {
			ID                                  int64
			SchoolAdmin, AdminDisabled, Deleted bool
			AdminVersion                        int
			PasswordHash                        string
		}
		err := r.db.Raw(`SELECT id,school_admin,admin_disabled,admin_version,password_hash,admin_deleted_at IS NOT NULL AS deleted FROM accounts
 WHERE school=? AND id=? AND role='admin' FOR UPDATE`, p.School, in.ID).Scan(&target).Error
		if err != nil {
			return out, err
		}
		if target.ID == 0 {
			return out, errMissing
		}
		if target.SchoolAdmin {
			return out, errForbidden
		}
		if target.AdminVersion != in.Version || target.Deleted != (in.Action == "restore") {
			return out, errConflict
		}
		disabled := target.AdminDisabled
		switch in.Action {
		case "enable", "disable":
			if disabled == (in.Action == "disable") {
				return out, errConflict
			}
			disabled = !disabled
		case "reset":
			if passwordMatches(target.PasswordHash, in.Password) {
				return out, errInput
			}
		}
		if err := r.db.Exec(`UPDATE accounts SET admin_version=admin_version+1,admin_disabled=?,admin_deleted_at=CASE WHEN ? THEN now() ELSE NULL END,
   password_hash=COALESCE(NULLIF(?,''),password_hash),must_change_password=must_change_password OR ?
   WHERE school=? AND id=?`, disabled, in.Action == "delete", hash, in.Action == "reset", p.School, target.ID).Error; err != nil {
			return out, err
		}
		if err := r.invalidateSessions(target.ID); err != nil {
			return out, err
		}
		out = managerReceipt{target.ID, target.AdminVersion + 1}
	}
	if in.Permissions != nil {
		if err := r.db.Exec("DELETE FROM account_grants WHERE school=? AND account_id=?", p.School, out.ID).Error; err != nil {
			return out, err
		}
		for _, v := range in.Permissions {
			if err := r.db.Exec("INSERT INTO account_grants(school,account_id,permission) VALUES (?,?,?)", p.School, out.ID, v).Error; err != nil {
				return out, err
			}
		}
	}
	return out, r.managerEvent(p.School, p.ID, out, in.Action, in.Reason, in.Permissions)
}

func (r repository) managerEvent(school string, actor int64, out managerReceipt, action, reason string, grants []Action) error {
	data, err := json.Marshal(grants)
	if err != nil {
		return err
	}
	return r.db.Exec(`INSERT INTO manager_events(school,account_id,version,actor_id,action,permissions,reason)
 VALUES(?,?,?,?,?,?::jsonb,?)`, school, out.ID, out.Version, actor, action, string(data), reason).Error
}
