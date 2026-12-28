package identity

import (
	"campushub/internal/message"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type registration struct {
	identityFields
	PreviousPassword string `json:"previousPassword"`
	NewPassword      string `json:"newPassword"`
}

func (r repository) lockRoster(school, number string) (rosterEntry, error) {
	var row rosterEntry
	err := r.db.Table("roster").Clauses(clause.Locking{Strength: "UPDATE"}).Where("school=? AND number=? AND deleted_at IS NULL", school, number).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, errMismatch
	}
	return row, err
}

func (r repository) bindStudent(a account, nickname string) error {
	res := r.db.Exec("UPDATE roster SET account_id=?,version=version+1 WHERE school=? AND number=? AND account_id IS NULL", a.ID, a.School, a.Number)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return errMismatch
	}
	if err := r.db.Exec("UPDATE accounts SET verified_at=now(),must_change_password=false WHERE id=? AND school=?", a.ID, a.School).Error; err != nil {
		return err
	}
	// 仅在三项核验成功后初始化资料，旧账号重新核验时保留自选昵称。
	if err := r.db.Exec(`INSERT INTO profiles(school,account_id,nickname,avatar,bio)
 VALUES(?,?,?,'leaf','') ON CONFLICT(account_id) DO NOTHING`, a.School, a.ID, nickname).Error; err != nil {
		return err
	}
	return message.Notify(r.db, a.School, a.ID, "verified", "profile", a.ID)
}

