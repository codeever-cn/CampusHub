package identity

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func removeBody(kind, id string, v int) string {
	return fmt.Sprintf(`{"kind":%q,"targetId":%q,"action":"delete","version":%d,"reason":"清理虚构记录"}`, kind, id, v)
}
func undoBody(kind, id string, receipt map[string]any) string {
	return fmt.Sprintf(`{"kind":%q,"targetId":%q,"action":"restore","removalId":"%s","reason":"测试恢复"}`, kind, id, receipt["removalId"])
}

func TestRecycleBatch(t *testing.T) {
	db, r, admin := campusFixture(t)
	body := removeBody("batch", "1", 0)
	post := func(key, in string, want int) map[string]any {
		return lifecyclePost(t, r, admin, "recycle", key, in, want)
	}
	post("deny", body, 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'roster.import')")
	csv := rosterCSV + "2026,0002,演示乙,女,00000020000101002X,13800000002,计算机学院,软件二班\n2026,0003,演示丙,女,00000020000101003X,13800000003,计算机学院,软件三班\n"
	requestV2(t, r, "/admin/roster/imports", admin, importBody(csv, false), 200)
	requestV2(t, r, "/register", "", signup, 201)
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash) VALUES ('demo','student','0003','prior')")
	post("bad", strings.Replace(body, "清理虚构记录", " ", 1), 400)
	post("scope", strings.Replace(body, "{", `{"school":"second",`, 1), 400)
	post("other", removeBody("order", "1", 0), 403)
	post("log", removeBody("log", "1", 0), 400)
	mustExec(t, db, "INSERT INTO accounts(school,number,role,password_hash) VALUES ('second','other','admin','dummy')")
	mustExec(t, db, "INSERT INTO import_batches(school,operator_id,fingerprint,key_check,row_count) SELECT school,id,'fixture','test',1 FROM accounts WHERE school='second'")
	post("other-school", removeBody("batch", "2", 0), 404)
	post("missing", removeBody("batch", "777", 0), 404)
	out := post("once", body, 200)
	if out["affected"] != float64(1) || post("once", body, 200)["removalId"] != out["removalId"] {
		t.Fatal(out)
	}
	post("once", removeBody("batch", "2", 0), 409)
	post("again", body, 409)
	requestV2(t, r, "/admin/roster/imports", admin, importBody(csv, false), 409)
	requestV2(t, r, "/login", "", initialLogin, 200)
	second := strings.NewReplacer("0001\"", "0002\"", "演示甲", "演示乙", "01X", "02X").Replace(signup)
	requestV2(t, r, "/register", "", second, 400)
	count := func(path string, want int) {
		if len(requestV2(t, r, "/admin/"+path, admin, "", 200)["items"].([]any)) != want {
			t.Fatal(path)
		}
	}
	count("roster/imports", 0)
	count("recycle?kind=batch", 1)
	row := requestV2(t, r, "/admin/recycle?kind=batch", admin, "", 200)["items"].([]any)[0].(map[string]any)
	if row["removalId"] != out["removalId"] || row["affected"] != float64(1) {
		t.Fatalf("回收站缺少恢复编号或人数: %v", row)
	}
	requestV2(t, r, "/admin/recycle?kind=order", admin, "", 403)
	post("undo", undoBody("batch", "1", row), 200)
	count("roster/imports", 1)
	count("recycle?kind=batch", 0)
	requestV2(t, r, "/register", "", second, 201)
	if post("next", body, 200)["affected"] != float64(0) {
		t.Fatal("已绑定或待重核学生不得删除")
	}
	post("stale", undoBody("batch", "1", out), 409)
}

