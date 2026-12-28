package identity

import (
	"strings"
	"testing"

	"campushub/internal/migration"
)

func TestRosterPasswordRegistration(t *testing.T) {
	db, r, token := campusFixture(t)
	mustExec(t, db, "UPDATE accounts SET school_admin=true WHERE id=1")
	requestV2(t, r, "/admin/roster/imports", token, importBody(rosterCSV, false), 200)
	for _, bad := range []string{"", "weak", "Wtc@01001X"} {
		requestV2(t, r, "/register", "", strings.Replace(signup, "InitialTest1", bad, 1), 400)
	}
	requestV2(t, r, "/register", "", strings.Replace(signup, "}", `,"activationCode":"ABCD2345EFGH6789"}`, 1), 400)
	requestV2(t, r, "/register", "", strings.Replace(signup, "}", `,"previousPassword":"OtherDemo1"}`, 1), 400)
	mustExec(t, db, "ALTER TABLE profiles ADD CONSTRAINT reject_new CHECK (nickname<>'演示甲')")
	requestV2(t, r, "/register", "", signup, 500)
	mustExec(t, db, "ALTER TABLE profiles DROP CONSTRAINT reject_new")
	requestV2(t, r, "/register", "", signup, 201)
	requestV2(t, r, "/register", "", strings.Replace(signup, "InitialTest1", "OverrideDemo1", 1), 400)
	requestV2(t, r, "/login", "", initialLogin, 200)
	requestV2(t, r, "/login", "", `{"number":"0001","password":"Wtc@01001X"}`, 401)
}

func TestIssuanceRemoved(t *testing.T) {
	db, r, token := campusFixture(t)
	mustExec(t, db, "UPDATE accounts SET school_admin=true WHERE id=1")
	requestV2(t, r, "/admin/roster/imports", token, importBody(rosterCSV, false), 200)
	if got := businessPost(r, token, "admin/activation-codes", "issue", `{"batchId":"1"}`).Code; got != 404 {
		t.Fatalf("旧签发接口返回 %d", got)
	}
}

func TestInitialPasswordCutover(t *testing.T) {
	db, r, admin := campusFixture(t)
	mustExec(t, db, "UPDATE accounts SET school_admin=true WHERE id=1")
	csv := rosterCSV + "2026,0002,演示乙,女,00000020000101002X,13800000002,计算机学院,软件二班\n"
	requestV2(t, r, "/admin/roster/imports", admin, importBody(csv, false), 200)
	requestV2(t, r, "/register", "", signup, 201)
	second := strings.NewReplacer("0001\"", "0002\"", "演示甲", "演示乙", "01X", "02X").Replace(signup)
	requestV2(t, r, "/register", "", second, 201)
	firstSession := requestV2(t, r, "/login", "", initialLogin, 200)["token"].(string)
	secondSession := requestV2(t, r, "/login", "", strings.Replace(initialLogin, "0001", "0002", 1), 200)["token"].(string)
	// 仅在全新隔离 schema 中还原 027 的初始密码标志和表结构。
	mustExec(t, db, "UPDATE accounts SET must_change_password=true WHERE number='0001'")
	mustExec(t, db, "DROP VIEW admin_trash; ALTER TABLE student_record_events DROP COLUMN removal_id; DROP TABLE admin_removals; DROP INDEX closed_cases")
	mustExec(t, db, "DROP TABLE student_activations")
	mustExec(t, db, "ALTER TABLE buildings DROP COLUMN deleted_at")
	mustExec(t, db, "ALTER TABLE skill_tags DROP COLUMN deleted_at")
	mustExec(t, db, "ALTER TABLE filter_words DROP COLUMN deleted_at")
	mustExec(t, db, "DROP INDEX catalog_building_versions")
	mustExec(t, db, "ALTER TABLE catalog_log DROP CONSTRAINT catalog_log_deleted_check, ADD CONSTRAINT catalog_log_check CHECK (NOT deleted OR kind='campus')")
	mustExec(t, db, "DELETE FROM schema_migrations WHERE version>=28")
	for range 2 {
		if err := migration.Run(db, Schema); err != nil {
			t.Fatal(err)
		}
	}
	requestV2(t, r, "/me", firstSession, "", 401)
	requestV2(t, r, "/me", secondSession, "", 200)
	requestV2(t, r, "/login", "", initialLogin, 401)
	before := requestV2(t, r, "/admin/roster/1", admin, "", 200)
	if before["verified"] != false {
		t.Fatal("旧初始密码账号应重新核验")
	}
	requestV2(t, r, "/register", "", strings.Replace(signup, "InitialTest1", "NewDemo123", 1), 201)
	requestV2(t, r, "/login", "", `{"number":"0001","password":"NewDemo123"}`, 200)
	var count int64
	if err := db.Table("accounts").Count(&count).Error; err != nil || count != 3 {
		t.Fatal("应保留原账号")
	}
}
