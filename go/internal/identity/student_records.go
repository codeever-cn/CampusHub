package identity

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"campushub/internal/request"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type studentFields struct {
	EnrollmentYear string `json:"enrollmentYear"`
	Number         string `json:"number"`
	Name           string `json:"name"`
	Gender         string `json:"gender"`
	IDNumber       string `json:"idNumber,omitempty"`
	Phone          string `json:"phone"`
	Department     string `json:"department"`
	ClassName      string `json:"className"`
}
type studentRecord struct {
	studentFields
	MaskedIDNumber string `json:"maskedIdNumber"`
	Version        int    `json:"version"`
	Verified       bool   `json:"verified"`
}
type recordChange struct {
	studentFields
	Version int    `json:"version"`
	Reason  string `json:"reason"`
}
type recordReceipt struct {
	Version  int  `json:"version"`
	Reverify bool `json:"reverify"`
}
type studentCreate struct {
	studentFields
	Reason string `json:"reason"`
}
type rosterReceipt struct {
	RosterID int64 `json:"rosterId,string"`
	BatchID  int64 `json:"batchId,string,omitempty"`
	Version  int   `json:"version"`
}

var yearFormat = regexp.MustCompile(`^[1-9][0-9]{3}$`)
var phoneFormat = regexp.MustCompile(`^(1[3-9][0-9]{9}|0[0-9]{2,3}-?[0-9]{7,8})$`)

func recordText(text string, limit int) bool {
	return text != "" && utf8.RuneCountInString(text) <= limit && !strings.ContainsRune(text, unicode.ReplacementChar) && strings.IndexFunc(text, unicode.IsControl) < 0
}

func (f *studentFields) normalize(requireDocument bool) string {
	for _, v := range []*string{&f.EnrollmentYear, &f.Number, &f.Name, &f.Gender, &f.IDNumber, &f.Phone, &f.Department, &f.ClassName} {
		*v = strings.TrimSpace(*v)
	}
	f.IDNumber = strings.ToUpper(f.IDNumber)
	switch {
	case !yearFormat.MatchString(f.EnrollmentYear):
		return "invalid_year"
	case !identifier.MatchString(f.Number) || !recordText(f.Name, 64) || (requireDocument || f.IDNumber != "") && !documentFormat.MatchString(f.IDNumber):
		return "invalid_row"
	case f.Gender != "男" && f.Gender != "女":
		return "invalid_gender"
	case !phoneFormat.MatchString(f.Phone):
		return "invalid_phone"
	case !recordText(f.Department, 64):
		return "invalid_department"
	case !recordText(f.ClassName, 64):
		return "invalid_class"
	}
	return ""
}

// 电话和身份证号分别使用独立用途的派生密钥。
func (s *Service) rosterCipher(purpose string) (cipher.AEAD, error) {
	key, err := hex.DecodeString(s.mac(purpose))
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (s *Service) studentDigest(name, number, document string) string {
	return s.mac("roster-identity-v2", name, number, document)
}

func (s *Service) recordEntry(f studentFields, document string) (rosterEntry, error) {
	var encrypted []byte
	if f.IDNumber != "" {
		document = s.mac("document", f.IDNumber)
		box, err := s.rosterCipher("roster-document-key")
		if err != nil {
			return rosterEntry{}, err
		}
		encrypted = box.Seal(nil, nil, []byte(f.IDNumber), []byte(document))
	}
	aead, err := s.rosterCipher("roster-phone-key")
	if err != nil {
		return rosterEntry{}, err
	}
	return rosterEntry{
		School: s.school, Number: f.Number, Name: f.Name, EnrollmentYear: f.EnrollmentYear, Gender: f.Gender,
		Department: f.Department, ClassName: f.ClassName, DocumentDigest: document,
		Digest:         s.studentDigest(f.Name, f.Number, document),
		DocumentCipher: encrypted,
		PhoneCipher:    aead.Seal(nil, nil, []byte(f.Phone), []byte(document)),
	}, nil
}

func (s *Service) recordAccess(p Principal) error {
	if err := p.Authorize(s.school, RestrictAccount); err != nil {
		return err
	}
	return p.Authorize(s.school, ImportRoster)
}

func (r repository) recordByID(ctx context.Context, school string, id int64, lock bool) (rosterEntry, error) {
	var row rosterEntry
	db := r.db.WithContext(ctx).Table("roster").Where("school=? AND roster_id=? AND deleted_at IS NULL", school, id)
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := db.Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, errMissing
	}
	return row, err
}

func (s *Service) studentRecord(ctx context.Context, p Principal, id int64) (studentRecord, error) {
	var out studentRecord
	if err := s.recordAccess(p); err != nil {
		return out, err
	}
	row, err := s.repo.recordByID(ctx, p.School, id, false)
	if err != nil {
		return out, err
	}
	out.Version = row.Version
	out.Verified = row.AccountID != nil
	out.Number, out.Name, out.Gender = row.Number, row.Name, row.Gender
	out.EnrollmentYear, out.Department, out.ClassName = row.EnrollmentYear, row.Department, row.ClassName
	if len(row.DocumentCipher) > 0 {
		doc, err := s.documentNumber(row)
		if err != nil {
			return studentRecord{}, err
		}
		out.MaskedIDNumber = doc[:6] + "********" + doc[14:]
	}
	if len(row.PhoneCipher) > 0 {
		aead, err := s.rosterCipher("roster-phone-key")
		if err != nil {
			return out, err
		}
		value, err := aead.Open(nil, nil, row.PhoneCipher, []byte(row.DocumentDigest))
		if err != nil {
			return out, err
		}
		out.Phone = string(value)
	}
	return out, nil
}

