package identity

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestStudentRecords(t *testing.T) {
	db, r, admin := campusFixture(t)
	mustExec(t, db, "INSERT INTO account_grants VALUES('demo',1,'roster.import')")
	requestV2(t, r, "/admin/roster/imports", admin, importBody(rosterCSV, false), 200)
	const list = "/admin/restrictions"
	requestV2(t, r, list, admin, "", 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES('demo',1,'account.restrict'),('demo',1,'logs.read')")
	items := func(path string) []any { return requestV2(t, r, list+path, admin, "", 200)["items"].([]any) }
	rows := items("?status=pending")
	if len(rows) != 1 || strings.Contains(fmt.Sprint(rows), "1380000") || strings.Contains(fmt.Sprint(rows), "0001") {
		t.Fatal("未注册名册缺失或泄漏完整学号、电话")
	}
	row := rows[0].(map[string]any)
	if row["name"] != "演示甲" || row["className"] != "软件一班" || row["verified"] != false {
		t.Fatal("导入资料未显示")
	}
	rid := row["rosterId"].(string)
	path := "admin/roster/" + rid
	detail := func() map[string]any { return requestV2(t, r, "/"+path, admin, "", 200) }
	old := detail()
	if old["number"] != "0001" || old["phone"] != "13800000001" || old["idNumber"] != nil {
		t.Fatal("详情错误")
	}
	update := func(token, key string, version any, name, number, document, phone string, want int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"version": version, "name": name, "number": number, "idNumber": document, "phone": phone,
			"enrollmentYear": "2025", "gender": "女", "department": "信息学院", "className": "网络二班", "reason": "校方更新资料"})
		resp := businessPost(r, token, path, key, string(b))
		var result map[string]any
		if resp.Code != want || json.Unmarshal(resp.Body.Bytes(), &result) != nil || strings.Contains(resp.Body.String(), "138000") || strings.Contains(resp.Body.String(), "000000200") {
			t.Fatalf("修改 %s 返回 %d，预期 %d 或存在敏感字段", key, resp.Code, want)
		}
		return result
	}
	requestV2(t, r, "/register", "", signup, 201)
	first := requestV2(t, r, "/login", "", initialLogin, 200)["token"].(string)
	requestV2(t, r, "/password/change", first, `{"currentPassword":"InitialTest1","newPassword":"FreshDemo1"}`, 204)
	student := requestV2(t, r, "/login", "", `{"number":"0001","password":"FreshDemo1"}`, 200)["token"].(string)
	requestV2(t, r, "/"+path, student, "", 403)
	requestV2(t, r, "/"+path+"/document", student, `{"version":2}`, 403)
	current := detail()
	originalID := items("")[0].(map[string]any)["id"]
	if len(items("")) != 1 || len(items("?status=pending")) != 0 {
		t.Fatal("核验后重复显示")
	}
	update(admin, "stale", old["version"], "演示甲", "0001", "", "13800000002", 409)
	update(admin, "bad", current["version"], "演示甲", "0001", "", "bad", 400)
	update(admin, "normal", current["version"], "演示甲", "0001", "", "13800000002", 200)
	update(admin, "normal", current["version"], "演示甲", "0001", "", "13800000002", 200)
	update(admin, "normal", current["version"], "演示甲", "0001", "", "13800000003", 409)
	requestV2(t, r, "/me", student, "", 200)
	record := detail()
	if record["className"] != "网络二班" || record["phone"] != "13800000002" {
		t.Fatal("未保存日常资料")
	}
	mustExec(t, db, "DELETE FROM account_grants WHERE permission='roster.import'")
	requestV2(t, r, list+"?batch=1", admin, "", 403)
	requestV2(t, r, "/"+path, admin, "", 403)
	update(admin, "unauthorized", record["version"], "演示甲", "0001", "", "13800000002", 403)
	if strings.Contains(fmt.Sprint(items("")), "网络二班") {
		t.Fatal("撤权后暴露名册信息")
	}
	mustExec(t, db, "INSERT INTO account_grants VALUES('demo',1,'roster.import')")
	requestV2(t, r, "/admin/roster/imports", admin, importBody(rosterColumns+"2026,0002,演示乙,女,00000020000101002X,13800000009,信息学院,网络三班", false), 200)
	update(admin, "number", record["version"], "演示甲", "0002", "", "13800000002", 409)
	update(admin, "doc", record["version"], "演示甲", "0001", "00000020000101002X", "13800000002", 409)
	requestV2(t, r, "/me", student, "", 200)
	change := update(admin, "identity", record["version"], "新姓名", "0003", "00000020000101003X", "13800000004", 200)
	if change["reverify"] != true || len(items("?status=pending")) != 2 {
		t.Fatal("已核验身份变更后应转待核验")
	}
	requestV2(t, r, "/me", student, "", 401)
	requestV2(t, r, "/login", "", `{"number":"0003","password":"FreshDemo1"}`, 401)
	requestV2(t, r, "/register", "", signup, 400)
	requestV2(t, r, "/register", "", `{"name":"新姓名","number":"0003","idNumber":"00000020000101003X","newPassword":"InitialTest1"}`, 400)
	requestV2(t, r, "/register", "", `{"name":"新姓名","number":"0003","idNumber":"00000020000101003X","previousPassword":"FreshDemo1","newPassword":"InitialTest1"}`, 201)
	if len(items("")) != 2 || len(items("?status=normal")) != 1 || items("?status=normal")[0].(map[string]any)["id"] != originalID {
		t.Fatal("重核后账号丢失或重复")
	}
	logs := requestV2(t, r, "/admin/logs", admin, "", 200)["items"].([]any)
	if strings.Count(fmt.Sprint(logs), "学生资料") != 2 || strings.Contains(fmt.Sprint(logs), "新姓名") {
		t.Fatal("修改审计错误")
	}
}

