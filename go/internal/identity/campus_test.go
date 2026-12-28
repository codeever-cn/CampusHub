package identity

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"campushub/internal/migration"
	"gorm.io/gorm"
)

const rosterColumns = "入学年份,学号,姓名,性别,身份证号,电话号码,院系,班级\n"
const rosterCSV = rosterColumns + "2026,0001,演示甲,男,00000020000101001x,13800000001,计算机学院,软件一班\n"
const signup = `{"newPassword":"InitialTest1","name":"演示甲","number":"0001","idNumber":"00000020000101001X"}`
const initialLogin = `{"number":"0001","password":"InitialTest1"}`

func TestStartupMigrationMessage(t *testing.T) {
	db := emptyDB(t)
	if err := migration.Run(db, Schema); err != nil {
		t.Fatal(err)
	}
	// 仅在隔离测试 schema 中模拟应用版本领先数据库一版。
	mustExec(t, db, "DELETE FROM schema_migrations WHERE version=?", migration.LatestVersion)
	key := strings.Repeat("k", 32)
	_, err := NewCampusService(db, "demo", key)
	want := fmt.Sprintf("当前 %03d，需要 %03d", migration.LatestVersion-1, migration.LatestVersion)
	if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "go run . migrate") || strings.Contains(err.Error(), key) {
		t.Fatal("应单独提示实际版本、目标版本和迁移命令")
	}
}

func TestAccountCutover(t *testing.T) {
	db := testDB(t)
	if _, err := NewCampusService(db, "demo", strings.Repeat("k", 32)); err == nil {
		t.Fatal("未迁移也能启动")
	}
	old := NewService(db)
	if err := old.create(t.Context(), Credentials{"demo", "0001", "PriorDemo1"}, "student"); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, "INSERT INTO applications(school,student_id,name) VALUES ('demo',1,'演示甲')")
	mustExec(t, db, "INSERT INTO sessions VALUES (?,1,now()+interval '1 hour')", digest("old-token"))
	if err := old.CreateAdmin(t.Context(), Credentials{"demo", "reviewer", "AdminDemo1"}); err != nil {
		t.Fatal(err)
	}
	if err := migration.Run(db, Schema); err != nil {
		t.Fatal(err)
	}
	s, err := NewCampusService(db, "demo", strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.GrantRoster(t.Context(), "demo", "reviewer"); err != nil {
		t.Fatal(err)
	}
	r := Router(s)
	requestV2(t, r, "/me", "old-token", "", 401)
	mustExec(t, db, "INSERT INTO profiles(school,account_id,nickname,avatar,bio) VALUES ('demo',1,'自选昵称','sun','')")
	token := requestV2(t, r, "/admin/login", "", `{"number":"reviewer","password":"AdminDemo1"}`, 200)["token"].(string)
	requestV2(t, r, "/admin/roster/imports", token, importBody(rosterCSV, false), 200)
	prior := `{"number":"0001","password":"PriorDemo1"}`
	requestV2(t, r, "/login", "", prior, 401)
	requestV2(t, r, "/register", "", signup, 400)
	requestV2(t, r, "/register", "", strings.TrimSuffix(signup, "}")+`,"previousPassword":"PriorDemo1"}`, 201)
	if requestV2(t, r, "/login", "", initialLogin, 200)["mustChangePassword"] != false {
		t.Fatal("旧生已在重核时设置新密码")
	}
	var ok bool
	if err := db.Raw("SELECT EXISTS (SELECT FROM roster r JOIN applications p ON r.account_id=p.student_id WHERE p.student_id=1 AND p.status='pending')").Scan(&ok).Error; err != nil || !ok {
		t.Fatal("绑定未保留旧账号及审核历史")
	}
	var nickname string
	if err := db.Raw("SELECT nickname FROM profiles WHERE account_id=1").Scan(&nickname).Error; err != nil || nickname != "自选昵称" {
		t.Fatal("重新核验不能覆盖原有昵称")
	}
}

func TestLoginLimit(t *testing.T) {
	_, r, _ := campusFixture(t)
	for range 15 {
		requestV2(t, r, "/login", "", initialLogin, 401)
	}
	requestV2(t, r, "/login", "", initialLogin, 429)
}

