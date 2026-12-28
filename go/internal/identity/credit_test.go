package identity

import (
	"fmt"
	"testing"
	"time"
)

func TestCreditReplay(t *testing.T) {
	db, r, admin := campusFixture(t)
	for i := 0; i < 3; i++ {
		token := fmt.Sprintf("u%d", i)
		mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student',?,'dummy',now())", token)
		mustExec(t, db, "INSERT INTO sessions VALUES (?,?::int+2,now()+interval '1 hour')", digest(token), i)
	}
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'case.resolve')")
	score := func(user string, want int) {
		t.Helper()
		got := requestV2(t, r, "/credit", user, "", 200)
		if got["score"] != float64(want) {
			t.Fatal(user, got)
		}
	}
	post := func(actor, path, key, body string, status int) {
		t.Helper()
		w := businessPost(r, actor, path, key, body)
		if w.Code != status {
			t.Fatalf("%s %s got %d want %d", path, key, w.Code, status)
		}
	}
	score("u1", 80)
	post("u0", "wallet/topups", "fund", `{"amountFen":2000}`, 201)
	for i := 1; i <= 3; i++ {
		id := fmt.Sprint(i)
		post("u0", "errands", "publish"+id, fmt.Sprintf(`{"title":"代取","category":"pickup","pickup":"east-library","destination":"east-canteen","details":"交接","deadline":"%s","amountFen":500}`, time.Now().Add(time.Hour).Format(time.RFC3339)), 201)
		path := "orders/" + id + "/actions"
		post("u1", path, "accept"+id, `{"action":"accept","version":1}`, 200)
		switch i {
		case 1:
			const reviews = "orders/1/reviews"
			const good = `{"stars":5,"text":"准时"}`
			post("u0", reviews, "early", good, 409)
			post("u1", path, "submit", `{"action":"submit","version":2,"note":"送达"}`, 200)
			for range 2 {
				post("u0", path, "finish", `{"action":"confirm","version":3}`, 200)
			}
			score("u1", 81)
			post("u2", reviews, "fake", good, 404)
			post("u0", reviews, "stars", `{"stars":6}`, 400)
			for range 2 {
				post("u0", reviews, "good", good, 201)
			}
			post("u0", reviews, "again", good, 409)
			score("u1", 82)
			score("u0", 81)
			mustExec(t, db, "UPDATE order_events SET created_at=now()-interval '7 days' WHERE order_id=1 AND state='completed'")
			post("u1", reviews, "late", good, 409)
		case 2:
			post("u1", path, "cancel", `{"action":"cancel","version":2}`, 200)
			post("u0", path, "agree", `{"action":"agree","version":3}`, 200)
			score("u1", 82)
		case 3:
			post("u0", path, "appeal", `{"action":"appeal","version":2,"note":"未履约"}`, 200)
			for range 2 {
				post(admin, "admin/cases/1/resolve", "rule", `{"version":3,"decision":"cancel","responsibility":"provider","reason":"违规未履约"}`, 200)
			}
			score("u1", 77)
			score("u0", 81)
		}
	}
}
