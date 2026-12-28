package identity

import (
	"fmt"
	"testing"
	"time"
)

func TestDailyStats(t *testing.T) {
	f := newDelivery(t)
	path := "/admin/statistics?date=2025-12-18"
	requestV2(t, f.router, path, "buyer", "", 403)
	requestV2(t, f.router, path, f.admin, "", 403)
	mustExec(t, f.db, "INSERT INTO account_grants VALUES('demo',1,'statistics.read')")
	for _, query := range []string{"date=2026-02-29", "date=9999-12-31", "date=", "date=2025-12-18&school=second", "date=2025-12-18&date=2025-12-19"} {
		requestV2(t, f.router, "/admin/statistics?"+query, f.admin, "", 400)
	}
	requestV2(t, f.router, "/admin/cases", f.admin, "", 403)
	f.act("runner", f.child, "accept", 1, 200)
	f.act("runner", f.child, "pickup", 2, 200)
	f.act("runner", f.child, "submit", 3, 200)
	f.act("buyer", f.sale, "confirm", 4, 200)
	f.post("buyer", "wallet/topups", "more", `{"amountFen":6000}`, 201)
	const errand = `{"title":"代取","category":"pickup","pickup":"east-library","destination":"east-canteen","details":"测试","amountFen":500,"deadline":"2030-01-01T01:00:00Z"}`
	for i := 0; i < 4; i++ {
		id := f.post("buyer", "errands", fmt.Sprint("task", i), errand, 201)["id"].(string)
		if i == 2 {
			f.act("buyer", id, "cancel", 1, 200)
			continue
		}
		f.act("runner", id, "accept", 1, 200)
		if i == 3 {
			f.act("buyer", id, "appeal", 2, 200)
			continue
		}
		f.act("runner", id, "submit", 2, 200)
		for range 2 {
			f.act("buyer", id, "confirm", 3, 200)
		}
	}
	card := f.post("seller", "skills", "skill", `{"title":"摄影","tag":"摄影","priceFen":1200,"content":"精修","building":"east-library","slots":[{"start":"2030-01-01T01:00:00Z","end":"2030-01-01T02:00:00Z"}]}`, 201)
	id := f.post("buyer", "bookings", "book", fmt.Sprintf(`{"skillId":"%s","version":1,"start":"2030-01-01T01:00:00Z"}`, card["id"]), 201)["id"].(string)
	f.act("seller", id, "accept", 1, 200)
	f.act("seller", id, "submit", 2, 200)
	f.act("buyer", id, "confirm", 3, 200)
	// 事件位于本地零点，核验一人落在次日零点，申诉于次日零点才结案。
	const start = "2025-12-17T16:00:00Z"
	const end = "2025-12-18T16:00:00Z"
	mustExec(t, f.db, "UPDATE order_events SET created_at=? WHERE state='completed'", start)
	mustExec(t, f.db, "UPDATE accounts SET verified_at=? WHERE role='student'", start)
	mustExec(t, f.db, "UPDATE accounts SET verified_at=? WHERE number='other'", end)
	mustExec(t, f.db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES('second','student','outside','dummy',?)", start)
	mustExec(t, f.db, "UPDATE cases SET created_at=?,resolved_at=?,decision='continue',responsibility='none',explanation='核查',resolver_id=1", start, end)
	mustExec(t, f.db, `INSERT INTO order_events(order_id,version,state,actor_id,created_at)
 SELECT order_id,99,state,actor_id,created_at FROM order_events WHERE state='completed'`)
	stats := requestV2(t, f.router, path, f.admin, "", 200)
	for field, want := range map[string]int{"verified": 3, "errands": 2, "skills": 1, "deliveries": 1, "openCases": 1} {
		if stats[field] != float64(want) {
			t.Errorf("%s 预期 %d，实际 %v", field, want, stats)
		}
	}
	next := requestV2(t, f.router, "/admin/statistics?date=2025-12-19", f.admin, "", 200)
	if next["verified"] != float64(1) || next["openCases"] != float64(0) || next["errands"] != float64(0) {
		t.Fatal(next)
	}
	if today := requestV2(t, f.router, "/admin/statistics", f.admin, "", 200); today["date"] != time.Now().In(time.FixedZone("UTC+8", 8*3600)).Format("2006-01-02") {
		t.Fatal(today)
	}
	mustExec(t, f.db, "DELETE FROM account_grants WHERE permission='statistics.read'")
	requestV2(t, f.router, path, f.admin, "", 403)
}
