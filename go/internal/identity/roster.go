package identity

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"campushub/internal/campus"
	"campushub/internal/market"
	"campushub/internal/message"
	"campushub/internal/migration"
	"campushub/internal/order"
	"campushub/internal/skill"
	"campushub/internal/wallet"
	"gorm.io/gorm"
)

var (
	errMismatch    = errors.New("identity_mismatch")
	documentFormat = regexp.MustCompile("^[0-9]{17}[0-9X]$")
)

func NewCampusService(db *gorm.DB, school, key string) (*Service, error) {
	if !identifier.MatchString(school) {
		return nil, errors.New("学校代码格式无效，请检查学校配置")
	}
	if len(strings.TrimSpace(key)) < 32 {
		return nil, errors.New("名册密钥不足 32 字节，请检查原名册密钥配置")
	}
	s := &Service{repo: repository{db}, school: school, rosterKey: []byte(key), campuses: campus.NewService(db), skills: skill.NewService(db), wallet: wallet.NewService(db)}
	s.market = market.NewService(db)
	s.orders = order.NewService(db)
	s.messages = message.NewService(db)
	if err := s.repo.checkDeployment(school, s.mac("key-check")); err != nil {
		return nil, err
	}
	return s, nil
}

// Ready 与启动时使用同一套校验，数据库恢复至错误版本或名册密钥变更时拒绝放行。
func (s *Service) Ready(ctx context.Context) error {
	return (repository{s.repo.db.WithContext(ctx)}).checkDeployment(s.school, s.mac("key-check"))
}

func (r repository) checkDeployment(school, keyCheck string) error {
	var versions struct{ First, Latest, Total int }
	if err := r.db.Raw(`SELECT coalesce(min(version),0) AS first, coalesce(max(version),0) AS latest,
 count(*) AS total FROM schema_migrations`).Scan(&versions).Error; err != nil {
		return errors.New("无法读取数据库迁移记录，请检查数据库初始化状态和读取权限")
	}
	if versions.Total > 0 && (versions.First != 1 || versions.Latest != versions.Total) {
		return errors.New("数据库迁移记录不连续，请核对目标库与备份")
	}
	if versions.Latest < migration.LatestVersion {
		return fmt.Errorf("数据库版本落后，当前 %03d，需要 %03d。请先备份并在副本验证，再在 go 目录执行 go run . migrate", versions.Latest, migration.LatestVersion)
	}
	if versions.Latest > migration.LatestVersion {
		return fmt.Errorf("数据库版本 %03d 高于服务支持的 %03d，请使用匹配的后端版本", versions.Latest, migration.LatestVersion)
	}
	var status struct{ SchoolOK, KeyOK bool }
	if err := r.db.Raw(`SELECT EXISTS (SELECT 1 FROM schools WHERE code=?) AS school_ok,
 NOT EXISTS (SELECT 1 FROM import_batches WHERE school=? AND key_check<>?) AS key_ok`,
		school, school, keyCheck).Scan(&status).Error; err != nil {
		return errors.New("无法读取学校与名册校验信息，请检查数据库结构和读取权限")
	}
	if !status.SchoolOK {
		return errors.New("当前数据库中没有配置的学校，请核对学校代码和目标库")
	}
	if !status.KeyOK {
		return errors.New("名册密钥与已导入的名册不匹配，请恢复导入时使用的原密钥")
	}
	return nil
}

func (s *Service) GrantRoster(ctx context.Context, school, number string) error {
	return s.grant(ctx, school, number, ImportRoster)
}
func (s *Service) GrantRestriction(ctx context.Context, school, number string) error {
	return s.grant(ctx, school, number, RestrictAccount)
}
func (s *Service) GrantStatistics(ctx context.Context, school, number string) error {
	return s.grant(ctx, school, number, ReadStatistics)
}
func (s *Service) GrantAudit(ctx context.Context, school, number string) error {
	return s.grant(ctx, school, number, AuditWallet)
}
func (s *Service) GrantPromotion(ctx context.Context, school, number string) error {
	return s.grant(ctx, school, number, ManagePromotion)
}
func (s *Service) GrantModeration(ctx context.Context, school, number string) error {
	return s.grant(ctx, school, number, ModerateContent)
}
func (s *Service) GrantCatalog(ctx context.Context, school, number string) error {
	return s.grant(ctx, school, number, ManageCatalog)
}
func (s *Service) GrantResolver(ctx context.Context, school, number string) error {
	return s.grant(ctx, school, number, ResolveCase)
}
func (s *Service) grant(ctx context.Context, school, number string, permission Action) error {
	a, err := s.repo.credentials(ctx, Credentials{School: school, Number: number}, "admin")
	if err != nil {
		return err
	}
	return s.repo.grant(ctx, a, permission)
}