func (s *Service) updateStudentRecord(ctx context.Context, p Principal, id int64, key string, in recordChange) (recordReceipt, error) {
	var out recordReceipt
	if err := s.recordAccess(p); err != nil {
		return out, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if id <= 0 || in.Version <= 0 || !identifier.MatchString(key) || !recordText(in.Reason, 200) || in.normalize(false) != "" {
		return out, errInput
	}
	// 请求记录只保留校验值和回执，排除姓名、学号、电话和证件明文。
	signature := s.mac("roster-edit", strconv.FormatInt(id, 10), strconv.Itoa(in.Version), in.Number, in.Name, in.IDNumber, in.Gender, in.Phone, in.EnrollmentYear, in.Department, in.ClassName, in.Reason)
	err := s.repo.transaction(ctx, func(r repository) error {
		var err error
		out, err = request.Once(r.db, request.Key{School: p.School, ActorID: p.ID, Action: "roster.edit", RequestID: key}, signature, func() (recordReceipt, error) {
			// 与批量导入串行，再按注册流程的相同顺序锁定名册和旧账号。
			if err := r.lockRosterSchool(p.School); err != nil {
				return recordReceipt{}, err
			}
			old, err := r.recordByID(ctx, p.School, id, true)
			if err != nil {
				return recordReceipt{}, err
			}
			if old.Version != in.Version {
				return recordReceipt{}, errConflict
			}
			// 旧版未存姓名，第一次补录必须同时提供证件号。
			if old.Name == "" && in.IDNumber == "" {
				return recordReceipt{}, errInput
			}
			entry, err := s.recordEntry(in.studentFields, old.DocumentDigest)
			if err != nil {
				return recordReceipt{}, err
			}
			identityChanged := entry.Digest != old.Digest
			if in.IDNumber == "" {
				entry.DocumentCipher = old.DocumentCipher
			}
			if old.Name == "" {
				identityChanged = s.entry(identityFields{in.Name, in.Number, in.IDNumber}).Digest != old.Digest
			}
			return r.saveStudentRecord(p, old, entry, identityChanged, in.Reason)
		})
		return err
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return recordReceipt{}, errRosterConflict
	}
	return out, err
}

var errRosterConflict = errors.New("roster_conflict")

func (s *Service) createStudentRecord(ctx context.Context, p Principal, key string, in studentCreate) (rosterReceipt, error) {
	var out rosterReceipt
	if err := s.recordAccess(p); err != nil {
		return out, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if !identifier.MatchString(key) || !recordText(in.Reason, 200) || in.normalize(true) != "" {
		return out, errInput
	}
	entry, err := s.recordEntry(in.studentFields, "")
	if err != nil {
		return out, err
	}
	signature := s.mac("roster-create", entry.Digest, in.EnrollmentYear, in.Gender, in.Phone, in.Department, in.ClassName, in.Reason)
	// 手工录入也生成单人批次。独立指纹避免复用已导入、后来又编辑过的批次。
	fingerprint := s.mac("manual-batch", strconv.FormatInt(p.ID, 10), key, signature)
	err = s.repo.transaction(ctx, func(r repository) error {
		var e error
		out, e = request.Once(r.db, request.Key{School: p.School, ActorID: p.ID, Action: "roster.create", RequestID: key}, signature, func() (rosterReceipt, error) {
			batch, err := r.saveBatch(p, []rosterEntry{entry}, []int{1}, fingerprint, s.mac("key-check"), false)
			var issue rowError
			if errors.As(err, &issue) {
				return rosterReceipt{}, errRosterConflict
			}
			if err != nil {
				return rosterReceipt{}, err
			}
			return r.recordCreatedStudent(p, batch, in.Reason)
		})
		return e
	})
	return out, err
}

func (r repository) recordCreatedStudent(p Principal, batch int64, reason string) (rosterReceipt, error) {
	var out rosterReceipt
	if err := r.db.Raw("SELECT roster_id,version FROM roster WHERE school=? AND batch_id=?", p.School, batch).Scan(&out).Error; err != nil {
		return out, err
	}
	if out.RosterID == 0 {
		return out, errConflict
	}
	out.BatchID = batch
	err := r.db.Exec(`INSERT INTO student_record_events(school,roster_id,version,actor_id,identity_changed,reason,action)
 VALUES(?,?,?,?,false,?,'create')`, p.School, out.RosterID, out.Version, p.ID, reason).Error
	return out, err
}

type rosterStatusChange struct {
	Action  string `json:"action"`
	Version int    `json:"version"`
	Reason  string `json:"reason"`
}

func (s *Service) changeRosterStatus(ctx context.Context, p Principal, id int64, key string, in rosterStatusChange) (rosterReceipt, error) {
	var out rosterReceipt
	if err := p.Authorize(s.school, ManageAdmins); err != nil {
		return out, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if id <= 0 || !identifier.MatchString(key) || in.Version <= 0 || !recordText(in.Reason, 200) || (in.Action != "delete" && in.Action != "restore") {
		return out, errInput
	}
	err := s.repo.transaction(ctx, func(r repository) error {
		var err error
		payload := struct {
			ID     int64
			Change rosterStatusChange
		}{id, in}
		out, err = request.Once(r.db, request.Key{School: p.School, ActorID: p.ID, Action: "roster.status", RequestID: key}, payload, func() (rosterReceipt, error) {
			return r.applyRosterStatus(p, id, in)
		})
		return err
	})
	return out, err
}

func (r repository) applyRosterStatus(p Principal, id int64, in rosterStatusChange) (rosterReceipt, error) {
	var out rosterReceipt
	if err := r.lockRosterSchool(p.School); err != nil {
		return out, err
	}
	var row struct {
		Number         string
		Version        int
		Bound, Deleted bool
	}
	res := r.db.Raw(`SELECT number,version,account_id IS NOT NULL AS bound,deleted_at IS NOT NULL AS deleted
 FROM roster WHERE school=? AND roster_id=? FOR UPDATE`, p.School, id).Scan(&row)
	if res.Error != nil {
		return out, res.Error
	}
	if res.RowsAffected == 0 {
		return out, errMissing
	}
	if row.Bound || row.Version != in.Version || row.Deleted != (in.Action == "restore") {
		return out, errConflict
	}
	// 身份更正会临时清空 account_id，重核期间原登录账号仍受保护。
	var exists bool
	if err := r.db.Raw("SELECT EXISTS(SELECT FROM accounts WHERE school=? AND role='student' AND number=?)", p.School, row.Number).Scan(&exists).Error; err != nil {
		return out, err
	}
	if exists {
		return out, errConflict
	}
	if err := r.db.Exec(`UPDATE roster SET deleted_at=CASE WHEN ? THEN now() ELSE NULL END,version=version+1
 WHERE school=? AND roster_id=?`, in.Action == "delete", p.School, id).Error; err != nil {
		return out, err
	}
	out = rosterReceipt{RosterID: id, Version: row.Version + 1}
	err := r.db.Exec(`INSERT INTO student_record_events(school,roster_id,version,actor_id,identity_changed,reason,action)
 VALUES(?,?,?,?,false,?,?)`, p.School, id, out.Version, p.ID, in.Reason, in.Action).Error
	return out, err
}

func (r repository) lockRosterSchool(school string) error {
	// 名册写入仍按学校串行，同时允许注册事务校验 accounts.school 外键。
	return r.db.Exec("SELECT code FROM schools WHERE code=? FOR NO KEY UPDATE", school).Error
}

func (r repository) saveStudentRecord(p Principal, old, next rosterEntry, identityChanged bool, reason string) (recordReceipt, error) {
	var out recordReceipt
	if identityChanged {
		if next.Number != old.Number {
			var taken bool
			if err := r.db.Raw("SELECT EXISTS(SELECT 1 FROM accounts WHERE school=? AND role='student' AND number=?)", p.School, next.Number).Scan(&taken).Error; err != nil {
				return out, err
			}
			if taken {
				return out, errRosterConflict
			}
		}
		// 已绑定学生保留账号编号、原密码和业务关系。再次更正待核验学号时也同步原账号。
		var id int64
		if err := r.db.Raw("SELECT id FROM accounts WHERE school=? AND role='student' AND number=? FOR UPDATE", p.School, old.Number).Scan(&id).Error; err != nil {
			return out, err
		}
		if old.AccountID != nil && *old.AccountID != id {
			return out, errConflict
		}
		if id > 0 {
			if err := r.db.Exec("UPDATE accounts SET number=?,verified_at=NULL WHERE school=? AND id=?", next.Number, p.School, id).Error; err != nil {
				return out, err
			}
			if err := r.invalidateSessions(id); err != nil {
				return out, err
			}
			out.Reverify = true
		}
	}
	err := r.db.Exec(`UPDATE roster SET number=?,name=?,gender=?,enrollment_year=?,phone_cipher=?,department=?,class_name=?,
 digest=?,document_digest=?,document_cipher=?,account_id=CASE WHEN ? THEN NULL ELSE account_id END,version=version+1
 WHERE school=? AND roster_id=?`, next.Number, next.Name, next.Gender, next.EnrollmentYear, next.PhoneCipher, next.Department, next.ClassName,
		next.Digest, next.DocumentDigest, next.DocumentCipher, identityChanged, p.School, old.RosterID).Error
	if err != nil {
		return out, err
	}
	out.Version = old.Version + 1
	err = r.db.Exec(`INSERT INTO student_record_events(school,roster_id,version,actor_id,identity_changed,reason)
 VALUES(?,?,?,?,?,?)`, p.School, old.RosterID, out.Version, p.ID, identityChanged, reason).Error
	return out, err
}
