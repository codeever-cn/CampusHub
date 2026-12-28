package identity

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"campushub/internal/request"
	"gorm.io/gorm"
)

type restriction struct {
	ID      int64      `json:"id,string"`
	Version int        `json:"version"`
	Until   *time.Time `json:"until"`
	Lift    bool       `json:"lift"`
	Reason  string     `json:"reason"`
}
type studentStatus struct {
	RosterID       int64      `json:"rosterId,string,omitempty"`
	RosterVersion  int        `json:"rosterVersion,omitempty"`
	DeletedAt      *time.Time `json:"deletedAt,omitempty"`
	Cursor         int64      `json:"cursor,string,omitempty"`
	EnrollmentYear string     `json:"enrollmentYear,omitempty"`
	Name           string     `json:"name,omitempty"`
	Gender         string     `json:"gender,omitempty"`
	Department     string     `json:"department,omitempty"`
	ClassName      string     `json:"className,omitempty"`
	Masked         string     `json:"masked"`
	Verified       bool       `json:"verified"`
	Score          int        `json:"score"`
	Campus         string     `json:"campus"`
	Avatar         string     `json:"avatar"`
	ID             int64      `json:"id,string,omitempty"`
	Version        int        `json:"version"`
	Nickname       string     `json:"nickname"`
	Until          *time.Time `json:"until"`
	Restricted     bool       `json:"restricted"`
	Reason         string     `json:"reason"`
	ActorID        int64      `json:"actorId,string,omitempty"`
	ChangedAt      *time.Time `json:"changedAt,omitempty"`
}

type studentFilter struct {
	Batch  int64  `form:"batch"`
	ID     int64  `form:"id"`
	Before int64  `form:"before"`
	Status string `form:"status"`
	Query  string `form:"q"`
}
type accountCounts struct {
	Total      int64  `json:"total"`
	Verified   int64  `json:"verified"`
	Restricted int64  `json:"restricted"`
	Roster     *int64 `json:"roster,omitempty"`
	Pending    *int64 `json:"pending,omitempty"`
}
type studentPage struct {
	Items  []studentStatus `json:"items"`
	Counts accountCounts   `json:"counts"`
}

func (s *Service) students(ctx context.Context, p Principal, f studentFilter) (studentPage, error) {
	var page studentPage
	if err := p.Authorize(s.school, RestrictAccount); err != nil {
		return page, err
	}
	f.Query = strings.TrimSpace(f.Query)
	includeRoster := s.recordAccess(p) == nil
	if f.Batch < 0 {
		return page, errInput
	}
	if f.Batch != 0 && !includeRoster {
		return page, errForbidden
	}
	if f.Status == "deleted" {
		if err := p.Authorize(s.school, ManageAdmins); err != nil {
			return page, err
		}
	}
	if f.ID < 0 || f.Before < 0 && !includeRoster || !slices.Contains([]string{"", "normal", "restricted", "pending", "deleted"}, f.Status) || utf8.RuneCountInString(f.Query) > 40 || strings.ContainsRune(f.Query, 0) {
		return page, errInput
	}
	var err error
	page.Items, err = s.repo.studentStatuses(ctx, s.school, f, includeRoster)
	if err != nil {
		return page, err
	}
	page.Counts, err = s.repo.accountCounts(ctx, s.school, includeRoster)
	return page, err
}
func (r repository) accountCounts(ctx context.Context, school string, canImport bool) (accountCounts, error) {
	var counts accountCounts
	db := r.db.WithContext(ctx)
	err := db.Raw(`SELECT count(*) AS total,count(verified_at) AS verified,
        count(*) FILTER (WHERE restricted_until>now()) AS restricted
        FROM accounts WHERE school=? AND role='student'`, school).Scan(&counts).Error
	if err == nil && canImport {
		var roster struct{ Total, Pending int64 }
		err = db.Raw("SELECT count(*) AS total,count(*) FILTER (WHERE account_id IS NULL) AS pending FROM roster WHERE school=? AND deleted_at IS NULL", school).Scan(&roster).Error
		counts.Roster, counts.Pending = &roster.Total, &roster.Pending
	}
	return counts, err
}