func (s *Service) registerStudent(ctx context.Context, in registration) error {
	if !in.normalize() || !validPassword(in.NewPassword) || in.NewPassword == in.PreviousPassword || legacyPassword(in.NewPassword) {
		return errMismatch
	}
	entry := s.entry(in.identityFields)
	return s.repo.transaction(ctx, func(r repository) error {
		row, err := r.lockRoster(s.school, in.Number)
		if err != nil {
			return err
		}
		// 旧三列记录保留原核验方式。新名册按证件摘要计算，改名或改学号无需保存明文证件。
		if row.Name != "" {
			entry.Digest = s.studentDigest(in.Name, in.Number, entry.DocumentDigest)
		}
		if row.AccountID != nil || !hmac.Equal([]byte(entry.Digest), []byte(row.Digest)) {
			return errMismatch
		}
		previous, err := r.lockAccount(s.school, "student", in.Number, 0)
		newAccount := errors.Is(err, errCredentials)
		if err != nil && !newAccount {
			return err
		}
		// 已改密旧生须证明原账号所有权。028 已停用未改密学生的旧口令。
		if !newAccount && (previous.VerifiedAt != nil || (!previous.MustChangePassword && !passwordMatches(previous.PasswordHash, in.PreviousPassword))) {
			return errMismatch
		}
		if (newAccount || previous.MustChangePassword) && in.PreviousPassword != "" {
			return errMismatch
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(in.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		a := account{ID: previous.ID, School: s.school, Number: in.Number, Role: "student", PasswordHash: string(hash)}
		if newAccount {
			if err = r.insertAccount(ctx, &a); err != nil {
				return err
			}
		} else if err = r.setPassword(a.ID, a.PasswordHash); err != nil {
			return err
		}
		return r.bindStudent(a, in.Name)
	})
}

type campusLogin struct {
	Number   string `json:"number"`
	Password string `json:"password"`
}
type campusSession struct {
	Token              string        `json:"token"`
	ExpiresAt          time.Time     `json:"expiresAt"`
	Role               string        `json:"role"`
	MustChangePassword bool          `json:"mustChangePassword"`
	CanRestrict        bool          `json:"canRestrict"`
	CanReadOrders      bool          `json:"canReadOrders"`
	CanReadLogs        bool          `json:"canReadLogs"`
	AdminProfile       *adminProfile `json:"adminProfile,omitempty"`
	AdminID            int64         `json:"adminId,string,omitempty"`
	SchoolAdmin        bool          `json:"schoolAdmin"`
	CanManageAdmins    bool          `json:"canManageAdmins"`
	CanReadStatistics  bool          `json:"canReadStatistics"`
	CanAudit           bool          `json:"canAudit"`
	CanPromote         bool          `json:"canPromote"`
	CanModerate        bool          `json:"canModerate"`
	CanManageCatalog   bool          `json:"canManageCatalog"`
	CanResolve         bool          `json:"canResolve"`
	CanImport          bool          `json:"canImport"`
}

func passwordMatches(hash, password string) bool {
	return len(password) <= 72 && bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

type loginAccount struct {
	ID                 int64
	PasswordHash       string
	VerifiedAt         *time.Time
	MustChangePassword bool
}

func (r repository) lockAccount(school, role, number string, id int64) (loginAccount, error) {
	var a loginAccount
	q := r.db.Table("accounts").Clauses(clause.Locking{Strength: "UPDATE"}).Where("school=? AND role=? AND NOT admin_disabled AND admin_deleted_at IS NULL", school, role)
	if id > 0 {
		q = q.Where("id=?", id)
	} else {
		q = q.Where("number=?", number)
	}
	err := q.Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return a, errCredentials
	}
	return a, err
}

func (s *Service) campusLogin(ctx context.Context, in campusLogin, role string) (campusSession, error) {
	var result campusSession
	if !identifier.MatchString(in.Number) {
		return result, errCredentials
	}
	err := s.repo.transaction(ctx, func(r repository) error {
		a, err := r.lockAccount(s.school, role, in.Number, 0)
		if err != nil {
			return err
		}
		if (role == "student" && a.VerifiedAt == nil) || !passwordMatches(a.PasswordHash, in.Password) {
			return errCredentials
		}
		result = campusSession{Token: rand.Text(), ExpiresAt: time.Now().UTC().Add(24 * time.Hour), Role: role, MustChangePassword: a.MustChangePassword}
		if err = r.newSession(ctx, a.ID, digest(result.Token), result.ExpiresAt); err != nil {
			return err
		}
		if role == "admin" {
			txService := *s
			txService.repo = r
			p, err := txService.RequireActor(ctx, result.Token)
			if err != nil {
				return err
			}
			result.CanRestrict = p.Authorize(s.school, RestrictAccount) == nil
			result.AdminID = p.ID
			result.SchoolAdmin = p.SchoolAdmin
			if !p.MustChangePassword {
				profile, err := r.adminProfile(p)
				if err != nil {
					return err
				}
				result.AdminProfile = &profile
			}
			result.CanManageAdmins = p.Authorize(s.school, ManageAdmins) == nil
			result.CanReadOrders = p.Authorize(s.school, ReadOrders) == nil
			result.CanReadLogs = p.Authorize(s.school, ReadLogs) == nil
			result.CanReadStatistics = p.Authorize(s.school, ReadStatistics) == nil
			result.CanAudit = p.Authorize(s.school, AuditWallet) == nil
			result.CanPromote = p.Authorize(s.school, ManagePromotion) == nil
			result.CanModerate = p.Authorize(s.school, ModerateContent) == nil
			result.CanManageCatalog = p.Authorize(s.school, ManageCatalog) == nil
			result.CanResolve = p.Authorize(s.school, ResolveCase) == nil
			result.CanImport = p.Authorize(s.school, ImportRoster) == nil
		}
		return nil
	})
	return result, err
}

type passwordChange struct {
	Current string `json:"currentPassword"`
	New     string `json:"newPassword"`
}

// 不再接受旧版由身份证尾号推算的口令格式。
func legacyPassword(password string) bool {
	if len(password) != 10 || !strings.EqualFold(password[:4], "Wtc@") {
		return false
	}
	return strings.Trim(password[4:9], "0123456789") == "" && strings.ContainsRune("0123456789Xx", rune(password[9]))
}

func validPassword(password string) bool {
	return len(password) <= 72 && utf8.RuneCountInString(password) >= 8 &&
		strings.IndexFunc(password, unicode.IsUpper) >= 0 && strings.IndexFunc(password, unicode.IsLower) >= 0 && strings.IndexFunc(password, unicode.IsDigit) >= 0
}

func (r repository) invalidateSessions(id int64) error {
	return r.db.Exec("DELETE FROM sessions WHERE account_id=?", id).Error
}

func (r repository) setPassword(id int64, hash string) error {
	if err := r.db.Exec("UPDATE accounts SET password_hash=?,must_change_password=false WHERE id=?", hash, id).Error; err != nil {
		return err
	}
	return r.invalidateSessions(id)
}

func (s *Service) changePassword(ctx context.Context, p Principal, in passwordChange) error {
	if (p.Role != "student" && p.Role != "admin") || p.School != s.school {
		return errForbidden
	}
	if !validPassword(in.New) || in.New == in.Current || (p.Role == "student" && legacyPassword(in.New)) {
		return errInput
	}
	return s.repo.transaction(ctx, func(r repository) error {
		a, err := r.lockAccount(p.School, p.Role, "", p.ID)
		if err != nil {
			return err
		}
		if !passwordMatches(a.PasswordHash, in.Current) {
			return errCredentials
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(in.New), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		return r.setPassword(a.ID, string(hash))
	})
}