func TestRecycleOrderAndAudit(t *testing.T) {
	f := newDelivery(t)
	mustExec(t, f.db, "UPDATE accounts SET school_admin=true WHERE id=1")
	post := func(key, in string, want int) map[string]any {
		return lifecyclePost(t, f.router, f.admin, "recycle", key, in, want)
	}
	body := removeBody("order", f.sale, 0)
	f.post("buyer", "admin/recycle", "student", body, 403)
	post("active", body, 409)
	mustExec(t, f.db, "INSERT INTO reconciliation_cases(school,order_id) VALUES('demo',?)", f.sale)
	finding := removeBody("finding", f.sale, 0)
	post("open-finding", finding, 409)
	f.act("runner", f.child, "accept", 1, 200)
	f.act("runner", f.child, "pickup", 2, 200)
	f.act("runner", f.child, "submit", 3, 200)
	f.act("buyer", f.sale, "confirm", 4, 200)
	mustExec(t, f.db, "ALTER TABLE admin_removals ADD CONSTRAINT admin_removals_kind_check_block CHECK(kind<>'order')")
	post("rollback", body, 500)
	mustExec(t, f.db, "ALTER TABLE admin_removals DROP CONSTRAINT admin_removals_kind_check_block")
	ch := make(chan int, 6)
	for range 6 {
		go func() { ch <- businessPost(f.router, f.admin, "admin/recycle", "parallel", body).Code }()
	}
	for range 6 {
		if <-ch != 200 {
			t.Fatal("并发重放失败")
		}
	}
	out := post("parallel", body, 200)
	if len(f.rows(f.admin, "/admin/orders")) != 1 || len(f.rows("buyer", "/orders")) != 2 || len(f.rows(f.admin, "/admin/recycle?kind=order")) != 1 {
		t.Fatal("管理端删除不能影响学生记录")
	}
	requestV2(t, f.router, "/admin/orders/"+f.sale, f.admin, "", 404)
	if linked := requestV2(t, f.router, "/admin/orders/"+f.child, f.admin, "", 200)["linkedId"]; linked != nil {
		t.Error("关联入口仍指向已回收订单")
	}
	post("pending-finding", finding, 409)
	post("restore", undoBody("order", f.sale, out), 200)
	if len(f.rows(f.admin, "/admin/orders")) != 2 {
		t.Fatal("恢复失败")
	}
	f.check("buyer", 525, 0, 0)
	path := "/admin/reconciliations?orderId=" + f.sale
	report := func() map[string]any { return requestV2(t, f.router, path, f.admin, "", 200) }
	v := report()["version"]
	note := f.post(f.admin, "admin/reconciliations", "audit", fmt.Sprintf(`{"orderId":"%s","version":%.0f,"conclusion":"已核对"}`, f.sale, v), 201)
	id := note["id"].(string)
	const diffs = "/admin/reconciliations"
	if f.rows(f.admin, diffs)[0].(map[string]any)["canDelete"] != true {
		t.Error("已结束且有结论的差异应允许删除")
	}
	d := post("archive-finding", finding, 200)
	if len(f.rows(f.admin, diffs)) != 0 {
		t.Fatal("已删除差异仍在列表")
	}
	post("restore-finding", undoBody("finding", f.sale, d), 200)
	if len(f.rows(f.admin, diffs)) != 1 {
		t.Fatal("差异未恢复")
	}
	a := post("audit-delete", removeBody("audit", id, 0), 200)
	if len(report()["notes"].([]any)) != 0 {
		t.Fatal("核查记录仍在")
	}
	post("audit-undo", undoBody("audit", id, a), 200)
	if len(report()["notes"].([]any)) != 1 || report()["consistent"] != true {
		t.Fatal("结论或账目异常")
	}
	logs := fmt.Sprint(f.rows(f.admin, "/admin/logs"))
	if !strings.Contains(logs, "删除") || !strings.Contains(logs, "恢复") {
		t.Fatal("删除或恢复没有留痕")
	}
}

