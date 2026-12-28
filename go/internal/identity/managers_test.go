package identity

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestUniqueSchoolAdmin(t *testing.T) {
	db, _, _ := campusFixture(t)
	s := NewService(db)
	results := make(chan error, 2)
	for _, number := range []string{"first", "other"} {
		go func() { results <- s.CreateSchoolAdmin(t.Context(), Credentials{"demo", number, "TempDemo123"}) }()
	}
	a, b := <-results, <-results
	if !(a == nil && b == errDuplicate || b == nil && a == errDuplicate) {
		t.Fatal("并发初始化只能成功一次")
	}
	var count int64
	if err := db.Table("manager_events").Where("school='demo' AND action='bootstrap'").Count(&count).Error; err != nil || count != 1 {
		t.Fatal("初始化记录未和账号一并保存")
	}
}

func TestManagerLifecycle(t *testing.T) {
	db, r, token := campusFixture(t)
	const path = "/admin/managers"
	requestV2(t, r, path, token, "", 403)
	mustExec(t, db, "UPDATE accounts SET school_admin=true WHERE id=1")
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,school_admin) VALUES ('second','admin','other','dummy',true),('demo','student','student','dummy',false)")
	mustExec(t, db, "INSERT INTO sessions VALUES (?,3,now()+interval '1 hour')", digest("student"))
	requestV2(t, r, path, "student", "", 403)
	if db.Exec("UPDATE accounts SET school_admin=true WHERE id=3").Error == nil {
		t.Fatal("学生不能成为校级管理员")
	}
	const login = "/admin/login"
	owner := requestV2(t, r, login, "", `{"number":"reviewer","password":"DemoTest123"}`, 200)
	for _, flag := range []string{"schoolAdmin", "canManageAdmins", "canReadOrders", "canReadLogs", "canImport", "canPromote", "canReadStatistics", "canRestrict", "canAudit", "canModerate", "canManageCatalog", "canResolve"} {
		if owner[flag] != true {
			t.Fatalf("校级管理员缺少 %s", flag)
		}
	}
	act := func(who, key, body string, want int) map[string]any {
		t.Helper()
		rec := businessPost(r, who, "admin/managers", key, body)
		var out map[string]any
		if rec.Code != want || json.Unmarshal(rec.Body.Bytes(), &out) != nil || strings.Contains(rec.Body.String(), "TempDemo") {
			t.Fatalf("管理员操作 %s 返回 %d，预期 %d 或返回了敏感字段", key, rec.Code, want)
		}
		return out
	}
	create := `{"action":"create","number":"staff","password":"TempDemo12","permissions":["orders.read"],"reason":"订单岗"}`
	act(token, "bad", strings.Replace(create, "orders.read", "admin.manage", 1), 400)
	act(token, "weak", strings.Replace(create, "TempDemo12", "weakpass", 1), 400)
	act(token, "forged", strings.Replace(create, "{", `{"schoolAdmin":true,`, 1), 400)
	act(token, "role", strings.Replace(create, "{", `{"school":"second",`, 1), 400)
	act(token, "", create, 400)
	result := act(token, "create", create, 200)
	id := result["id"].(string)
	if result["version"] != float64(1) || act(token, "create", create, 200)["id"] != id {
		t.Fatal("重复创建")
	}
	act(token, "create", strings.Replace(create, "TempDemo12", "TempDemo13", 1), 409)
	act(token, "duplicate", create, 409)
	if db.Exec("UPDATE accounts SET school_admin=true WHERE id=?", id).Error == nil {
		t.Fatal("同校出现两个校级管理员")
	}
	list := requestV2(t, r, path, token, "", 200)["items"].([]any)
	if len(list) != 2 || strings.Contains(fmt.Sprint(list), "password") || strings.Contains(fmt.Sprint(list), "other") {
		t.Fatal("管理员列表越界")
	}
	staffLogin := func(password string, want int) map[string]any {
		return requestV2(t, r, login, "", fmt.Sprintf(`{"number":"staff","password":%q}`, password), want)
	}
	first := staffLogin("TempDemo12", 200)
	if first["mustChangePassword"] != true || first["canReadOrders"] != false {
		t.Fatal("初始密码未受限")
	}
	firstToken := first["token"].(string)
	requestV2(t, r, "/admin/orders", firstToken, "", 403)
	requestV2(t, r, "/password/change", firstToken, `{"currentPassword":"TempDemo12","newPassword":"NewDemo123"}`, 204)
	requestV2(t, r, "/admin/orders", firstToken, "", 401)
	staff := staffLogin("NewDemo123", 200)
	if staff["canManageAdmins"] != false || staff["canReadOrders"] != true || staff["canImport"] != false {
		t.Fatal("普通管理员权限范围错误")
	}
	staffToken := staff["token"].(string)
	requestV2(t, r, "/admin/orders", staffToken, "", 200)
	requestV2(t, r, "/admin/roster/imports", staffToken, "", 403)
	requestV2(t, r, path, staffToken, "", 403)
	act(staffToken, "bypass", create, 403)
	edit := func(id, action string, version int, extra string) string {
		return fmt.Sprintf(`{"id":%q,"version":%d,"action":%q,"reason":"岗位调整"%s}`, id, version, action, extra)
	}
	act(token, "self", edit("1", "disable", 1, ""), 403)
	act(token, "foreign", edit("2", "disable", 1, ""), 404)
	act(token, "student", edit("3", "disable", 1, ""), 404)
	act(token, "perm", edit(id, "permissions", 1, `,"permissions":["roster.import"]`), 200)
	requestV2(t, r, "/admin/orders", staffToken, "", 401)
	staffToken = staffLogin("NewDemo123", 200)["token"].(string)
	requestV2(t, r, "/admin/orders", staffToken, "", 403)
	requestV2(t, r, "/admin/roster/imports", staffToken, "", 200)
	act(token, "stale", edit(id, "disable", 1, ""), 409)
	// 故意使审计写入失败，停用、会话失效及幂等记录也必须一起回滚。
	mustExec(t, db, "ALTER TABLE manager_events ADD CONSTRAINT test_audit_failure CHECK (action<>'disable')")
	act(token, "off", edit(id, "disable", 2, ""), 500)
	requestV2(t, r, "/admin/roster/imports", staffToken, "", 200)
	mustExec(t, db, "ALTER TABLE manager_events DROP CONSTRAINT test_audit_failure")
	act(token, "off", edit(id, "disable", 2, ""), 200)
	requestV2(t, r, "/admin/roster/imports", staffToken, "", 401)
	staffLogin("NewDemo123", 401)
	act(token, "on", edit(id, "enable", 3, ""), 200)
	staffToken = staffLogin("NewDemo123", 200)["token"].(string)
	act(token, "reset", edit(id, "reset", 4, `,"password":"TempDemo45"`), 200)
	requestV2(t, r, "/admin/roster/imports", staffToken, "", 401)
	staffLogin("NewDemo123", 401)
	if staffLogin("TempDemo45", 200)["mustChangePassword"] != true {
		t.Fatal("重置密码后应强制改密")
	}
	logs := requestV2(t, r, "/admin/logs", token, "", 200)["items"].([]any)
	if len(logs) != 5 || strings.Contains(fmt.Sprint(logs), "TempDemo") {
		t.Fatal("管理员操作记录缺失、重复或泄密")
	}
}
