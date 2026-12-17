package identity

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestCredentials(t *testing.T) {
	for _, c := range []Credentials{
		{"", "S0001", "long-enough"}, {"demo", " ", "long-enough"},
		{"demo", "S0001", "short"}, {"demo", "S0001", strings.Repeat("密", 25)},
	} {
		if c.valid() {
			t.Fatal("非法凭据未被拒绝")
		}
	}
	if !(Credentials{"demo", "S0001", "long-enough"}).valid() {
		t.Fatal("正常凭据被拒绝")
	}
}

func TestStudentAccess(t *testing.T) {
	for _, state := range []string{"unsubmitted", "pending", "rejected", "approved"} {
		for _, role := range []string{"admin", "student"} {
			p := Principal{Role: role, Status: state}
			if p.CanParticipate() != (role == "student" && state == "approved") {
				t.Fatal(role, state)
			}
		}
	}
}

func TestApplicationConcurrencyAndRollback(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	s := NewService(db)
	create := func(role string) Principal {
		a := account{School: "demo", Role: role, Number: "S12345", PasswordHash: "disabled"}
		if err := s.repo.insertAccount(ctx, &a); err != nil {
			t.Fatal(err)
		}
		return Principal{ID: a.ID, School: a.School, Number: a.Number, Role: a.Role}
	}
	p := create("student")
	admin := create("admin")
	type result struct {
		receipt Receipt
		err     error
	}
	const n = 10
	done := make(chan result, n)
	start := make(chan struct{})
	for range n {
		go func() {
			<-start
			a, err := s.submit(ctx, p, Submission{"演示甲", p.Number})
			done <- result{a, err}
		}()
	}
	close(start)
	var id int64
	for range n {
		got := <-done
		if got.err != nil || got.receipt.Status != "pending" || (id != 0 && id != got.receipt.ID) {
			t.Fatalf("并发重提失败 %v", got)
		}
		id = got.receipt.ID
	}
	if _, err := s.submit(ctx, p, Submission{"演示乙", p.Number}); err != errConflict {
		t.Fatal("待审期间不允许覆盖资料")
	}
	// 在写入结论后模拟业务失败，事务必须撤销该结论。
	injected := errors.New("test: rollback")
	err := s.repo.transaction(ctx, func(tx repository) error {
		if err := tx.decide(id, admin.ID, Decision{"approved", ""}); err != nil {
			return err
		}
		return injected
	})
	if err != injected {
		t.Fatal(err)
	}
	if items, err := s.queue(ctx, admin); err != nil || len(items) != 1 || items[0].MaskedNumber != "****2345" {
		t.Fatal("回滚后待办错误", err)
	}

	for _, decision := range []Decision{{"approved", ""}, {"rejected", "需修正"}} {
		go func() {
			_, err := s.review(ctx, admin, id, decision)
			done <- result{err: err}
		}()
	}
	a, b := (<-done).err, (<-done).err
	if !((a == nil && b == errConflict) || (b == nil && a == errConflict)) {
		t.Fatal("并发审核应仅有一方成功", a, b)
	}
	var count int64
	if err := db.Model(&application{}).Where("student_id=? AND reviewer_id=? AND reviewed_at IS NOT NULL", p.ID, admin.ID).Count(&count).Error; err != nil || count != 1 {
		t.Fatal("审核记录错误", err)
	}
}

// 每次在专用测试库里创建独立 schema，连接池内所有连接都限定在该 schema。
func emptyDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("CAMPUSHUB_TEST_DSN")
	if dsn == "" {
		t.Skip("未配置 CAMPUSHUB_TEST_DSN")
	}
	open := func(d string) *gorm.DB {
		db, err := gorm.Open(postgres.Open(d), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		if err != nil {
			t.Fatal(err)
		}
		sqlDB, err := db.DB()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { sqlDB.Close() })
		return db
	}
	base := open(dsn)
	var name string
	if err := base.Raw("SELECT current_database()").Scan(&name).Error; err != nil || !strings.HasSuffix(name, "_test") {
		t.Fatal("需要名称以 _test 结尾的独立数据库")
	}
	schema := fmt.Sprintf("identity_%d", time.Now().UnixNano())
	if err := base.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := base.Exec("DROP SCHEMA " + schema + " CASCADE").Error; err != nil {
			t.Error(err)
		}
	})
	db := open(dsn + " search_path=" + schema)
	var current string
	if err := db.Raw("SELECT current_schema()").Scan(&current).Error; err != nil || current != schema {
		t.Fatal("测试 schema 隔离失败")
	}
	return db
}

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := emptyDB(t)
	if err := db.Exec(Schema).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO schools(code) VALUES ('second')").Error; err != nil {
		t.Fatal(err)
	}
	return db
}

