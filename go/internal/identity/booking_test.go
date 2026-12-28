package identity

import (
	"campushub/internal/order"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestSlotConflict(t *testing.T) {
	db, r, admin := campusFixture(t)
	for i := 0; i < 4; i++ {
		token := fmt.Sprintf("u%d", i)
		mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student',?,'dummy',now())", token)
		mustExec(t, db, "INSERT INTO sessions VALUES (?,?::int+2,now()+interval '1 hour')", digest(token), i)
	}
	post := func(actor, path, key, body string, status int) string {
		t.Helper()
		w := businessPost(r, actor, path, key, body)
		if w.Code != status {
			t.Fatalf("%s %s got %d want %d", path, key, w.Code, status)
		}
		var item struct {
			ID string `json:"id"`
		}
		json.Unmarshal(w.Body.Bytes(), &item)
		return item.ID
	}
	when := func(min int) string {
		return time.Now().UTC().Truncate(24 * time.Hour).Add(38*time.Hour + time.Duration(min)*time.Minute).Format(time.RFC3339)
	}
	card := func(actor, key string, min int) string {
		return post(actor, "skills", key, fmt.Sprintf(`{"title":"摄影","tag":"摄影","priceFen":1200,"content":"精修","building":"east-library","slots":[{"start":"%s","end":"%s"}]}`, when(min), when(min+60)), 201)
	}
	c := card("u1", "card", 0)
	half := card("u2", "half", 30)
	next := card("u2", "next", 60)
	book := func(actor, key, card string, min, status int) string {
		t.Helper()
		return post(actor, "bookings", key, fmt.Sprintf(`{"skillId":"%s","version":1,"start":"%s"}`, card, when(min)), status)
	}
	book("u1", "self", c, 0, 403)
	book("u0", "poor", c, 0, 422)
	post("u0", "wallet/topups", "fund", `{"amountFen":10000}`, 201)
	post("u3", "wallet/topups", "fund", `{"amountFen":5000}`, 201)
	first := book("u0", "first", c, 0, 201)
	if first != book("u0", "first", c, 0, 201) || requestV2(t, r, "/wallet", "u0", "", 200)["frozenFen"] != float64(1200) {
		t.Fatal("重复冻结")
	}
	path := func(id string) string { return "orders/" + id + "/actions" }
	const accept = `{"action":"accept","version":1}`
	post("u2", path(first), "other", accept, 404)
	post("u1", path(first), "take", accept, 200)
	overlap := book("u0", "overlap", half, 30, 201)
	post("u2", path(overlap), "conflict", accept, 409)
	post("u2", path(overlap), "decline", `{"action":"decline","version":1}`, 200)
	adjacent := book("u0", "adjacent", next, 60, 201)
	post("u2", path(adjacent), "take2", accept, 200)
	post("u0", path(first), "move", fmt.Sprintf(`{"action":"reschedule","version":2,"start":"%s","end":"%s"}`, when(180), when(240)), 200)
	post("u0", path(first), "self", `{"action":"approve","version":3}`, 403)
	post("u1", path(first), "stale", `{"action":"approve","version":2}`, 409)
	post("u1", path(first), "approve", `{"action":"approve","version":3}`, 200)
	notices := requestV2(t, r, "/notifications", "u0", "", 200)["items"].([]any)
	changed := false
	for _, n := range notices {
		if n.(map[string]any)["kind"] == "rescheduled" {
			changed = true
		}
	}
	if !changed {
		t.Fatal("没有改约生效通知")
	}
	items := requestV2(t, r, "/orders?id="+first, "u0", "", 200)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["category"] != "skill" {
		t.Fatal(items)
	}
	if len(requestV2(t, r, "/conversations", "u0", "", 200)["items"].([]any)) == 0 {
		t.Fatal("预约没有会话")
	}
	pending := book("u3", "pending", c, 0, 201)
	mustExec(t, db, "ALTER TABLE order_events ADD CONSTRAINT reject_cancel CHECK(state<>'cancelled') NOT VALID")
	post("u1", "skills", "rollback", `{"id":"`+c+`","version":1,"hide":true}`, 500)
	if requestV2(t, r, "/wallet", "u3", "", 200)["frozenFen"] != float64(1200) {
		t.Fatal("下架失败未回滚冻结")
	}
	mustExec(t, db, "ALTER TABLE order_events DROP CONSTRAINT reject_cancel")
	post("u1", "skills", "hide", `{"id":"`+c+`","version":1,"hide":true}`, 200)
	post("u1", path(pending), "hidden", accept, 409)
	if requestV2(t, r, "/wallet", "u3", "", 200)["frozenFen"] != float64(0) {
		t.Fatal("下架未解冻")
	}
	republish := func(id string, version int) string {
		return fmt.Sprintf(`{"id":"%s","version":%d,"title":"摄影","tag":"摄影","priceFen":1200,"content":"已调整","building":"east-library","slots":[{"start":"%s","end":"%s"}]}`, id, version, when(300), when(360))
	}
	post("u1", "skills", "relist", republish(c, 2), 200)
	post("u1", path(first), "submit", `{"action":"submit","version":4,"note":"已交付"}`, 200)
	for range 2 {
		post("u0", path(first), "confirm", `{"action":"confirm","version":5}`, 200)
	}
	if requestV2(t, r, "/wallet", "u1", "", 200)["withdrawableFen"] != float64(1200) {
		t.Fatal("技能结算不符")
	}
	post("u0", "orders/"+first+"/reviews", "low", `{"stars":2,"text":"未达预期"}`, 201)
	post("u1", "orders/"+first+"/reviews", "neutral", `{"stars":3}`, 201)
	if requestV2(t, r, "/credit", "u1", "", 200)["score"] != float64(80) || requestV2(t, r, "/credit", "u0", "", 200)["score"] != float64(81) {
		t.Fatal("低星或中评计分错误")
	}
	post("u0", path(adjacent), "dispute", `{"action":"appeal","version":2,"note":"有争议"}`, 200)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'case.resolve')")
	post(admin, "admin/cases/1/resolve", "invalid", `{"version":3,"decision":"complete","reason":"核查","responsibility":"none"}`, 403)
	post(admin, "admin/cases/1/resolve", "cancel", `{"version":3,"decision":"cancel","reason":"核查","responsibility":"none"}`, 200)
	withdraw := book("u0", "withdraw", next, 60, 201)
	post("u0", path(withdraw), "withdraw", `{"action":"cancel","version":1}`, 200)
	expired := book("u0", "expire", next, 60, 201)
	mustExec(t, db, "UPDATE orders SET deadline=now() WHERE id=?", expired)
	if err := order.NewService(db).Expire(t.Context(), "demo"); err != nil {
		t.Fatal(err)
	}
	if requestV2(t, r, "/wallet", "u0", "", 200)["availableFen"] != float64(8800) {
		t.Fatal("取消或过期未恢复")
	}
	one, two := book("u0", "race1", next, 60, 201), book("u3", "race2", next, 60, 201)
	ch := make(chan int, 2)
	for _, id := range []string{one, two} {
		go func() { ch <- businessPost(r, "u2", path(id), "race"+id, accept).Code }()
	}
	if x, y := <-ch, <-ch; !((x == 409 && y == 200) || (y == 409 && x == 200)) {
		t.Fatal(x, y)
	}
	const moderation = "admin/skills"
	requestV2(t, r, "/"+moderation, admin, "", 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'content.moderate')")
	cards := requestV2(t, r, "/"+moderation+"?id="+next+"&tag=摄影&state=active", admin, "", 200)["items"].([]any)
	if len(cards) != 1 {
		t.Fatal(cards)
	}
	remove := `{"id":"` + next + `","version":1,"reason":"不合规服务"}`
	post("u2", moderation, "no", remove, 403)
	for range 2 {
		post(admin, moderation, "hide", remove, 200)
	}
	post("u2", "skills", "locked", republish(next, 2), 403)
	lift := `{"id":"` + next + `","version":2,"release":true,"reason":"复核通过"}`
	post("u2", moderation, "self-lift", lift, 403)
	for range 2 {
		post(admin, moderation, "lift", lift, 200)
	}
	if len(requestV2(t, r, "/skills?id="+next, "u0", "", 200)["items"].([]any)) != 0 {
		t.Fatal("解除限制不应自动上架")
	}
	post("u2", "skills", "relist", republish(next, 3), 200)
	if len(requestV2(t, r, "/skills?id="+next, "u0", "", 200)["items"].([]any)) != 1 {
		t.Fatal("解除后发布失败")
	}
	var n int64
	if err := db.Raw("SELECT count(*) FROM bookings b JOIN orders o ON b.order_id=o.id WHERE b.skill_id=? AND o.state='active'", next).Scan(&n).Error; err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if err := db.Raw("SELECT count(*) FROM bookings b JOIN orders o ON b.order_id=o.id WHERE b.skill_id=? AND o.state='open'", next).Scan(&n).Error; err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if err := db.Raw("SELECT count(*) FROM skill_moderations WHERE skill_id=? AND actor_id=1 AND reason='不合规服务'", next).Scan(&n).Error; err != nil || n != 1 {
		t.Fatal(n, err)
	}
}
