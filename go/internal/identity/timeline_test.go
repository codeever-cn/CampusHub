package identity

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"campushub/internal/order"
)

func TestConfirm(t *testing.T) {
	f := promotionFixture(t)
	f.post("buyer", "wallet/topups", "money", `{"amountFen":2000}`, 201)
	publish := func(key string) string {
		return f.post("buyer", "errands", key, fmt.Sprintf(`{"title":"取书","category":"pickup","pickup":"east-library","destination":"east-canteen","details":"仅双方可见","deadline":"%s","amountFen":800}`, time.Now().Add(time.Hour).Format(time.RFC3339)), 201)["id"].(string)
	}
	id := publish("first")
	f.act("runner", id, "accept", 1, 200)
	scan := func() {
		t.Helper()
		if err := order.NewService(f.db).Expire(t.Context(), "demo"); err != nil {
			t.Fatal(err)
		}
	}
	check := func(kind string, want int) {
		t.Helper()
		var n int
		if err := f.db.Raw("SELECT count(*) FROM notifications WHERE kind=? AND target='order' AND target_id=?", kind, id).Scan(&n).Error; err != nil || n != want {
			t.Fatal(kind, n, err)
		}
	}
	scan()
	check("overdue", 0)
	mustExec(t, f.db, "UPDATE order_events SET created_at=now()-interval '25 hours' WHERE order_id=? AND version=2", id)
	scan()
	scan()
	check("overdue", 2)
	f.check("buyer", 1200, 800, 0)
	f.act("runner", id, "submit", 2, 200)
	scan()
	check("confirmation_due", 0)
	mustExec(t, f.db, "UPDATE order_events SET created_at=now()-interval '25 hours' WHERE order_id=? AND version=3", id)
	scan()
	scan()
	check("confirmation_due", 2)
	f.check("buyer", 1200, 800, 0)
	f.check("runner", 0, 0, 0)
	f.act("runner", id, "confirm", 3, 403)
	for range 2 {
		f.act("buyer", id, "confirm", 3, 200)
	}
	f.act("buyer", id, "cancel", 4, 409)
	scan()
	f.check("runner", 800, 0, 800)
	path := "/orders/" + id + "/timeline"
	requestV2(t, f.router, path, "seller", "", 404)
	requestV2(t, f.router, path, f.admin, "", 403)
	requestV2(t, f.router, path+"?before=-1", "runner", "", 400)
	for _, actor := range []string{"runner", "buyer"} {
		rows := f.rows(actor, path)
		if len(rows) != 4 || rows[0].(map[string]any)["state"] != "completed" || rows[3].(map[string]any)["state"] != "open" || strings.Contains(fmt.Sprint(rows), "仅双方可见") {
			t.Fatal(rows)
		}
		if len(f.rows(actor, path+"?before=3")) != 2 {
			t.Fatal("时间线分页错误")
		}
	}
	open := publish("second")
	mustExec(t, f.db, "UPDATE orders SET deadline=now()-interval '1 minute' WHERE id=?", open)
	// 同时放行三个请求。已过截止时间的订单只有扫描任务可以关闭。
	start := make(chan struct{})
	result := make(chan int, 2)
	for user, action := range map[string]string{"runner": "accept", "buyer": "cancel"} {
		go func() {
			<-start
			body := fmt.Sprintf(`{"action":%q,"version":1}`, action)
			result <- businessPost(f.router, user, "orders/"+open+"/actions", "race-"+action, body).Code
		}()
	}
	close(start)
	err := order.NewService(f.db).Expire(t.Context(), "demo")
	if x, y := <-result, <-result; err != nil || x != 409 || y != 409 {
		t.Fatal("逾期接单、取消与补扫竞争", x, y, err)
	}
	scan()
	f.check("buyer", 1200, 0, 0)
	if rows := f.rows("buyer", "/orders/"+open+"/timeline"); len(rows) != 2 || rows[0].(map[string]any)["state"] != "expired" {
		t.Fatal("过期未记录")
	}
}

func TestDeliveryTimeline(t *testing.T) {
	f := newDelivery(t)
	f.act("runner", f.child, "accept", 1, 200)
	f.act("runner", f.child, "pickup", 2, 200)
	rows := f.rows("seller", "/orders/"+f.sale+"/timeline")
	if len(rows) != 3 || rows[0].(map[string]any)["kind"] != "picked_up" || rows[1].(map[string]any)["kind"] != "delivery_accepted" {
		t.Fatal(rows)
	}
	requestV2(t, f.router, "/orders/"+f.sale+"/timeline", "runner", "", 404)
	f.act("runner", f.child, "submit", 3, 200)
	mustExec(t, f.db, "UPDATE order_events SET created_at=now()-interval '25 hours' WHERE state='submitted'")
	for range 2 {
		if err := order.NewService(f.db).Expire(t.Context(), "demo"); err != nil {
			t.Fatal(err)
		}
	}
	for _, user := range []string{"buyer", "runner", "seller"} {
		var count int
		for _, n := range f.rows(user, "/notifications") {
			if n.(map[string]any)["kind"] == "confirmation_due" {
				count++
			}
		}
		if count != 1 {
			t.Errorf("关联订单待确认提醒 %s 收到 %d 次", user, count)
		}
	}
}

func TestRescheduledReminder(t *testing.T) {
	f := promotionFixture(t)
	f.post("buyer", "wallet/topups", "money", `{"amountFen":2000}`, 201)
	when := func(hours int) string {
		return time.Now().UTC().Truncate(time.Hour).Add(time.Duration(hours) * time.Hour).Format(time.RFC3339)
	}
	card := f.post("seller", "skills", "card", fmt.Sprintf(`{"title":"摄影","tag":"摄影","priceFen":1200,"content":"精修","building":"east-library","slots":[{"start":"%s","end":"%s"}]}`, when(25), when(26)), 201)
	id := f.post("buyer", "bookings", "book", fmt.Sprintf(`{"skillId":"%s","version":1,"start":"%s"}`, card["id"], when(25)), 201)["id"].(string)
	f.act("seller", id, "accept", 1, 200)
	path := "orders/" + id
	f.post("buyer", path+"/actions", "move", fmt.Sprintf(`{"action":"reschedule","version":2,"start":"%s","end":"%s"}`, when(30), when(31)), 200)
	f.act("seller", id, "approve", 3, 200)
	if rows := f.rows("buyer", "/"+path+"/timeline"); rows[0].(map[string]any)["kind"] != "rescheduled" {
		t.Fatal(rows)
	}
	// 改约后的生效时段未结束，即使进度超过 24 小时也不提醒。
	mustExec(t, f.db, "UPDATE order_events SET created_at=now()-interval '25 hours' WHERE order_id=? AND version=4", id)
	check := func(want int) {
		t.Helper()
		if err := order.NewService(f.db).Expire(t.Context(), "demo"); err != nil {
			t.Fatal(err)
		}
		var count int
		if err := f.db.Raw("SELECT count(*) FROM notifications WHERE kind='overdue' AND target_id=?", id).Scan(&count).Error; err != nil || count != want {
			t.Fatal(count, err)
		}
	}
	check(0)
	mustExec(t, f.db, "UPDATE bookings SET starts_at=now()-interval '2 hours',ends_at=now()-interval '1 hour' WHERE order_id=?", id)
	check(2)
	check(2)
	f.check("buyer", 800, 1200, 0)
}
