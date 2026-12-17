package identity

import (
	"context"
	"errors"
	"slices"
	"time"

	"gorm.io/gorm"
)

var errChangeRequired = errors.New("password_change_required")

type Action string

const (
	ViewSelf    Action = "profile.read"
	StartTrade  Action = "trade.start"
	AuditWallet Action = "wallet.audit"
)

// Authorize 的 school 由服务端从目标资源读取。订单参与关系另由业务服务验证。
func (p Principal) Authorize(school string, action Action) error {
	if p.ID <= 0 || p.School == "" {
		return errSession
	}
	if p.School != school {
		return errMissing
	}
	if p.MustChangePassword {
		return errChangeRequired
	}
	switch action {
	case ViewSelf:
		if p.Role == "student" || p.Role == "admin" {
			return nil
		}
	case StartTrade:
		if p.Role == "student" && p.Verified && !p.Restricted {
			return nil
		}
	case AuditWallet:
		if p.Role == "admin" && !p.Restricted && slices.Contains(p.Permissions, string(action)) {
			return nil
		}
	}
	return errForbidden
}

type accessRecord struct {
	ID                          int64
	School, Role                string
	VerifiedAt, RestrictedUntil *time.Time
	MustChangePassword          bool
}

func (r repository) access(ctx context.Context, hash string) (accessRecord, []string, error) {
	var a accessRecord
	db := r.db.WithContext(ctx)
	err := db.Table("accounts a").Select("a.id,a.school,a.role,a.verified_at,a.restricted_until,a.must_change_password").
		Joins("JOIN sessions s ON s.account_id=a.id").Where("s.token_hash=? AND s.expires_at>now()", hash).Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return a, nil, errSession
	}
	var permissions []string
	if err == nil && a.Role == "admin" {
		err = db.Table("account_grants").Where("school=? AND account_id=?", a.School, a.ID).Pluck("permission", &permissions).Error
	}
	return a, permissions, err
}

func (s *Service) RequireActor(ctx context.Context, token string) (Principal, error) {
	if token == "" {
		return Principal{}, errSession
	}
	a, permissions, err := s.repo.access(ctx, digest(token))
	if err != nil {
		return Principal{}, err
	}
	return Principal{ID: a.ID, School: a.School, Role: a.Role, Verified: a.VerifiedAt != nil,
		Restricted:         a.RestrictedUntil != nil && a.RestrictedUntil.After(time.Now()),
		MustChangePassword: a.MustChangePassword, Permissions: permissions}, nil
}

type AccessProfile struct {
	Role       string `json:"role"`
	Verified   bool   `json:"verified"`
	Restricted bool   `json:"restricted"`
}

func (s *Service) currentProfile(ctx context.Context, token string) (AccessProfile, error) {
	p, err := s.RequireActor(ctx, token)
	if err != nil {
		return AccessProfile{}, err
	}
	if err = p.Authorize(p.School, ViewSelf); err != nil {
		return AccessProfile{}, err
	}
	return AccessProfile{p.Role, p.Verified, p.Restricted}, nil
}
