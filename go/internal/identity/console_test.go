package identity

import (
	"fmt"
	"strings"
	"testing"
)

func TestRosterIssueReport(t *testing.T) {
	db, r, token := campusFixture(t)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'roster.import')")
	path := "/admin/roster/imports"
	for _, preview := range []bool{true, false} {
		result := requestV2(t, r, path, token, importBody(rosterCSV+"2026,0002,测试,女,,13800000002,计算机学院,软件一班\n2026,0001,重复,男,00000020000101002X,13800000002,计算机学院,软件一班\n", preview), 400)
		issues, ok := result["issues"].([]any)
		if !ok || len(issues) != 2 || result["line"] != float64(3) || issues[1].(map[string]any)["line"] != float64(4) {
			t.Fatal("未汇总错误行")
		}
		var count int64
		if err := db.Table("roster").Count(&count).Error; err != nil || count != 0 {
			t.Fatal("不合格文件写入了名册")
		}
	}
	requestV2(t, r, path, token, importBody(rosterCSV, false), 200)
	result := requestV2(t, r, path, token, importBody(rosterCSV+"2026,0002,重复,女,00000020000101002X,13800000002,计算机学院,软件一班", true), 409)
	if result["code"] != "roster_conflict" {
		t.Fatal("未报告已有记录冲突")
	}
}

func TestAdminConsole(t *testing.T) {
	f := newDelivery(t)
	get := func(path string, want int) map[string]any {
		return requestV2(t, f.router, "/admin/"+path, f.admin, "", want)
	}
	for _, path := range []string{"dashboard", "orders", "publish", "logs"} {
		requestV2(t, f.router, "/admin/"+path, "buyer", "", 403)
		get(path, 403)
	}
	mustExec(t, f.db, "INSERT INTO account_grants VALUES ('demo',1,'statistics.read')")
	get("dashboard", 200)
	get("orders", 403)
	get("logs", 403)
	service, err := NewCampusService(f.db, "demo", strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"grant-orders", "grant-logs", "grant-orders"} {
		if err := service.GrantConsole(t.Context(), "demo", "reviewer", command); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(t, f.db, "INSERT INTO account_grants VALUES ('demo',1,'catalog.manage'),('demo',1,'account.restrict'),('demo',1,'roster.import')")
	requestV2(t, f.router, "/admin/orders/"+f.sale, "", "", 401)
	f.post("buyer", "admin/publish", "student-write", `{}`, 403)
	f.post(f.admin, "admin/publish", "invalid-school", `{"school":"second"}`, 400)
	get("dashboard?date=bad", 400)
	get("orders?kind=something", 400)
	get("orders?school=second", 400)
	get("orders?sort=oops", 400)
	get("dashboard?date=2020-01-01&date=2020-01-02", 400)
	out := get("dashboard", 200)
	if out["created"] != float64(2) || len(out["trend"].([]any)) != 7 {
		t.Fatal(out)
	}
	list := get("orders?kind=sale", 200)["items"].([]any)
	if len(list) != 1 || strings.Contains(fmt.Sprint(list), "蓝色雨伞") {
		t.Fatal(list)
	}
	row := get("orders/"+f.sale, 200)
	if row["linkedId"] != f.child || row["grossFen"] != float64(3475) {
		t.Fatal(row)
	}
	get("orders/999999", 404)
	get("orders/0", 400)
	if len(get("orders?kind=delivery&state=open", 200)["items"].([]any)) != 1 {
		t.Fatal("关联配送筛选错误")
	}
	if len(get("orders?before="+f.sale, 200)["items"].([]any)) != 0 {
		t.Fatal("游标过滤错误")
	}
	get("roster/imports", 200)
	get("restrictions?status=unknown", 400)
	summary := get("restrictions?status=restricted", 200)
	if summary["counts"] == nil || len(summary["items"].([]any)) != 0 {
		t.Fatal("账号筛选失败")
	}
	if _, exists := summary["counts"].(map[string]any)["roster"]; !exists {
		t.Fatal("未返回已授权名册统计")
	}
	mustExec(t, f.db, "DELETE FROM account_grants WHERE permission='roster.import'")
	if _, exists := get("restrictions", 200)["counts"].(map[string]any)["roster"]; exists {
		t.Fatal("未授权名册统计外泄")
	}
	get("publish", 200)
	const body = `{"kind":"errand","version":0,"hint":"请保护隐私","labels":{"title":"填写标题"},"reason":"调整提示"}`
	f.post(f.admin, "admin/publish", "oversize", strings.Replace(strings.Replace(body, "title", "buy", 1), "填写标题", "超出分类字数限制", 1), 400)
	f.post(f.admin, "admin/publish", "test-pub", body, 200)
	f.post(f.admin, "admin/publish", "test-pub", body, 200)
	f.post(f.admin, "admin/publish", "test-pub", strings.Replace(body, "填写标题", "调整名称", 1), 409)
	f.post(f.admin, "admin/publish", "test-pub2", body, 409)
	f.post(f.admin, "admin/publish", "test-pub3", strings.Replace(body, "title", "priceRule", 1), 400)
	published := requestV2(t, f.router, "/publish", "buyer", "", 200)
	if !strings.Contains(fmt.Sprint(published), "填写标题") || strings.Contains(fmt.Sprint(published), "调整提示") {
		t.Fatal(published)
	}
	mustExec(t, f.db, "INSERT INTO accounts(school,role,number,password_hash) VALUES ('second','admin','schooltwo','dummy')")
	mustExec(t, f.db, `INSERT INTO publish_versions(school,kind,version,hint,labels,reason,actor_id)
       SELECT school,'talk',1,'异校内容','{"body":"异校提示"}','异校理由',id FROM accounts WHERE school='second'`)
	if strings.Contains(fmt.Sprint(get("publish", 200)), "异校") || strings.Contains(fmt.Sprint(get("logs", 200)), "talk") {
		t.Fatal("跨校可见")
	}
	if len(get("logs", 200)["items"].([]any)) == 0 {
		t.Fatal("发布记录缺失")
	}
	mustExec(t, f.db, "DELETE FROM account_grants WHERE permission='orders.read'")
	get("orders/"+f.sale, 403)
}
