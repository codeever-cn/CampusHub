package identity

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestDisputeFreeze(t *testing.T) {
	db, r, admin := campusFixture(t)
	for i := 0; i < 3; i++ {
		token := fmt.Sprintf("u%d", i)
		mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student',?,'dummy',now())", token)
		mustExec(t, db, "INSERT INTO sessions VALUES (?,?::int+2,now()+interval '1 hour')", digest(token), i)
	}
	requestV2(t, r, "/admin/cases", admin, "", 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'case.resolve')")
	post := func(actor, path, key, body string, want int) {
		t.Helper()
		w := businessPost(r, actor, path, key, body)
		if w.Code != want {
			t.Fatalf("%s %d != %d", path, w.Code, want)
		}
	}
	post("u0", "wallet/topups", "money", `{"amountFen":2000}`, 201)
	var income float64
	for i, decision := range []string{"continue", "cancel", "complete", "race"} {
		id := fmt.Sprint(i + 1)
		post("u0", "errands", "new"+id, fmt.Sprintf(`{"title":"代取","category":"pickup","pickup":"east-library","destination":"east-canteen","details":"交接信息","deadline":"%s","amountFen":500}`, time.Now().Add(time.Hour).Format(time.RFC3339)), 201)
		path := "orders/" + id + "/actions"
		post("u1", path, "take"+id, `{"action":"accept","version":1}`, 200)
		post("u1", path, "done"+id, `{"action":"submit","version":2,"note":"送达"}`, 200)
		claim := `{"action":"appeal","version":3,"note":"交付有争议"}`
		if i == 0 {
			requestV2(t, r, "/conversations/1/messages", "u1", `{"clientMsgId":"m1","text":"已放在门口"}`, 201)
			claim = strings.Replace(claim, "{", `{"evidenceId":"1",`, 1)
		} else {
			post("u0", path, "wrong"+id, strings.Replace(claim, "{", `{"evidenceId":"1",`, 1), 400)
		}
		if decision == "race" {
			ch := make(chan int, 2)
			go func() { ch <- businessPost(r, "u1", path, "race", claim).Code }()
			go func() { ch <- businessPost(r, "u0", path, "finish", `{"action":"confirm","version":3}`).Code }()
			x, y := <-ch, <-ch
			if !((x == 409 && y == 200) || (x == 200 && y == 409)) {
				t.Fatal(x, y)
			}
			f := requestV2(t, r, "/wallet", "u0", "", 200)["frozenFen"].(float64)
			got := requestV2(t, r, "/wallet", "u1", "", 200)["withdrawableFen"]
			if (f != 0 && f != 500) || got != income+500-f {
				t.Fatal(f, got)
			}
			break
		}
		post("u2", path, "unrelated"+id, claim, 404)
		for range 2 {
			post("u0", path, "claim"+id, claim, 200)
		}
		post("u0", path, "confirm"+id, `{"action":"confirm","version":4}`, 409)
		post("u1", path, "cancel"+id, `{"action":"cancel","version":4}`, 409)
		rows := requestV2(t, r, "/admin/cases", admin, "", 200)["items"].([]any)
		if len(rows) != 1 || strings.Contains(fmt.Sprint(rows), "交接信息") {
			t.Fatal(rows)
		}
		if i == 0 && rows[0].(map[string]any)["evidence"] != "已放在门口" {
			t.Fatal(rows)
		}
		if requestV2(t, r, "/wallet", "u0", "", 200)["frozenFen"] != float64(500) {
			t.Fatal("申诉期间资金非冻结状态")
		}
		supplement := `{"action":"supplement","version":4,"note":"补充说明"}`
		post("u2", path, "other"+id, supplement, 404)
		for range 2 {
			post("u1", path, "add"+id, supplement, 200)
		}
		rows = requestV2(t, r, "/admin/cases", admin, "", 200)["items"].([]any)
		if len(rows) != 1 || strings.Count(fmt.Sprint(rows), "补充说明") != 1 {
			t.Fatal(rows)
		}
		resolution := fmt.Sprintf(`{"version":5,"decision":"%s","reason":"核查完成","responsibility":"none"}`, decision)
		resolve := "admin/cases/" + id + "/resolve"
		post(admin, resolve, "stale"+id, strings.Replace(resolution, "5", "4", 1), 409)
		post("u1", resolve, "fake", resolution, 403)
		for range 2 {
			post(admin, resolve, "rule"+id, resolution, 200)
		}
		post(admin, resolve, "other"+id, resolution, 409)
		summary := requestV2(t, r, "/orders?id="+id, "u1", "", 200)["items"].([]any)[0].(map[string]any)
		if summary["decision"] != decision || summary["explanation"] != "核查完成" {
			t.Fatal(summary)
		}
		if decision == "continue" {
			post("u0", path, "resume", `{"action":"confirm","version":6}`, 200)
		}
		if decision != "cancel" {
			income += 500
		}
		payer := requestV2(t, r, "/wallet", "u0", "", 200)
		if payer["frozenFen"] != float64(0) || payer["availableFen"] != 2000-income || requestV2(t, r, "/wallet", "u1", "", 200)["withdrawableFen"] != income {
			t.Fatal(payer, income)
		}
	}
}
