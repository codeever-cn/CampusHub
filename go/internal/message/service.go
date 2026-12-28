package message

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
)

var (
	ErrMissing  = errors.New("not_found")
	ErrInput    = errors.New("invalid_message")
	ErrFiltered = errors.New("filtered_message")
	ErrConflict = errors.New("message_id_conflict")
	validID     = regexp.MustCompile("^[A-Za-z0-9_-]{1,96}$")
)

type Actor struct {
	School string
	ID     int64
}
type Service struct{ repo repository }
type repository struct{ db *gorm.DB }

func NewService(db *gorm.DB) Service { return Service{repository{db}} }

type Conversation struct {
	Nickname  string    `json:"nickname"`
	Avatar    string    `json:"avatar"`
	UpdatedAt time.Time `json:"updatedAt"`
	ID        int64     `json:"id,string"`
	Title     string    `json:"title"`
	Unread    int64     `json:"unread"`
	LastText  string    `json:"lastText"`
}
type Text struct {
	ID        int64     `json:"id,string"`
	OrderID   int64     `json:"-"`
	Text      string    `json:"text"`
	Mine      bool      `json:"mine"`
	CreatedAt time.Time `json:"createdAt"`
}
type Send struct {
	ClientMsgID string `json:"clientMsgId"`
	Text        string `json:"text"`
}
type Notification struct {
	ID        int64     `json:"id,string"`
	Kind      string    `json:"kind"`
	Target    string    `json:"target"`
	TargetID  int64     `json:"targetId,string"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s Service) Conversations(ctx context.Context, a Actor) ([]Conversation, error) {
	return s.repo.list(ctx, a)
}
func (s Service) History(ctx context.Context, a Actor, id, after, before int64) ([]Text, error) {
	if after < 0 || before < 0 || after != 0 && before != 0 {
		return nil, ErrInput
	}
	r := repository{s.repo.db.WithContext(ctx)}
	if err := r.member(a, id, false); err != nil {
		return nil, err
	}
	return r.history(a, id, after, before)
}
func (s Service) Send(ctx context.Context, a Actor, id int64, in Send) (Text, error) {
	var out Text
	in.Text = strings.TrimSpace(in.Text)
	if !validID.MatchString(in.ClientMsgID) || in.Text == "" || utf8.RuneCountInString(in.Text) > 500 || strings.ContainsRune(in.Text, 0) {
		return out, ErrInput
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		r := repository{tx}
		// 同一会话按提交顺序生成编号，避免轮询漏读晚提交的消息。
		if err := r.member(a, id, true); err != nil {
			return err
		}
		old, err := r.previous(a, in.ClientMsgID)
		if err != nil {
			return err
		}
		if old.ID != 0 {
			if old.OrderID != id || old.Text != in.Text {
				return ErrConflict
			}
			out = old
			return nil
		}
		if err = r.checkWords(a.School, in.Text); err != nil {
			return err
		}
		out, err = r.insert(a, id, in)
		return err
	})
	return out, err
}
func (s Service) Read(ctx context.Context, a Actor, id, cursor int64) error {
	if cursor <= 0 {
		return ErrInput
	}
	r := repository{s.repo.db.WithContext(ctx)}
	if err := r.member(a, id, false); err != nil {
		return err
	}
	return r.advance(a, id, cursor)
}
func (s Service) Notifications(ctx context.Context, a Actor, before int64) ([]Notification, int64, error) {
	if before < 0 {
		return nil, 0, ErrInput
	}
	return s.repo.notifications(ctx, a, before)
}
func (s Service) Open(ctx context.Context, a Actor, id int64) (Notification, error) {
	return s.repo.open(ctx, a, id)
}