func (r repository) grant(ctx context.Context, a account, permission Action) error {
	return r.db.WithContext(ctx).Exec("INSERT INTO account_grants(school,account_id,permission) VALUES (?,?,?) ON CONFLICT DO NOTHING", a.School, a.ID, permission).Error
}

type identityFields struct {
	Name     string `json:"name"`
	Number   string `json:"number"`
	IDNumber string `json:"idNumber"`
}

func (f *identityFields) normalize() bool {
	f.Name = strings.TrimSpace(f.Name)
	f.Number = strings.TrimSpace(f.Number)
	f.IDNumber = strings.ToUpper(strings.TrimSpace(f.IDNumber))
	return f.Name != "" && utf8.RuneCountInString(f.Name) <= 64 && identifier.MatchString(f.Number) && documentFormat.MatchString(f.IDNumber)
}

func (s *Service) mac(purpose string, fields ...string) string {
	m := hmac.New(sha256.New, s.rosterKey)
	for _, value := range append([]string{purpose, s.school}, fields...) {
		fmt.Fprintf(m, "%d:%s", len(value), value)
	}
	return hex.EncodeToString(m.Sum(nil))
}

type rosterEntry struct {
	RosterID                                            int64 `gorm:"->"`
	Version                                             int   `gorm:"->"`
	Name, EnrollmentYear, Gender, Department, ClassName string
	PhoneCipher, DocumentCipher                         []byte
	School, Number, Digest, DocumentDigest              string
	BatchID                                             int64
	AccountID                                           *int64
}

func (s *Service) entry(f identityFields) rosterEntry {
	return rosterEntry{School: s.school, Number: f.Number, Digest: s.mac("identity", f.Name, f.Number, f.IDNumber), DocumentDigest: s.mac("document", f.IDNumber)}
}

const maxRosterStudents = 10_000

type importRequest struct {
	CSV     string `json:"csv"`
	Preview bool   `json:"preview"`
}

type importResult struct {
	BatchID int64 `json:"batchId,string,omitempty"`
	Count   int   `json:"count"`
}

type rowIssue struct {
	Code string `json:"code"`
	Line int    `json:"line"`
}

type rowError struct {
	rowIssue
	Issues []rowIssue `json:"issues"`
}

func reportIssues(issues []rowIssue) rowError {
	return rowError{rowIssue: issues[0], Issues: issues}
}

func (e rowError) Error() string { return e.Code }

