package identity

import (
	"campushub/internal/order"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestErrandFlow(t *testing.T) {
	db, r, _ := campusFixture(t)
	for i := 0; i <= 20; i++ {
		token := fmt.Sprintf("u%d", i)
		mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student',?,'dummy',now())", token)
		mustExec(t, db, "INSERT INTO sessions VALUES (?,?,now()+interval '1 hour')", digest(token), i+2)
	}
	run := func(token, path, key, body string, want int) string {
		t.Helper()
		w := businessPost(r, token, path, key, body)
		if w.Code != want {
			t.Fatalf("%s got %d want %d", path, w.Code, want)
		}
		return w.Body.String()
	}
	body := fmt.Sprintf(`{"title":"取书","category":"pickup","pickup":"east-library","destination":"east-canteen","details":"私密交接信息","deadline":"%s","amountFen":1000}`, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
	run("u0", "wallet/topups", "money", `{"amountFen":900}`, 201)
	run("u0", "errands", "bad", strings.Replace(body, "east-library", "", 1), 400)
	run("u0", "errands", "decimal", strings.Replace(body, `"amountFen":1000`, `"amountFen":1000.1`, 1), 400)
	var past map[string]any
	if err := json.Unmarshal([]byte(body), &past); err != nil {
		t.Fatal(err)
	}
	past["deadline"] = "2000-01-01T00:00:00Z"
	expired, err := json.Marshal(past)
	if err != nil {
		t.Fatal(err)
	}
	run("u0", "errands", "past", string(expired), 400)
	if !strings.Contains(run("u0", "errands", "post", body, 422), `"shortfallFen":100`) {
		t.Fatal("缺口错误")
	}
	run("u0", "wallet/topups", "more", `{"amountFen":100}`, 201)
	orig := run("u0", "errands", "post", body, 201)
	if orig != run("u0", "errands", "post", body, 201) {
		t.Fatal("重复发单")
	}
	var item struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(orig), &item); err != nil || item.ID == "" {
		t.Fatal(err)
	}
	path := "orders/" + item.ID + "/actions"
	list := requestV2(t, r, "/hall?campus=east&building=east-library&minFen=999", "u1", "", 200)["items"].([]any)
	if len(list) != 1 || strings.Contains(fmt.Sprint(list), "私密") {
		t.Fatal(list)
	}
	if len(requestV2(t, r, "/hall?category=errand", "u1", "", 200)["items"].([]any)) != 1 {
		t.Fatal("跑腿分类应包含代取")
	}
	requestV2(t, r, "/orders?state=invalid", "u0", "", 400)
	accept := `{"action":"accept","version":1}`
	run("u0", path, "self", accept, 403)
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('second','student','outside','dummy',now())")
	mustExec(t, db, "INSERT INTO sessions SELECT ?,id,now()+interval '1 hour' FROM accounts WHERE school='second'", digest("outside"))
	run("outside", path, "foreign", accept, 403)
	results := make(chan string, 20)
	for i := 1; i <= 20; i++ {
		go func() {
			token := fmt.Sprintf("u%d", i)
			w := businessPost(r, token, path, "take", accept)
			if w.Code == 200 {
				results <- token
				return
			}
			if w.Code != 409 {
				t.Error(w.Code)
			}
			results <- ""
		}()
	}
	winner := ""
	for range 20 {
		if tok := <-results; tok != "" {
			if winner != "" {
				t.Fatal("多人接单")
			}
			winner = tok
		}
	}
	if winner == "" {
		t.Fatal("无人接单")
	}
	run(winner, path, "delivery", `{"action":"submit","version":2,"note":"送达"}`, 200)
	confirm := `{"action":"confirm","version":3}`
	run(winner, path, "not-payer", confirm, 403)
	mustExec(t, db, "UPDATE hold_parts SET amount_fen=amount_fen-1 WHERE order_id=? AND amount_fen=900", item.ID)
	run("u0", path, "short", confirm, 409)
	mustExec(t, db, "UPDATE hold_parts SET amount_fen=900 WHERE order_id=? AND amount_fen=899", item.ID)
	firstResult := run("u0", path, "confirm", confirm, 200)
	for range 10 {
		if replay := run("u0", path, "confirm", confirm, 200); replay != firstResult {
			t.Fatal("重复确认未返回原结果")
		}
	}
	if len(requestV2(t, r, "/orders?state=open", winner, "", 200)["items"].([]any)) != 0 ||
		len(requestV2(t, r, "/orders?state=completed", winner, "", 200)["items"].([]any)) != 1 {
		t.Fatal("订单状态筛选异常")
	}
	income := requestV2(t, r, "/wallet/entries?kind=income", winner, "", 200)["items"].([]any)
	if len(income) != 1 || income[0].(map[string]any)["business"] != "errand" {
		t.Fatal(income)
	}
	for _, actor := range []string{"u0", winner} {
		detail := requestV2(t, r, "/orders?id="+item.ID, actor, "", 200)["items"].([]any)
		if len(detail) != 1 || detail[0].(map[string]any)["canReview"] != true {
			t.Fatal("完成后双方评价资格异常")
		}
	}
	if requestV2(t, r, "/wallet", winner, "", 200)["withdrawableFen"] != float64(1000) {
		t.Fatal("结算异常")
	}
	run("u0", "wallet/topups", "again", `{"amountFen":1000}`, 201)
	publish := func(key string) string {
		if err := json.Unmarshal([]byte(run("u0", "errands", key, body, 201)), &item); err != nil {
			t.Fatal(err)
		}
		return "orders/" + item.ID + "/actions"
	}
	path = publish("expiry")
	mustExec(t, db, "UPDATE orders SET deadline=now()-interval '1 minute' WHERE state='open'")
	for range 2 {
		if err := order.NewService(db).Expire(t.Context(), "demo"); err != nil {
			t.Fatal(err)
		}
	}
	run("u1", path, "late", accept, 409)
	path = publish("cancel")
	run("u1", path, "accept2", accept, 200)
	run("u0", path, "ask", `{"action":"cancel","version":2}`, 200)
	run("u0", path, "self-agree", `{"action":"agree","version":3}`, 403)
	run("u1", path, "reject", `{"action":"reject","version":3}`, 200)
	run("u1", path, "ask2", `{"action":"cancel","version":4}`, 200)
	run("u0", path, "agree", `{"action":"agree","version":5}`, 200)
	path = publish("race")
	ch := make(chan int, 2)
	go func() { ch <- businessPost(r, "u1", path, "race-a", accept).Code }()
	go func() { ch <- businessPost(r, "u0", path, "race-c", `{"action":"cancel","version":1}`).Code }()
	if x, y := <-ch, <-ch; !((x == 200 && y == 409) || (x == 409 && y == 200)) {
		t.Fatal(x, y)
	}
	state := requestV2(t, r, "/orders", "u0", "", 200)["items"].([]any)[0].(map[string]any)["state"]
	balance := requestV2(t, r, "/wallet", "u0", "", 200)
	if (state == "active") != (balance["frozenFen"] == float64(1000)) {
		t.Fatal(state, balance)
	}
	run("u0", "wallet/topups", "batch", `{"amountFen":2000}`, 201)
	publish("broken")
	first := item.ID
	publish("valid")
	mustExec(t, db, "UPDATE orders SET deadline=now()-interval '1 minute' WHERE state='open'")
	mustExec(t, db, "DELETE FROM hold_parts WHERE order_id=?", first)
	if order.NewService(db).Expire(t.Context(), "demo") == nil {
		t.Fatal("未检测异常")
	}
	var status string
	if err := db.Raw("SELECT state FROM orders WHERE id=?", item.ID).Scan(&status).Error; err != nil || status != "expired" {
		t.Fatal("异常订单阻塞正常解冻", status, err)
	}
}