func campusFixture(t *testing.T) (*gorm.DB, http.Handler, string) {
	t.Helper()
	db := emptyDB(t)
	if err := migration.Run(db, Schema); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, "INSERT INTO schools VALUES ('second')")
	s, err := NewCampusService(db, "demo", strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateAdmin(t.Context(), Credentials{"demo", "reviewer", "DemoTest123"}); err != nil {
		t.Fatal(err)
	}
	r := Router(s)
	token := requestV2(t, r, "/admin/login", "", `{"number":"reviewer","password":"DemoTest123"}`, 200)["token"].(string)
	return db, r, token
}

func requestV2(t *testing.T, r http.Handler, path, token, body string, status int) map[string]any {
	t.Helper()
	method := "POST"
	if body == "" {
		method = "GET"
	}
	return requestMethod(t, r, method, path, token, body, status)
}
func requestMethod(t *testing.T, r http.Handler, method, path, token, body string, status int) map[string]any {
	t.Helper()
	req := httptest.NewRequest(method, "/api/v2"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != status || strings.Contains(w.Body.String(), "0000002000") {
		t.Fatalf("%s 状态 %d，预期 %d 或存在证件泄露", path, w.Code, status)
	}
	var result map[string]any
	if status != 204 {
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
	}
	return result
}

func importBody(csv string, preview bool) string {
	b, _ := json.Marshal(map[string]any{"csv": csv, "preview": preview})
	return string(b)
}

func TestImportRoster(t *testing.T) {
	db, r, token := campusFixture(t)
	path := "/admin/roster/imports"
	requestV2(t, r, path, token, importBody(rosterCSV, false), 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'roster.import')")
	for _, csv := range []string{rosterCSV + "2026,0001,甲,女,00000020000101002X,13800000002,院系,二班", rosterCSV + "2026,0002,甲,女,,13800000002,院系,二班", rosterCSV + "2026,0002,甲,女,00000020000101001X,13800000002,院系,二班"} {
		if requestV2(t, r, path, token, importBody(csv, false), 400)["line"] != float64(3) {
			t.Fatal("缺少行号")
		}
	}
	requestV2(t, r, path, token, importBody(rosterCSV, true), 200)
	var count int64
	if err := db.Table("roster").Count(&count).Error; err != nil || count != 0 {
		t.Fatal("预检写入或失败未回滚")
	}
	a := requestV2(t, r, path, token, importBody(rosterCSV, false), 200)
	b := requestV2(t, r, path, token, importBody(rosterCSV, false), 200)
	if a["batchId"] == nil || a["batchId"] != b["batchId"] || a["count"] != float64(1) {
		t.Fatal("重复导入")
	}
	if _, err := NewCampusService(db, "demo", strings.Repeat("z", 32)); err == nil {
		t.Fatal("错误密钥仍能启动")
	}
	requestV2(t, r, path, token, importBody(strings.Replace(rosterCSV, "演示甲", "演示乙", 1), false), 409)
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash) VALUES ('second','admin','other','dummy')")
	mustExec(t, db, "INSERT INTO sessions VALUES (?,2,now()+interval '1 hour')", digest("second"))
	mustExec(t, db, "INSERT INTO account_grants VALUES ('second',2,'roster.import')")
	requestV2(t, r, path, "second", importBody(rosterCSV, false), 403)
}