func (r repository) studentStatuses(ctx context.Context, school string, f studentFilter, includeRoster bool) ([]studentStatus, error) {
	rows := []studentStatus{}
	db := r.db.WithContext(ctx)
	q := db.Table("(?) AS a", db.Table("accounts").Where("school=? AND role='student'", school))
	number, cursor, fields := "a.number", "a.id", ""
	if includeRoster {
		// 学生重核期间绑定暂时解除，按同校学号合并。账号排在前面，未注册记录使用负游标。
		q = q.Joins("FULL OUTER JOIN (?) AS r ON r.school=a.school AND r.number=a.number", db.Table("roster").Where("school=?", school)).
			Where("(r.deleted_at IS NOT NULL)=?", f.Status == "deleted")
		number, cursor = "coalesce(a.number,r.number)", "coalesce(a.id,-r.roster_id)"
		fields = "r.roster_id,r.version AS roster_version,r.deleted_at,r.name,r.enrollment_year,r.gender,r.department,r.class_name,"
		if f.Batch > 0 {
			q = q.Where("r.batch_id=?", f.Batch)
		}
	}
	q = q.
		Joins("LEFT JOIN profiles p ON p.school=a.school AND p.account_id=a.id").
		Joins("LEFT JOIN credit_scores sc ON sc.account_id=a.id AND sc.school=a.school").
		Joins("LEFT JOIN buildings b ON b.school=a.school AND p.building_code=b.code").
		Joins("LEFT JOIN campuses c ON c.school=a.school AND c.code=b.campus_code").
		Joins("LEFT JOIN restriction_log l ON l.school=a.school AND l.account_id=a.id AND l.version=a.restriction_version")
	if f.ID > 0 {
		q = q.Where("a.id=?", f.ID)
	}
	if f.Before != 0 {
		q = q.Where(cursor+"<?", f.Before)
	}
	switch f.Status {
	case "restricted":
		q = q.Where("a.restricted_until>now()")
	case "pending":
		q = q.Where("a.verified_at IS NULL")
	case "normal":
		q = q.Where("a.verified_at IS NOT NULL AND (a.restricted_until IS NULL OR a.restricted_until<=now())")
	}
	if f.Query != "" {
		search := "strpos(lower(p.nickname),lower(?))>0 OR strpos(c.name,?)>0 OR (length(" + number + ")>2 AND right(" + number + ",2)=?)"
		args := []any{f.Query, f.Query, f.Query}
		if includeRoster {
			search += " OR strpos(r.name,?)>0 OR strpos(r.department,?)>0 OR strpos(r.class_name,?)>0 OR r.enrollment_year=?"
			args = append(args, f.Query, f.Query, f.Query, f.Query)
		}
		q = q.Where("("+search+")", args...)
	}
	err := q.Select(fields + cursor + ` AS cursor,a.id,p.nickname,p.avatar,c.name AS campus,coalesce(sc.score,80) AS score,a.verified_at IS NOT NULL AS verified,
 CASE WHEN length(` + number + `)>2 THEN '****'||right(` + number + `,2) ELSE '****' END AS masked,a.restriction_version AS version,a.restricted_until AS until,
 coalesce(a.restricted_until>now(),false) AS restricted,l.reason,l.actor_id,l.created_at AS changed_at`).Order(cursor + " DESC").Limit(50).Scan(&rows).Error
	return rows, err
}

func (s *Service) restrict(ctx context.Context, p Principal, key string, in restriction) (studentStatus, error) {
	var out studentStatus
	if err := p.Authorize(s.school, RestrictAccount); err != nil {
		return out, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.ID <= 0 || in.Version <= 0 || !identifier.MatchString(key) || in.Reason == "" || utf8.RuneCountInString(in.Reason) > 500 || strings.ContainsRune(in.Reason, 0) || in.Lift != (in.Until == nil) {
		return out, errInput
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		out, err = request.Once(tx, request.Key{School: s.school, ActorID: p.ID, Action: string(RestrictAccount), RequestID: key}, in, func() (studentStatus, error) {
			if !in.Lift && !in.Until.After(time.Now()) {
				return studentStatus{}, errInput
			}
			r := repository{tx}
			if err := r.updateRestriction(p, in); err != nil {
				return studentStatus{}, err
			}
			rows, err := r.studentStatuses(ctx, s.school, studentFilter{ID: in.ID}, false)
			if err != nil {
				return studentStatus{}, err
			}
			if len(rows) != 1 {
				return studentStatus{}, errMissing
			}
			return rows[0], nil
		})
		return err
	})
	return out, err
}

func (r repository) updateRestriction(p Principal, in restriction) error {
	var row struct {
		ID                 int64
		RestrictionVersion int
		RestrictedUntil    *time.Time
	}
	err := r.db.Raw("SELECT id,restriction_version,restricted_until FROM accounts WHERE school=? AND id=? AND role='student' FOR UPDATE", p.School, in.ID).Scan(&row).Error
	if err != nil {
		return err
	}
	if row.ID == 0 {
		return errMissing
	}
	if row.RestrictionVersion != in.Version || in.Lift && (row.RestrictedUntil == nil || !row.RestrictedUntil.After(time.Now())) {
		return errConflict
	}
	res := r.db.Exec(`UPDATE accounts SET restricted_until=?,restriction_version=restriction_version+1
 WHERE school=? AND id=? AND (?::timestamptz IS NULL OR ?::timestamptz>clock_timestamp())`, in.Until, p.School, in.ID, in.Until, in.Until)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return errInput
	}
	return r.db.Exec(`INSERT INTO restriction_log(school,account_id,version,actor_id,reason,previous_until,restricted_until)
 VALUES(?,?,?,?,?,?,?)`, p.School, in.ID, in.Version+1, p.ID, in.Reason, row.RestrictedUntil, in.Until).Error
}
