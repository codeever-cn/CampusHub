package identity

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"campushub/internal/migration"

	"gorm.io/gorm"
)

func mustExec(t *testing.T, db *gorm.DB, stmt string, args ...any) {
	t.Helper()
	if err := db.Exec(stmt, args...).Error; err != nil {
		t.Fatal(err)
	}
}

func TestMigrationTwice(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		db := emptyDB(t)
		if legacy {
			mustExec(t, db, Schema)
			mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash) VALUES ('demo','student','S01','dummy')")
			mustExec(t, db, "INSERT INTO applications(school,student_id,name) VALUES ('demo',1,'演示甲')")
		}
		for range 2 {
			if err := migration.Run(db, Schema); err != nil {
				t.Fatal(err)
			}
		}
		var count int
		if err := db.Raw("SELECT count(*) FROM schema_migrations").Scan(&count).Error; err != nil || count != migration.LatestVersion {
			t.Fatal(err, count)
		}
		if legacy {
			var ok bool
			if err := db.Raw("SELECT EXISTS(SELECT FROM accounts a JOIN applications p ON a.id=p.student_id WHERE a.id=1 AND p.status='pending' AND a.verified_at IS NULL AND a.number='S01')").Scan(&ok).Error; err != nil || !ok {
				t.Fatal("历史丢失或自动核验", err)
			}
			if db.Exec("INSERT INTO accounts(school,role,number,password_hash) VALUES ('demo','student','S01','dummy')").Error == nil {
				t.Fatal("重复学号")
			}
		}
	}
}

func TestMigrationRollback(t *testing.T) {
	db := testDB(t)
	mustExec(t, db, "CREATE TABLE account_grants(dummy int)")
	if migration.Run(db, Schema) == nil {
		t.Fatal("预期目标表名冲突")
	}
	var ok bool
	if err := db.Raw("SELECT to_regclass('schema_migrations') IS NULL AND NOT EXISTS(SELECT FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='accounts' AND column_name='verified_at')").Scan(&ok).Error; err != nil || !ok {
		t.Fatal("未整体回滚", err)
	}
}

func TestConcurrentMigration(t *testing.T) {
	db := emptyDB(t)
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- migration.Run(db, Schema) }()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	mustExec(t, db, "INSERT INTO schema_migrations(version) VALUES (99)")
	if migration.Run(db, Schema) == nil {
		t.Fatal("不得降级未知版本")
	}
}

func TestMigrationSearchPath(t *testing.T) {
	errRollbackProbe := errors.New("结束测试事务")
	db := emptyDB(t)
	if err := migration.Run(db, Schema); err != nil {
		t.Fatal(err)
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		// 临时 schema 随外层测试事务一起回滚。
		if err := tx.Exec("CREATE SCHEMA migration_target").Error; err != nil {
			return err
		}
		if err := tx.Exec("SELECT set_config('search_path','migration_target,' || current_setting('search_path'),true)").Error; err != nil {
			return err
		}
		if err := migration.Run(tx, Schema); err != nil {
			return err
		}
		var ok bool
		if err := tx.Raw("SELECT to_regclass('migration_target.account_grants') IS NOT NULL").Scan(&ok).Error; err != nil {
			return err
		}
		if !ok {
			t.Error("错误地复用了搜索路径下其他 schema 的版本记录")
		}
		return errRollbackProbe
	})
	if err != errRollbackProbe {
		t.Fatal(err)
	}
}

func TestGrantRefresh(t *testing.T) {
	db := emptyDB(t)
	if err := migration.Run(db, Schema); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash) VALUES ('demo','admin','A01','dummy')")
	mustExec(t, db, "INSERT INTO sessions VALUES (?,1,now()+interval '1 hour')", digest("admin-demo"))
	s := NewService(db)
	check := func(want error) {
		t.Helper()
		p, err := s.RequireActor(t.Context(), "admin-demo")
		if err != nil || p.Authorize("demo", AuditWallet) != want || p.Authorize("other", AuditWallet) != errMissing {
			t.Fatal("授权与当前学校或权限不符", err)
		}
	}
	check(errForbidden)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'wallet.audit')")
	check(nil)
	mustExec(t, db, "DELETE FROM account_grants")
	check(errForbidden)
}

func TestAccessMatrix(t *testing.T) {
	student := Principal{ID: 1, School: "demo", Role: "student", Verified: true}
	admin := Principal{ID: 2, School: "demo", Role: "admin"}
	if (Principal{}).Authorize("demo", ViewSelf) != errSession || student.Authorize("other", ViewSelf) != errMissing {
		t.Fatal("匿名或跨校")
	}
	if student.Authorize("demo", StartTrade) != nil || admin.Authorize("demo", AuditWallet) != errForbidden {
		t.Fatal("角色")
	}
	admin.Permissions = []string{"wallet.audit"}
	if admin.Authorize("demo", AuditWallet) != nil || admin.Authorize("demo", StartTrade) != errForbidden {
		t.Fatal("核查权限")
	}
	student.Restricted = true
	if student.Authorize("demo", StartTrade) != errForbidden || student.Authorize("demo", ViewSelf) != nil {
		t.Fatal("限制")
	}
	student.MustChangePassword = true
	if student.Authorize("demo", ViewSelf) != errChangeRequired {
		t.Fatal("首登")
	}
}

func TestV2Me(t *testing.T) {
	db := emptyDB(t)
	if err := migration.Run(db, Schema); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash) VALUES ('demo','student','S01','dummy')")
	mustExec(t, db, "INSERT INTO sessions VALUES (?,1,now()+interval '1 hour')", digest("demo-token"))
	r := Router(NewService(db))
	check := func(token string, status int, fragment string) {
		req := httptest.NewRequest("GET", "/api/v2/me", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status || !strings.Contains(w.Body.String(), fragment) || strings.Contains(w.Body.String(), "S01") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	check("", 401, "invalid_session")
	check("demo-token", 200, `"verified":false`)
	mustExec(t, db, "UPDATE accounts SET must_change_password=true")
	check("demo-token", 403, "password_change_required")
	mustExec(t, db, "UPDATE accounts SET must_change_password=false,verified_at=now(),restricted_until=now()+interval '1 day'")
	check("demo-token", 200, `"restricted":true`)
	mustExec(t, db, "DELETE FROM sessions")
	check("demo-token", 401, "invalid_session")
}