func TestStudentRecordScopeAndConcurrentEdits(t *testing.T) {
	db, r, token := campusFixture(t)
	mustExec(t, db, "INSERT INTO account_grants VALUES('demo',1,'roster.import'),('demo',1,'account.restrict')")
	requestV2(t, r, "/admin/roster/imports", token, importBody(rosterCSV, false), 200)
	page := requestV2(t, r, "/admin/restrictions", token, "", 200)
	id := page["items"].([]any)[0].(map[string]any)["rosterId"].(string)
	path := "admin/roster/" + id
	other, err := NewCampusService(db, "second", strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	if err = other.CreateSchoolAdmin(t.Context(), Credentials{"second", "principal", "ScopeDemo1"}); err != nil {
		t.Fatal(err)
	}
	otherRouter := Router(other)
	first := requestV2(t, otherRouter, "/admin/login", "", `{"number":"principal","password":"ScopeDemo1"}`, 200)["token"].(string)
	requestV2(t, otherRouter, "/password/change", first, `{"currentPassword":"ScopeDemo1","newPassword":"UpdatedDemo1"}`, 204)
	foreign := requestV2(t, otherRouter, "/admin/login", "", `{"number":"principal","password":"UpdatedDemo1"}`, 200)["token"].(string)
	requestV2(t, otherRouter, "/"+path, foreign, "", 404)
	requestV2(t, otherRouter, "/"+path+"/document", foreign, `{"version":1}`, 404)
	const edit = `{"version":1,"number":"0001","name":"演示甲","gender":"男","phone":"13800000001","enrollmentYear":"2026","department":"计算机学院","className":"软件二班","reason":"调整分班"}`
	if businessPost(otherRouter, foreign, path, "foreign", edit).Code != 404 {
		t.Fatal("跨校可修改学生资料")
	}
	if len(requestV2(t, otherRouter, "/admin/restrictions", foreign, "", 200)["items"].([]any)) != 0 {
		t.Fatal("跨校可查看学生资料")
	}
	// 不同操作同时从同一版本提交。只有一次成功，落后的请求须重新加载。
	codes := make(chan int, 2)
	for _, name := range []string{"one", "two"} {
		go func() {
			codes <- businessPost(r, token, path, name, strings.Replace(edit, "软件二班", name, 1)).Code
		}()
	}
	a, b := <-codes, <-codes
	if !(a == 200 && b == 409 || a == 409 && b == 200) {
		t.Fatalf("并发结果错误 %d %d", a, b)
	}
	var count int64
	if err := db.Table("student_record_events").Count(&count).Error; err != nil || count != 1 {
		t.Fatal("并发写入了多条事件")
	}
	var entry rosterEntry
	if err := db.Table("roster").Take(&entry).Error; err != nil || entry.Version != 2 || len(entry.PhoneCipher) == 0 || strings.Contains(string(entry.PhoneCipher), "13800000001") {
		t.Fatal("电话存储或版本错误")
	}
}

func TestStudentDocumentDisplay(t *testing.T) {
	db, r, token := campusFixture(t)
	mustExec(t, db, "INSERT INTO account_grants VALUES('demo',1,'roster.import'),('demo',1,'logs.read')")
	requestV2(t, r, "/admin/roster/imports", token, importBody(rosterCSV, false), 200)
	const path = "admin/roster/1"
	const action = path + "/document"
	const show = `{"version":1}`
	requestV2(t, r, "/"+action, token, show, 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES('demo',1,'account.restrict')")
	list := requestV2(t, r, "/admin/restrictions", token, "", 200)
	if strings.Contains(fmt.Sprint(list), "001X") {
		t.Fatal("列表泄漏证件号")
	}
	checkMask := func(want string) {
		t.Helper()
		out := requestV2(t, r, "/"+path, token, "", 200)
		if out["maskedIdNumber"] != want || out["idNumber"] != nil {
			t.Fatal("默认详情应只返回脱敏号码")
		}
	}
	checkMask("000000********001X")
	requestV2(t, r, "/"+action, "", show, 401)
	requestV2(t, r, "/"+action, token, `{}`, 400)
	requestV2(t, r, "/"+action, token, `{"version":1,"school":"second"}`, 400)
	reveal := func(version int, want string) {
		t.Helper()
		w := businessPost(r, token, action, "", fmt.Sprintf(`{"version":%d}`, version))
		var result map[string]string
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result) != 1 || result["idNumber"] != want {
			t.Fatalf("显式查看应只返回对应证件且禁止缓存，HTTP %d", w.Code)
		}
	}
	reveal(1, "00000020000101001X")
	mustExec(t, db, "DELETE FROM account_grants WHERE permission='roster.import'")
	requestV2(t, r, "/"+action, token, show, 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES('demo',1,'roster.import')")
	edit := func(version int, doc string) {
		t.Helper()
		body := fmt.Sprintf(`{"version":%d,"reason":"更正资料","enrollmentYear":"2026","number":"0001","name":"演示甲","gender":"男","idNumber":"%s","phone":"13800000009","department":"计算机学院","className":"软件一班"}`, version, doc)
		w := businessPost(r, token, path, fmt.Sprint("edit", version), body)
		if w.Code != 200 || strings.Contains(w.Body.String(), "0000002000") {
			t.Fatal("更新失败或回执泄漏证件号")
		}
	}
	edit(1, "")
	requestV2(t, r, "/"+action, token, show, 409)
	reveal(2, "00000020000101001X")
	edit(2, "00000020000101005x")
	checkMask("000000********005X")
	reveal(3, "00000020000101005X")
	logs := fmt.Sprint(requestV2(t, r, "/admin/logs", token, "", 200))
	if strings.Count(logs, "查看身份证号") != 3 || strings.Contains(logs, "005X") {
		t.Fatal("查看事件未正确审计")
	}
	var encrypted []byte
	if err := db.Table("roster").Select("document_cipher").Row().Scan(&encrypted); err != nil || len(encrypted) <= 18 || strings.Contains(string(encrypted), "0000002000") {
		t.Fatal("证件号未加密")
	}
	// 审计不可用时不能返回明文，损坏的密文也应拒绝展示。
	mustExec(t, db, "ALTER TABLE student_document_views RENAME TO unavailable_views")
	requestV2(t, r, "/"+action, token, `{"version":3}`, 500)
	mustExec(t, db, "ALTER TABLE unavailable_views RENAME TO student_document_views")
	mustExec(t, db, "UPDATE roster SET document_cipher=phone_cipher")
	requestV2(t, r, "/"+action, token, `{"version":3}`, 500)
	mustExec(t, db, "UPDATE roster SET document_cipher=NULL")
	checkMask("")
	requestV2(t, r, "/"+action, token, `{"version":3}`, 404)
}

func TestRosterFieldValidation(t *testing.T) {
	db, r, admin := campusFixture(t)
	mustExec(t, db, "INSERT INTO account_grants VALUES('demo',1,'roster.import')")
	for _, c := range [][3]string{{"2026", "20xx", "invalid_year"}, {"男", "其他", "invalid_gender"}, {"13800000001", "123", "invalid_phone"}, {"计算机学院", "", "invalid_department"}, {"软件一班", "", "invalid_class"}} {
		bad := strings.Replace(rosterCSV, c[0], c[1], 1)
		out := requestV2(t, r, "/admin/roster/imports", admin, importBody(bad, false), 400)
		if out["code"] != c[2] || out["line"] != float64(2) {
			t.Fatal("未正确报告字段", c[2])
		}
	}
	requestV2(t, r, "/admin/roster/imports", admin, importBody("姓名,学号,身份证号\n演示甲,0001,00000020000101001X", false), 400)
}