func (s *Service) importRoster(ctx context.Context, p Principal, in importRequest) (importResult, error) {
	var result importResult
	if err := p.Authorize(s.school, ImportRoster); err != nil {
		return result, err
	}
	if !utf8.ValidString(in.CSV) || strings.Contains(in.CSV, "\uFFFD") {
		return result, errInput
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(in.CSV, "\uFEFF")))
	columns := []string{"入学年份", "学号", "姓名", "性别", "身份证号", "电话号码", "院系", "班级"}
	reader.FieldsPerRecord = len(columns)
	header, err := reader.Read()
	if err != nil || !slices.Equal(header, columns) {
		return result, reportIssues([]rowIssue{{"invalid_header", 1}})
	}
	entries := []rosterEntry{}
	lines := []int{}
	numbers, docs := map[string]bool{}, map[string]bool{}
	fingerprints := []string{}
	var issues []rowIssue
	records := 0
	for {
		fields, err := reader.Read()
		if err == io.EOF {
			break
		}
		records++
		if err != nil {
			e, ok := err.(*csv.ParseError)
			if !ok {
				return result, errInput
			}
			if records > maxRosterStudents {
				issues = append(issues, rowIssue{"too_many_rows", e.StartLine})
				break
			}
			issues = append(issues, rowIssue{"invalid_row", e.StartLine})
			if !errors.Is(err, csv.ErrFieldCount) {
				break
			}
			continue
		}
		line, _ := reader.FieldPos(0)
		if records > maxRosterStudents {
			issues = append(issues, rowIssue{"too_many_rows", line})
			break
		}
		f := studentFields{EnrollmentYear: fields[0], Number: fields[1], Name: fields[2], Gender: fields[3], IDNumber: fields[4], Phone: fields[5], Department: fields[6], ClassName: fields[7]}
		if code := f.normalize(true); code != "" {
			issues = append(issues, rowIssue{code, line})
			continue
		}
		entry, err := s.recordEntry(f, "")
		if err != nil {
			return result, err
		}
		if numbers[f.Number] || docs[entry.DocumentDigest] {
			issues = append(issues, rowIssue{"duplicate_row", line})
			continue
		}
		numbers[f.Number], docs[entry.DocumentDigest] = true, true
		entries = append(entries, entry)
		lines = append(lines, line)
		fingerprints = append(fingerprints, s.mac("roster-row", entry.Digest, f.EnrollmentYear, f.Gender, f.Phone, f.Department, f.ClassName))
	}
	if len(issues) > 0 {
		return result, reportIssues(issues)
	}
	if len(entries) == 0 {
		return result, errInput
	}
	fingerprint := s.mac("batch", fingerprints...)
	result.Count = len(entries)
	err = s.repo.transaction(ctx, func(r repository) error {
		id, err := r.saveBatch(p, entries, lines, fingerprint, s.mac("key-check"), in.Preview)
		result.BatchID = id
		return err
	})
	return result, err
}

// 同校导入串行化。确认时重新执行预检，批次和名册行原子写入。
func (r repository) saveBatch(p Principal, entries []rosterEntry, lines []int, fingerprint, keyCheck string, preview bool) (int64, error) {
	if err := r.lockRosterSchool(p.School); err != nil {
		return 0, err
	}
	if err := r.checkDeployment(p.School, keyCheck); err != nil {
		return 0, err
	}
	var id int64
	err := r.db.Raw("SELECT id FROM import_batches WHERE school=? AND fingerprint=?", p.School, fingerprint).Scan(&id).Error
	if err == nil && id != 0 {
		var removed bool
		err = r.db.Raw("SELECT EXISTS(SELECT FROM admin_trash WHERE school=? AND kind='batch' AND target_id=?)", p.School, id).Scan(&removed).Error
		if removed {
			return 0, errConflict
		}
	}
	if err != nil || id != 0 {
		return id, err
	}
	numbers, docs := []string{}, []string{}
	for _, e := range entries {
		numbers = append(numbers, e.Number)
		docs = append(docs, e.DocumentDigest)
	}
	var conflicts []rosterEntry
	if err := r.db.Table("roster").Select("number,document_digest").Where("school=? AND (number IN ? OR document_digest IN ?)", p.School, numbers, docs).Find(&conflicts).Error; err != nil {
		return 0, err
	}
	// 整年级重导时可能每行都冲突，按学号和证件摘要分别查找，保持原表顺序。
	existingNumbers := make(map[string]bool, len(conflicts))
	existingDocs := make(map[string]bool, len(conflicts))
	for _, old := range conflicts {
		existingNumbers[old.Number] = true
		existingDocs[old.DocumentDigest] = true
	}
	var issues []rowIssue
	for i, e := range entries {
		if existingNumbers[e.Number] || existingDocs[e.DocumentDigest] {
			issues = append(issues, rowIssue{"roster_conflict", lines[i]})
		}
	}
	if len(issues) > 0 {
		return 0, reportIssues(issues)
	}
	if preview {
		return 0, nil
	}
	if err := r.db.Raw("INSERT INTO import_batches(school,operator_id,fingerprint,row_count,key_check) VALUES (?,?,?,?,?) RETURNING id", p.School, p.ID, fingerprint, len(entries), keyCheck).Scan(&id).Error; err != nil {
		return 0, err
	}
	for i := range entries {
		entries[i].BatchID = id
	}
	return id, r.db.Table("roster").CreateInBatches(entries, 200).Error
}
