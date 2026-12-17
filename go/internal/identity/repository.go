package identity

import (
	"context"
	_ "embed"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

//go:embed schema.sql
var Schema string

type repository struct{ db *gorm.DB }

type account struct {
	ID                                 int64
	School, Role, Number, PasswordHash string
}

type application struct {
	ID, StudentID                int64
	School, Name, Status, Reason string
}

func (r repository) transaction(ctx context.Context, fn func(repository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(repository{tx}) })
}

func (r repository) insertAccount(ctx context.Context, a *account) error {
	err := r.db.WithContext(ctx).Create(a).Error
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return errDuplicate
		case "23503":
			return errInput
		}
	}
	return err
}

func (r repository) credentials(ctx context.Context, c Credentials, role string) (account, error) {
	var a account
	err := r.db.WithContext(ctx).Where("school = ? AND role = ? AND number = ?", c.School, role, c.Number).Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return a, errCredentials
	}
	return a, err
}

func (r repository) newSession(ctx context.Context, id int64, hash string, expiry time.Time) error {
	return r.db.WithContext(ctx).Exec("INSERT INTO sessions(token_hash,account_id,expires_at) VALUES (?,?,?)", hash, id, expiry).Error
}

func (r repository) session(ctx context.Context, hash string) (account, error) {
	var a account
	err := r.db.WithContext(ctx).Select("accounts.id, accounts.school, accounts.role, accounts.number").
		Joins("JOIN sessions s ON s.account_id=accounts.id").
		Where("s.token_hash=? AND s.expires_at > now()", hash).Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return a, errSession
	}
	return a, err
}

func (r repository) revoke(ctx context.Context, hash string) error {
	return r.db.WithContext(ctx).Exec("DELETE FROM sessions WHERE token_hash=?", hash).Error
}

func (r repository) latest(ctx context.Context, id int64) (application, error) {
	var a application
	err := r.db.WithContext(ctx).Where("student_id=?", id).Order("id DESC").Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return application{Status: "unsubmitted"}, nil
	}
	return a, err
}

func (r repository) lockStudent(id int64) error {
	return r.db.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Take(&account{}, id).Error
}

func (r repository) insertApplication(a *application) error {
	return r.db.Create(a).Error
}

func (r repository) pending(ctx context.Context, school string) ([]queueRow, error) {
	var rows []queueRow
	err := r.db.WithContext(ctx).Table("applications a").Select("a.id, a.name, u.number").
		Joins("JOIN accounts u ON u.id=a.student_id").Where("a.school=? AND a.status='pending'", school).Order("a.id").Scan(&rows).Error
	return rows, err
}

type queueRow struct {
	ID           int64
	Name, Number string
}

func (r repository) lockApplication(school string, id int64) (application, error) {
	var a application
	err := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("school=? AND id=?", school, id).Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return a, errMissing
	}
	return a, err
}

func (r repository) decide(id, reviewer int64, d Decision) error {
	return r.db.Model(&application{}).Where("id=?", id).Updates(map[string]any{
		"status": d.Decision, "reason": d.Reason, "reviewer_id": reviewer, "reviewed_at": gorm.Expr("now()"),
	}).Error
}