func TestRecyclePromotionAndPublish(t *testing.T) {
	f := promotionFixture(t)
	rule := f.rule("errand", 500)
	f.claim(rule)
	in := removeBody("campaign", rule, 1)
	f.post(f.admin, "admin/recycle", "wrong-v", removeBody("campaign", rule, 10), 409)
	out := f.post(f.admin, "admin/recycle", "hide", in, 200)
	if len(f.rows(f.admin, "/admin/banners")) != 0 || len(f.rows("buyer", "/banners?campus=east")) != 0 {
		t.Fatal("投放仍可见")
	}
	quote := f.post("buyer", "quotes", "", `{"kind":"errand","pickup":"east-library","amountFen":500}`, 200)
	if quote["discountFen"] != float64(499) {
		t.Fatal("已领券失效")
	}
	f.post(f.admin, "admin/recycle", "undo", undoBody("campaign", rule, out), 200)
	if len(f.rows(f.admin, "/admin/banners")) != 1 || len(f.rows("buyer", "/banners?campus=east")) != 0 {
		t.Fatal("恢复不应自动上架")
	}
	const reset = `{"kind":"talk","version":1,"reason":"清理配置"}`
	f.post(f.admin, "admin/publish/reset", "deny", reset, 403)
	mustExec(t, f.db, "INSERT INTO account_grants VALUES ('demo',1,'catalog.manage')")
	f.post(f.admin, "admin/publish", "custom", `{"kind":"talk","version":0,"hint":"演示","labels":{"body":"演示"},"reason":"设置配置"}`, 200)
	for range 2 {
		f.post(f.admin, "admin/publish/reset", "reset", reset, 200)
	}
	f.post(f.admin, "admin/publish/reset", "stale", reset, 409)
	if len(f.rows("buyer", "/publish")) != 0 || len(f.rows(f.admin, "/admin/publish")) != 2 {
		t.Fatal("默认配置或版本历史有误")
	}
}

func TestRecycleContentAndCases(t *testing.T) {
	f := newDelivery(t)
	mustExec(t, f.db, "INSERT INTO account_grants VALUES ('demo',1,'content.moderate'),('demo',1,'case.resolve')")
	post := func(key, in string, want int) map[string]any {
		return lifecyclePost(t, f.router, f.admin, "recycle", key, in, want)
	}
	post("reserved", removeBody("post", "1", 2), 409)
	talk := f.post("seller", "posts", "post-talk", `{"kind":"talk","body":"校园小记"}`, 201)["id"].(string)
	res := post("talk", removeBody("post", talk, 1), 200)
	if len(f.rows(f.admin, "/admin/posts?kind=talk")) != 0 || len(f.rows("buyer", "/posts?kind=talk")) != 0 {
		t.Fatal("已删除帖子仍在展示")
	}
	post("undo-talk", undoBody("post", talk, res), 200)
	if len(f.rows(f.admin, "/admin/posts?kind=talk")) != 1 || len(f.rows("buyer", "/posts?kind=talk")) != 0 {
		t.Fatal("恢复后不得自动公开")
	}
	mustExec(t, f.db, "INSERT INTO skill_tags(school,name) VALUES ('demo','人像摄影') ON CONFLICT DO NOTHING")
	start := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	data := fmt.Sprintf(`{"title":"校园写真","tag":"人像摄影","content":"拍摄精修","priceFen":1200,"building":"east-library","slots":[{"start":"%s","end":"%s"}]}`, start.Format(time.RFC3339), start.Add(time.Hour).Format(time.RFC3339))
	skill := f.post("seller", "skills", "my-card", data, 201)["id"].(string)
	card := post("card", removeBody("skill", skill, 1), 200)
	if len(f.rows(f.admin, "/admin/skills")) != 0 {
		t.Fatal("技能卡仍在")
	}
	post("card-undo", undoBody("skill", skill, card), 200)
	mustExec(t, f.db, "INSERT INTO cases(school,order_id,opened_by,reason) VALUES('demo',?,3,'验收')", f.sale)
	post("case-open", removeBody("case", "1", 0), 409)
	mustExec(t, f.db, "UPDATE cases SET decision='continue',explanation='继续',responsibility='none',resolver_id=1,resolved_at=now()")
	if len(f.rows(f.admin, "/admin/closed-cases")) != 1 {
		t.Fatal("未列出已结案申诉")
	}
	c := post("case", removeBody("case", "1", 0), 200)
	if len(f.rows(f.admin, "/admin/closed-cases")) != 0 {
		t.Fatal("已删除案件仍显示")
	}
	post("case-undo", undoBody("case", "1", c), 200)
}
