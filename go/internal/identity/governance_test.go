package identity

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestGovernance(t *testing.T) {
	db, r, admin := campusFixture(t)
	for i := 0; i < 2; i++ {
		token := fmt.Sprintf("student%d", i)
		mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student',?,'dummy',now())", token)
		mustExec(t, db, "INSERT INTO sessions VALUES (?,?::int+2,now()+interval '1 hour')", digest(token), i)
	}
	const a, b = "student0", "student1"
	const restrict = "admin/restrictions"
	const moderate = "admin/moderations"
	post := func(user, path, key, body string, status int) {
		t.Helper()
		w := businessPost(r, user, path, key, body)
		if w.Code != status {
			t.Fatalf("%s %s got %d want %d", path, key, w.Code, status)
		}
	}
	requestV2(t, r, "/"+moderate, admin, "", 403)
	requestV2(t, r, "/"+restrict, admin, "", 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'account.restrict'),('demo',1,'content.moderate')")
	post(a, "wallet/topups", "fund", `{"amountFen":2000}`, 201)
	create := fmt.Sprintf(`{"title":"代取","category":"pickup","pickup":"east-library","destination":"east-canteen","details":"隐私测试","deadline":"%s","amountFen":500}`, time.Now().Add(time.Hour).Format(time.RFC3339))
	for i := 1; i <= 3; i++ {
		post(a, "errands", fmt.Sprint("pub", i), create, 201)
	}
	post(b, "orders/2/actions", "take", `{"action":"accept","version":1}`, 200)
	list := requestV2(t, r, "/"+moderate+"?state=active&category=pickup", admin, "", 200)
	if len(list["items"].([]any)) != 1 || strings.Contains(fmt.Sprint(list), "隐私测试") {
		t.Fatal(list)
	}
	ban := fmt.Sprintf(`{"id":"2","version":1,"reason":"违规发布","until":"%s"}`, time.Now().Add(time.Hour).Format(time.RFC3339))
	post(b, restrict, "deny", ban, 403)
	post(admin, restrict, "bad", strings.Replace(ban, "违规发布", " ", 1), 400)
	post(admin, restrict, "admin", strings.Replace(ban, `"2"`, `"1"`, 1), 404)
	for range 2 {
		post(admin, restrict, "limit", ban, 200)
	}
	post(admin, restrict, "old", ban, 409)
	post(admin, restrict, "limit", strings.Replace(ban, "违规发布", "其他原因", 1), 409)
	statuses := requestV2(t, r, "/"+restrict+"?id=2", admin, "", 200)["items"].([]any)
	if len(statuses) != 1 || statuses[0].(map[string]any)["restricted"] != true || strings.Contains(fmt.Sprint(statuses), a) {
		t.Fatal(statuses)
	}
	post(a, "errands", "refused", create, 403)
	post(b, "orders/1/actions", "hidden", `{"action":"accept","version":1}`, 403)
	if len(requestV2(t, r, "/hall", b, "", 200)["items"].([]any)) != 0 {
		t.Fatal("受限发布者的待接单仍公开")
	}
	if requestV2(t, r, "/wallet", a, "", 200)["frozenFen"] != float64(1500) {
		t.Fatal("限制误动资金")
	}
	post(a, "orders/2/actions", "cancel", `{"action":"cancel","version":2}`, 200)
	const remove = `{"id":"1","version":1,"reason":"不合规内容"}`
	post(a, moderate, "deny", remove, 403)
	mustExec(t, db, "ALTER TABLE moderation_log ADD CHECK(reason<>'故障')")
	post(admin, moderate, "fail", strings.Replace(remove, "不合规内容", "故障", 1), 500)
	if requestV2(t, r, "/wallet", a, "", 200)["frozenFen"] != float64(1500) {
		t.Fatal("解冻未回滚")
	}
	for range 2 {
		post(admin, moderate, "remove", remove, 200)
	}
	post(admin, moderate, "old", remove, 409)
	const inspect = `{"id":"2","version":3,"reason":"需要核查"}`
	for range 2 {
		post(admin, moderate, "inspect", inspect, 200)
	}
	post(b, "orders/2/actions", "paused", `{"action":"submit","version":4,"note":"交付"}`, 409)
	if requestV2(t, r, "/wallet", a, "", 200)["frozenFen"] != float64(1000) {
		t.Fatal("核查不应解冻")
	}
	requestV2(t, r, "/admin/cases", admin, "", 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'case.resolve')")
	cases := requestV2(t, r, "/admin/cases", admin, "", 200)["items"].([]any)
	if len(cases) != 1 || cases[0].(map[string]any)["schoolReview"] != true {
		t.Fatal(cases)
	}
	post(admin, "admin/cases/1/resolve", "resume", `{"version":4,"decision":"continue","responsibility":"none","reason":"可履约"}`, 200)
	post(b, "orders/2/actions", "deliver", `{"action":"submit","version":5,"note":"交付"}`, 200)
	post(a, "orders/2/actions", "complete", `{"action":"confirm","version":6}`, 200)
	post(admin, moderate, "final", strings.Replace(inspect, `"version":3`, `"version":7`, 1), 409)
	mustExec(t, db, "UPDATE orders SET deadline=now()-interval '1 hour' WHERE id=3")
	mustExec(t, db, "UPDATE accounts SET restricted_until=now()-interval '1 second' WHERE id=2")
	if len(requestV2(t, r, "/hall", b, "", 200)["items"].([]any)) != 0 {
		t.Fatal("限制到期复活过期单")
	}
	post(a, "errands", "allowed", create, 201)
	var n int64
	if err := db.Raw("SELECT count(*) FROM moderation_log WHERE reason<>''").Scan(&n).Error; err != nil || n != 2 {
		t.Fatal(n, err)
	}
	// 同一版本的接单与下架只能有一个提交成功。
	ch := make(chan int, 2)
	go func() { ch <- businessPost(r, b, "orders/4/actions", "race", `{"action":"accept","version":1}`).Code }()
	go func() {
		ch <- businessPost(r, admin, moderate, "race", `{"id":"4","version":1,"reason":"核查"}`).Code
	}()
	x, y := <-ch, <-ch
	if (x != 200 || y != 409) && (x != 409 || y != 200) {
		t.Fatal(x, y)
	}
	state := requestV2(t, r, "/orders?id=4", a, "", 200)["items"].([]any)[0].(map[string]any)["state"]
	frozen := requestV2(t, r, "/wallet", a, "", 200)["frozenFen"]
	if !(state == "active" && frozen == float64(1000) || state == "cancelled" && frozen == float64(500)) {
		t.Fatal(state, frozen)
	}
}