func TestIdentityFlow(t *testing.T) {
	db := testDB(t)
	s := NewService(db)
	const student = `{"school":"demo","number":"S0001","password":"demo-password"}`
	for _, school := range []string{"demo", "second"} {
		if err := s.CreateAdmin(t.Context(), Credentials{school, "reviewer", "demo-password"}); err != nil {
			t.Fatal(err)
		}
	}
	router := Router(s)
	call := func(method, path, token, body string, want int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d", method, path, w.Code, want)
		}
		for _, secret := range []string{"S0001", "demo-password", "password_hash", "token_hash"} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatal("响应泄露敏感字段")
			}
		}
		var result map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	post := func(path, token, body string, want int) map[string]any {
		t.Helper()
		return call(http.MethodPost, path, token, body, want)
	}
	post("/register", "", strings.Replace(student, "}", `,"role":"admin"}`, 1), 400)
	post("/register", "", student+"{}", 400)
	post("/register", "", student, 201)
	post("/register", "", student, 409)
	post("/register", "", strings.Replace(student, "demo", "second", 1), 201)
	missing := post("/login", "", strings.Replace(student, "S0001", "S8888", 1), 401)
	wrong := post("/login", "", strings.Replace(student, "demo-password", "wrong-password", 1), 401)
	if missing["code"] != "invalid_credentials" || wrong["code"] != missing["code"] {
		t.Fatal("登录失败应统一提示")
	}
	login := post("/login", "", student, 200)
	if login["status"] != "unsubmitted" {
		t.Fatal("初始状态错误")
	}
	token := login["token"].(string)
	adminLogin := strings.Replace(student, "S0001", "reviewer", 1)
	admin := post("/admin/login", "", adminLogin, 200)["token"].(string)
	other := post("/admin/login", "", strings.Replace(adminLogin, "demo", "second", 1), 200)["token"].(string)
	const body = `{"name":"演示甲","number":"S0001"}`
	const list = "/admin/applications"
	post("/applications", admin, body, 403)
	post("/applications", token, strings.Replace(body, "S0001", "S9999", 1), 400)
	a := post("/applications", token, body, 200)
	if a["status"] != "pending" || post("/applications", token, body, 200)["id"] != a["id"] {
		t.Fatal("申请未去重")
	}
	call("GET", list, token, "", 403)
	call("GET", list, "", "", 401)
	if len(call("GET", list, other, "", 200)["items"].([]any)) != 0 {
		t.Fatal("跨校泄露")
	}
	if len(call("GET", list, admin, "", 200)["items"].([]any)) != 1 {
		t.Fatal("待办数错误")
	}
	path := fmt.Sprintf("%s/%.0f/review", list, a["id"])
	const approve = `{"decision":"approved"}`
	post(path, other, approve, 404)
	post(path, token, approve, 403)
	post(path, admin, `{"decision":"rejected"}`, 400)
	post(path, admin, `{"decision":"rejected","reason":"姓名需修正"}`, 200)
	post(path, admin, approve, 409)
	me := func() map[string]any { return call("GET", "/me", token, "", 200) }
	if got := me(); got["status"] != "rejected" || got["reason"] != "姓名需修正" {
		t.Fatal("未返回驳回理由")
	}
	b := post("/applications", token, strings.Replace(body, "甲", "乙", 1), 200)
	if b["id"] == a["id"] {
		t.Fatal("重提覆盖历史")
	}
	path = fmt.Sprintf("%s/%.0f/review", list, b["id"])
	post(path, admin, approve, 200)
	if me()["status"] != "approved" {
		t.Fatal("认证未生效")
	}
	post("/applications", token, body, 409)
	post("/logout", token, "", 200)
	call("GET", "/me", token, "", 401)
	post("/logout", token, "", 401)
	if post("/login", "", student, 200)["status"] != "approved" {
		t.Fatal("认证未持久化")
	}
	if err := db.Exec("UPDATE sessions SET expires_at=now()-interval '1 second'").Error; err != nil {
		t.Fatal(err)
	}
	call("GET", list, admin, "", 401)
}