func TestGradeRoster(t *testing.T) {
	db, r, token := campusFixture(t)
	path := "/admin/roster/imports"
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'roster.import')")
	var csv strings.Builder
	csv.WriteString(rosterColumns + "\n")
	for i := 1; i <= 10000; i++ {
		fmt.Fprintf(&csv, "2026,%020d,年级测试学生,男,0000002007%08d,13800000001,计算机学院,软件一班\n", i, i)
	}
	grade := csv.String()
	checkCount := func(table string, want int64) {
		t.Helper()
		var count int64
		if err := db.Table(table).Count(&count).Error; err != nil || count != want {
			t.Fatalf("%s 行数 %d，预期 %d，错误 %v", table, count, want, err)
		}
	}
	if requestV2(t, r, path, token, importBody(grade, true), 200)["count"] != float64(10000) {
		t.Fatal("预检人数错误")
	}
	over := requestV2(t, r, path, token, importBody(grade+"2026,extra,超额,男,000000200700010001,13800000001,计算机学院,软件一班", false), 400)
	if over["code"] != "too_many_rows" || over["line"] != float64(10003) {
		t.Fatal("超限未返回首个超额学生的原行号")
	}
	oversized := importBody(grade, false) + strings.Repeat(" ", 5<<20)
	if requestV2(t, r, path, token, oversized, 400)["code"] != "invalid_input" {
		t.Fatal("超出 5 MB 的请求须在处理名册前拒绝")
	}
	checkCount("roster", 0)
	checkCount("import_batches", 0)
	first := requestV2(t, r, path, token, importBody(grade, false), 200)
	retry := requestV2(t, r, path, token, importBody(grade, false), 200)
	if first["batchId"] == nil || retry["batchId"] != first["batchId"] || first["count"] != float64(10000) {
		t.Fatal("整批确认或重试结果错误")
	}
	changed := strings.Replace(grade, "年级测试学生", "更名测试学生", 1)
	conflicts := requestV2(t, r, path, token, importBody(changed, false), 409)["issues"].([]any)
	if len(conflicts) != 10000 || conflicts[9999].(map[string]any)["line"] != float64(10002) {
		t.Fatal("存量冲突应逐行报告，保留原行号")
	}
	checkCount("roster", 10000)
	checkCount("import_batches", 1)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'account.restrict')")
	page := "/admin/restrictions?status=pending&q=2026&batch=" + first["batchId"].(string)
	rows := requestV2(t, r, page, token, "", 200)["items"].([]any)
	if len(rows) != 50 {
		t.Fatal("待核验第一页数量不符")
	}
	last := rows[49].(map[string]any)
	next := requestV2(t, r, page+"&before="+last["cursor"].(string), token, "", 200)["items"].([]any)
	if len(next) != 50 || next[0].(map[string]any)["rosterId"] == last["rosterId"] {
		t.Fatal("待核验翻页错误")
	}
	if len(requestV2(t, r, "/admin/restrictions?batch=10000", token, "", 200)["items"].([]any)) != 0 {
		t.Fatal("其他批次混入列表")
	}
}

func TestRegisterOnce(t *testing.T) {
	db, r, token := campusFixture(t)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'roster.import')")
	requestV2(t, r, "/admin/roster/imports", token, importBody(rosterCSV, false), 200)
	for old, bad := range map[string]string{"演示甲": "演示乙", "0001": "0002", "01X": "02X"} {
		if requestV2(t, r, "/register", "", strings.Replace(signup, old, bad, 1), 400)["code"] != "identity_mismatch" {
			t.Fatal("匹配错误不统一")
		}
	}
	ch := make(chan int, 10)
	for range 10 {
		go func() {
			req := httptest.NewRequest("POST", "/api/v2/register", strings.NewReader(signup))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			ch <- w.Code
		}()
	}
	n := 0
	for range 10 {
		switch code := <-ch; code {
		case 201:
			n++
		case 400:
		default:
			t.Error(code)
		}
	}
	if n != 1 {
		t.Fatal(n)
	}
}

func TestFirstLogin(t *testing.T) {
	db, r, token := campusFixture(t)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'roster.import')")
	requestV2(t, r, "/admin/roster/imports", token, importBody(rosterCSV, false), 200)
	requestV2(t, r, "/register", "", signup, 201)
	login := requestV2(t, r, "/login", "", initialLogin, 200)
	if login["mustChangePassword"] != false {
		t.Fatal("核验后不应强制重复改密")
	}
	t1 := login["token"].(string)
	t2 := requestV2(t, r, "/login", "", initialLogin, 200)["token"].(string)
	requestV2(t, r, "/me", t1, "", 200)
	requestV2(t, r, "/wallet", t1, "", 200)
	for _, p := range []string{"abcdefgh1", "ABCDEFGH1", "abcdefghA", "InitialTest1"} {
		requestV2(t, r, "/password/change", t1, fmt.Sprintf(`{"currentPassword":"InitialTest1","newPassword":%q}`, p), 400)
	}
	requestV2(t, r, "/password/change", t1, `{"currentPassword":"InitialTest1","newPassword":"NewDemo123"}`, 204)
	for _, tok := range []string{t1, t2} {
		requestV2(t, r, "/me", tok, "", 401)
	}
	requestV2(t, r, "/login", "", initialLogin, 401)
	user := requestV2(t, r, "/login", "", `{"number":"0001","password":"NewDemo123"}`, 200)["token"].(string)
	requestV2(t, r, "/admin/roster/imports", user, importBody(rosterCSV, false), 403)
	requestV2(t, r, "/me", user, "", 200)
	requestV2(t, r, "/logout", user, "{}", 204)
	requestV2(t, r, "/me", user, "", 401)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/register", nil))
	if w.Code != 404 {
		t.Fatal("旧注册仍开放")
	}
}
