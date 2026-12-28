// Package admin 提供校级只读运营统计。
package admin

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

var (
	ErrDate    = errors.New("invalid_input")
	campusZone = time.FixedZone("UTC+8", 8*60*60)
)

type Daily struct {
	Date       string `json:"date"`
	Verified   int64  `json:"verified"`
	Errands    int64  `json:"errands"`
	Skills     int64  `json:"skills"`
	Deliveries int64  `json:"deliveries"`
	OpenCases  int64  `json:"openCases"`
}
type Service struct{ repo repository }
type repository struct{ db *gorm.DB }

func NewService(db *gorm.DB) Service { return Service{repository{db}} }

// Daily 以本校自然日为界。学校范围来自已核验的管理账号。
func (s Service) Daily(ctx context.Context, school, date string) (Daily, error) {
	today := time.Now().In(campusZone).Format(time.DateOnly)
	if date == "" {
		date = today
	}
	start, err := time.ParseInLocation(time.DateOnly, date, campusZone)
	if err != nil || start.Year() < 1 || date > today {
		return Daily{}, ErrDate
	}
	result, err := s.repo.daily(ctx, school, start, start.AddDate(0, 0, 1))
	result.Date = date
	return result, err
}

func (r repository) daily(ctx context.Context, school string, start, end time.Time) (Daily, error) {
	var out Daily
	// 每项统计共享一个查询快照。历史申诉按日末状态回看，后续结案不抹去此前的积压。
	err := r.db.WithContext(ctx).Raw(`WITH completed AS (
 SELECT DISTINCT o.id FROM orders o JOIN order_events e ON e.order_id=o.id
 WHERE o.school=? AND e.state='completed' AND e.created_at>=? AND e.created_at<?
 )
 SELECT
 (SELECT count(*) FROM accounts WHERE school=? AND role='student' AND verified_at>=? AND verified_at<?) AS verified,
 count(*) FILTER(WHERE task.id IS NOT NULL AND d.child_id IS NULL) AS errands,
 count(*) FILTER(WHERE b.order_id IS NOT NULL) AS skills,
 count(*) FILTER(WHERE d.child_id IS NOT NULL) AS deliveries,
 (SELECT count(DISTINCT order_id) FROM cases WHERE school=? AND created_at<? AND (resolved_at IS NULL OR resolved_at>=?)) AS open_cases
 FROM completed t LEFT JOIN errands task ON task.id=t.id
 LEFT JOIN deliveries d ON d.child_id=t.id LEFT JOIN bookings b ON b.order_id=t.id`,
		school, start, end, school, start, end, school, end, end).Scan(&out).Error
	return out, err
}
