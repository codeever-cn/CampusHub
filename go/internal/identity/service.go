package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"campushub/internal/campus"
	"campushub/internal/market"
	"campushub/internal/message"
	"campushub/internal/order"
	"campushub/internal/skill"
	"campushub/internal/wallet"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var (
	errInput       = errors.New("invalid_input")
	errDuplicate   = errors.New("account_exists")
	errCredentials = errors.New("invalid_credentials")
	errSession     = errors.New("invalid_session")
	errForbidden   = errors.New("forbidden")
	errMissing     = errors.New("not_found")
	errConflict    = errors.New("state_conflict")
	identifier     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
)

type Service struct {
	market    market.Service
	messages  message.Service
	orders    order.Service
	wallet    wallet.Service
	skills    skill.Service
	campuses  campus.Service
	repo      repository
	school    string
	rosterKey []byte
}

func NewService(db *gorm.DB) *Service { return &Service{repo: repository{db}} }

type Credentials struct {
	School   string `json:"school"`
	Number   string `json:"number"`
	Password string `json:"password"`
}

func (c Credentials) valid() bool {
	return identifier.MatchString(c.School) && identifier.MatchString(c.Number) &&
		len(c.Password) <= 72 && utf8.RuneCountInString(c.Password) >= 8 && strings.TrimSpace(c.Password) != ""
}

type Principal struct {
	SchoolAdmin                              bool
	Verified, Restricted, MustChangePassword bool
	Permissions                              []string
	ID                                       int64
	School, Role, Number, Status, Reason     string
}

func (p Principal) CanParticipate() bool { return p.Role == "student" && p.Status == "approved" }

type Profile struct {
	Role   string `json:"role"`
	Status string `json:"status,omitempty"`
	Reason string `json:"reason,omitempty"`
}

type LoginResult struct {
	Profile
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func (s *Service) create(ctx context.Context, c Credentials, role string) error {
	if !c.valid() {
		return errInput
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.repo.insertAccount(ctx, &account{School: c.School, Number: c.Number, Role: role, PasswordHash: string(hash)})
}

func (s *Service) CreateAdmin(ctx context.Context, c Credentials) error {
	return s.create(ctx, c, "admin")
}

func digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Service) principal(ctx context.Context, a account) (Principal, error) {
	p := Principal{ID: a.ID, School: a.School, Role: a.Role, Number: a.Number}
	if a.Role == "student" {
		latest, err := s.repo.latest(ctx, a.ID)
		if err != nil {
			return Principal{}, err
		}
		p.Status, p.Reason = latest.Status, latest.Reason
	}
	return p, nil
}

func (s *Service) login(ctx context.Context, c Credentials, role string) (LoginResult, error) {
	if !c.valid() {
		return LoginResult{}, errCredentials
	}
	a, err := s.repo.credentials(ctx, c, role)
	if err != nil {
		return LoginResult{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(a.PasswordHash), []byte(c.Password)) != nil {
		return LoginResult{}, errCredentials
	}
	p, err := s.principal(ctx, a)
	if err != nil {
		return LoginResult{}, err
	}
	result := LoginResult{Profile: Profile{p.Role, p.Status, p.Reason}, Token: rand.Text(), ExpiresAt: time.Now().UTC().Add(24 * time.Hour)}
	err = s.repo.newSession(ctx, p.ID, digest(result.Token), result.ExpiresAt)
	return result, err
}

func (s *Service) logout(ctx context.Context, token string) error {
	return s.repo.revoke(ctx, digest(token))
}

func (s *Service) authenticate(ctx context.Context, token string) (Principal, error) {
	if token == "" {
		return Principal{}, errSession
	}
	a, err := s.repo.session(ctx, digest(token))
	if err != nil {
		return Principal{}, err
	}
	return s.principal(ctx, a)
}

type Submission struct {
	Name   string `json:"name"`
	Number string `json:"number"`
}
type Receipt struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
}

func validText(v string, max int) bool {
	return utf8.RuneCountInString(v) <= max && strings.IndexFunc(v, unicode.IsControl) < 0
}

func (s *Service) submit(ctx context.Context, p Principal, in Submission) (Receipt, error) {
	if p.Role != "student" {
		return Receipt{}, errForbidden
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Number != p.Number || in.Name == "" || !validText(in.Name, 64) {
		return Receipt{}, errInput
	}
	var receipt Receipt
	err := s.repo.transaction(ctx, func(tx repository) error {
		// 同一学生并发提交时，后一个请求读到前一个请求已经提交的申请。
		if err := tx.lockStudent(p.ID); err != nil {
			return err
		}
		a, err := tx.latest(ctx, p.ID)
		if err != nil {
			return err
		}
		switch a.Status {
		case "unsubmitted", "rejected":
			a = application{School: p.School, StudentID: p.ID, Name: in.Name, Status: "pending"}
			if err := tx.insertApplication(&a); err != nil {
				return err
			}
		case "pending":
			if a.Name != in.Name {
				return errConflict
			}
		default:
			return errConflict
		}
		receipt = Receipt{a.ID, a.Status}
		return nil
	})
	return receipt, err
}

type QueueItem struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	MaskedNumber string `json:"maskedNumber"`
}

func (s *Service) queue(ctx context.Context, p Principal) ([]QueueItem, error) {
	if p.Role != "admin" {
		return nil, errForbidden
	}
	rows, err := s.repo.pending(ctx, p.School)
	if err != nil {
		return nil, err
	}
	items := make([]QueueItem, 0, len(rows))
	for _, a := range rows {
		suffix := ""
		if len(a.Number) > 4 {
			suffix = a.Number[len(a.Number)-4:]
		}
		items = append(items, QueueItem{a.ID, a.Name, "****" + suffix})
	}
	return items, nil
}

type Decision struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func (s *Service) review(ctx context.Context, p Principal, id int64, d Decision) (Receipt, error) {
	if p.Role != "admin" {
		return Receipt{}, errForbidden
	}
	d.Reason = strings.TrimSpace(d.Reason)
	if (d.Decision != "approved" && d.Decision != "rejected") || (d.Decision == "rejected" && d.Reason == "") || !validText(d.Reason, 200) {
		return Receipt{}, errInput
	}
	err := s.repo.transaction(ctx, func(tx repository) error {
		a, err := tx.lockApplication(p.School, id)
		if err != nil {
			return err
		}
		if a.Status != "pending" {
			return errConflict
		}
		return tx.decide(id, p.ID, d)
	})
	return Receipt{id, d.Decision}, err
}
