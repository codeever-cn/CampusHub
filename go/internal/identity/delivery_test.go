package identity

import (
	"campushub/internal/order"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
)

type deliveryFixture struct {
	t           *testing.T
	db          *gorm.DB
	router      http.Handler
	admin       string
	sale, child string
}

func (f *deliveryFixture) post(user, path, key, body string, want int) map[string]any {
	f.t.Helper()
	w := businessPost(f.router, user, path, key, body)
	if w.Code != want {
		f.t.Fatalf("%s %s %s got %d want %d %s", user, path, key, w.Code, want, w.Body.String())
	}
	var data map[string]any
	json.Unmarshal(w.Body.Bytes(), &data)
	return data
}
func (f *deliveryFixture) rows(user, path string) []any {
	f.t.Helper()
	return requestV2(f.t, f.router, path, user, "", 200)["items"].([]any)
}
func (f *deliveryFixture) act(user, id, action string, v, want int) map[string]any {
	f.t.Helper()
	return f.post(user, "orders/"+id+"/actions", fmt.Sprintf("%s-%s-%d", id, action, v), fmt.Sprintf(`{"action":"%s","version":%d,"note":"虚构交接说明"}`, action, v), want)
}
func newDelivery(t *testing.T) *deliveryFixture {
	t.Helper()
	db, r, admin := campusFixture(t)
	f := &deliveryFixture{t: t, db: db, router: r, admin: admin}
	for i, user := range []string{"seller", "buyer", "runner", "other"} {
		mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student',?,'dummy',now())", user)
		mustExec(t, db, "INSERT INTO sessions VALUES (?,?,now()+interval '1 hour')", digest(user), i+2)
	}
	const item = `{"kind":"item","title":"闲置图书","body":"签名版","condition":"九成新","priceFen":3000,"campus":"east","origin":"east-library"}`
	f.post("seller", "posts", "wrong", strings.Replace(item, "east-library", "missing", 1), 400)
	id := f.post("seller", "posts", "ok", item, 201)["id"].(string)
	const body = `{"itemId":"%s","version":1,"deliveryMode":"errand","destination":"east-canteen","instructions":"食堂门口蓝色雨伞","deliveryFen":475,"deadline":"%s"}`
	buy := fmt.Sprintf(body, id, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
	f.post("buyer", "sales", "zero", strings.Replace(buy, "475", "0", 1), 400)
	f.post("buyer", "sales", "past", fmt.Sprintf(body, id, "2001-01-01T00:00:00Z"), 400)
	f.post("buyer", "sales", "bad", strings.Replace(buy, "east-canteen", "unknown", 1), 400)
	f.post("buyer", "sales", "short", buy, 422)
	f.post("buyer", "wallet/topups", "deposit", `{"amountFen":4000}`, 201)
	receipt := f.post("buyer", "sales", "buy", buy, 201)
	if receipt["frozenFen"] != float64(3475) || receipt["deliveryFen"] != float64(475) {
		t.Fatal(receipt)
	}
	f.post("buyer", "sales", "buy", strings.Replace(buy, "475", "470", 1), 409)
	f.sale = receipt["orderId"].(string)
	f.child = receipt["deliveryId"].(string)
	if f.post("buyer", "sales", "buy", buy, 201)["deliveryId"] != f.child {
		t.Fatal("重复配送")
	}
	return f
}
func TestDeliveryGroup(t *testing.T) {
	f := newDelivery(t)
	hall := f.rows("runner", "/hall?category=delivery")
	if len(hall) != 1 || strings.Contains(fmt.Sprint(hall), "蓝色雨伞") || strings.Contains(fmt.Sprint(hall), "签名版") {
		t.Fatal(hall)
	}
	f.act("seller", f.child, "accept", 1, 403)
	f.act("buyer", f.child, "accept", 1, 403)
	f.act("buyer", f.child, "cancel", 1, 403)
	f.act("runner", f.child, "accept", 1, 200)
	if len(f.rows("seller", "/orders?id="+f.child)) != 0 || len(f.rows("runner", "/orders?id="+f.sale)) != 0 || len(f.rows("buyer", "/orders")) != 2 {
		t.Fatal("角色视图错误")
	}
	if !strings.Contains(fmt.Sprint(f.rows("runner", "/orders")), "蓝色雨伞") {
		t.Fatal("无交接说明")
	}
	f.act("runner", f.child, "submit", 2, 409)
	f.act("buyer", f.child, "pickup", 2, 403)
	f.act("seller", f.sale, "submit", 2, 403)
	f.act("runner", f.child, "pickup", 2, 200)
	f.act("buyer", f.sale, "cancel", 3, 409)
	f.act("runner", f.child, "submit", 3, 200)
	f.act("buyer", f.child, "confirm", 4, 403)
	f.act("buyer", f.child, "pay", 4, 403)
	f.act("buyer", f.child, "refund", 4, 403)
	f.act("buyer", f.sale, "confirm", 4, 200)
	f.check("buyer", 525, 0, 0)
	f.check("runner", 475, 0, 475)
	f.check("seller", 3000, 0, 3000)
	for user, business := range map[string]string{"seller": "sale", "runner": "errand"} {
		entries := f.rows(user, "/wallet/entries?kind=income")
		if len(entries) != 1 || entries[0].(map[string]any)["business"] != business {
			t.Fatal(user, entries)
		}
	}
	var count int
	if err := f.db.Raw("SELECT count(*) FROM credit_events WHERE kind='completion'").Scan(&count).Error; err != nil || count != 3 {
		t.Fatal(count, err)
	}
}
func (f *deliveryFixture) check(user string, available, frozen, income int) {
	f.t.Helper()
	b := requestV2(f.t, f.router, "/wallet", user, "", 200)
	if b["availableFen"] != float64(available) || b["frozenFen"] != float64(frozen) || b["withdrawableFen"] != float64(income) {
		f.t.Fatal(user, b)
	}
}
func TestSplitRollback(t *testing.T) {
	f := newDelivery(t)
	f.act("runner", f.child, "accept", 1, 200)
	f.act("runner", f.child, "pickup", 2, 200)
	f.act("runner", f.child, "submit", 3, 200)
	mustExec(t, f.db, "ALTER TABLE ledger ADD CONSTRAINT block_income CHECK(kind<>'income' OR owner_id<>4)")
	f.act("buyer", f.sale, "confirm", 4, 500)
	f.check("seller", 0, 0, 0)
	f.check("runner", 0, 0, 0)
	f.check("buyer", 525, 3475, 0)
	if f.rows("buyer", "/posts")[0].(map[string]any)["stock"] != "reserved" {
		t.Fatal("分账失败未恢复库存")
	}
	for _, row := range f.rows("buyer", "/orders") {
		if row.(map[string]any)["state"] != "submitted" {
			t.Fatal(row)
		}
	}
	mustExec(t, f.db, "ALTER TABLE ledger DROP CONSTRAINT block_income")
	for range 2 {
		f.act("buyer", f.sale, "confirm", 4, 200)
	}
	f.post("buyer", "orders/"+f.sale+"/actions", "repeat", `{"version":4,"action":"confirm"}`, 409)
	f.check("seller", 3000, 0, 3000)
	f.check("runner", 475, 0, 475)
	f.check("buyer", 525, 0, 0)
}
func TestDeliveryExpiry(t *testing.T) {
	f := newDelivery(t)
	mustExec(t, f.db, "UPDATE orders SET deadline=now()-interval '1 minute' WHERE id=?", f.child)
	f.act("runner", f.child, "accept", 1, 409)
	for range 2 {
		if err := order.NewService(f.db).Expire(t.Context(), "demo"); err != nil {
			t.Fatal(err)
		}
	}
	f.check("buyer", 4000, 0, 0)
	if f.rows("buyer", "/posts")[0].(map[string]any)["stock"] != "available" {
		t.Fatal("没有解锁库存")
	}
	for _, row := range f.rows("buyer", "/orders") {
		if row.(map[string]any)["state"] != "cancelled" {
			t.Fatal(row)
		}
	}
}
func TestDeliveryCancel(t *testing.T) {
	f := newDelivery(t)
	f.act("runner", f.child, "accept", 1, 200)
	f.act("seller", f.sale, "cancel", 2, 200)
	f.act("runner", f.child, "pickup", 3, 409)
	f.act("runner", f.child, "agree", 3, 403)
	f.act("buyer", f.sale, "agree", 3, 200)
	f.check("buyer", 4000, 0, 0)
	if f.rows("runner", "/orders")[0].(map[string]any)["state"] != "cancelled" {
		t.Fatal("配送未取消")
	}
}

func TestDeliveryReturn(t *testing.T) {
	for _, outcome := range []string{"refund", "pay", "continue"} {
		t.Run(outcome, func(t *testing.T) {
			f := newDelivery(t)
			mustExec(t, f.db, "INSERT INTO account_grants VALUES ('demo',1,'case.resolve'),('demo',1,'content.moderate')")
			f.act("runner", f.child, "accept", 1, 200)
			f.act("runner", f.child, "pickup", 2, 200)
			requestV2(t, f.router, "/conversations/"+f.sale+"/messages", "seller", `{"clientMsgId":"sale","text":"买卖私聊"}`, 201)
			requestV2(t, f.router, "/conversations/"+f.child+"/messages", "runner", `{"clientMsgId":"proof","text":"图书破损"}`, 201)
			path := "orders/" + f.child + "/actions"
			f.post("runner", path, "wrong", `{"version":3,"action":"appeal","note":"破损","evidenceId":"1"}`, 400)
			f.post("runner", path, "appeal", `{"version":3,"action":"appeal","note":"破损","evidenceId":"2"}`, 200)
			f.act("runner", f.child, "submit", 4, 409)
			f.act("buyer", f.sale, "confirm", 4, 409)
			f.act("seller", f.sale, "supplement", 4, 200)
			f.post(f.admin, "admin/posts", "review", `{"id":"1","version":2,"reason":"学校核查"}`, 200)
			f.check("buyer", 525, 3475, 0)
			rows := f.rows(f.admin, "/admin/cases")
			if len(rows) != 1 {
				t.Fatal(rows)
			}
			c := rows[0].(map[string]any)
			if c["courier"] != true || c["evidence"] != "图书破损" || c["picked"] != true || c["schoolReview"] != false || len(c["statements"].([]any)) != 2 {
				t.Fatal(c)
			}
			resolve := "admin/cases/" + c["id"].(string) + "/resolve"
			const cancel = `{"version":6,"decision":"cancel","responsibility":"courier","reason":"核实退货"`
			f.post(f.admin, resolve, "invalid", cancel+"}", 400)
			f.post(f.admin, resolve, "invalid2", cancel+`,"returned":true}`, 400)
			f.post(f.admin, resolve, "invalid3", cancel+`,"freight":"pay"}`, 400)
			if outcome == "continue" {
				f.post(f.admin, resolve, "resume", `{"version":6,"decision":"continue","responsibility":"none","reason":"同意继续"}`, 200)
				f.check("buyer", 525, 3475, 0)
				f.act("runner", f.child, "submit", 7, 200)
				f.act("buyer", f.sale, "confirm", 8, 200)
				f.check("seller", 3000, 0, 3000)
				return
			}
			for range 2 {
				f.post(f.admin, resolve, "resolve", cancel+`,"returned":true,"freight":"`+outcome+`"}`, 200)
			}
			if outcome == "pay" {
				f.check("buyer", 3525, 0, 0)
				f.check("runner", 475, 0, 475)
			} else {
				f.check("buyer", 4000, 0, 0)
				f.check("runner", 0, 0, 0)
			}
			f.check("seller", 0, 0, 0)
			if len(f.rows("buyer", "/posts")) != 0 {
				t.Fatal("违规商品重新可见")
			}
			if f.rows("runner", "/orders")[0].(map[string]any)["freight"] != outcome {
				t.Fatal("没有运费裁定")
			}
			var score int
			if err := f.db.Raw("SELECT score FROM credit_scores WHERE account_id=4").Scan(&score).Error; err != nil || score != 75 {
				t.Fatal(score, err)
			}
		})
	}
}

func TestDeliveryCompetition(t *testing.T) {
	f := newDelivery(t)
	mustExec(t, f.db, "INSERT INTO account_grants VALUES ('demo',1,'content.moderate')")
	f.post(f.admin, "admin/moderations", "not-single", `{"id":"`+f.child+`","version":1,"reason":"单独下架"}`, 404)
	f.act("buyer", f.sale, "cancel", 1, 200)
	f.act("other", f.child, "accept", 2, 409)
	f.act("seller", f.sale, "reject", 2, 200)
	type attempt struct {
		user string
		code int
	}
	ch := make(chan attempt, 2)
	for _, u := range []string{"runner", "other"} {
		go func() {
			ch <- attempt{u, businessPost(f.router, u, "orders/"+f.child+"/actions", "race", `{"action":"accept","version":3}`).Code}
		}()
	}
	x, y := <-ch, <-ch
	if y.code == 200 {
		x, y = y, x
	}
	if x.code != 200 || y.code != 409 {
		t.Fatal(x, y)
	}
	if len(f.rows(y.user, "/orders")) != 0 {
		t.Fatal("接单失败仍可看交接信息")
	}
	f.act(x.user, f.child, "pickup", 4, 200)
	f.act(x.user, f.child, "submit", 5, 200)
	go func() {
		ch <- attempt{"buyer", businessPost(f.router, "buyer", "orders/"+f.sale+"/actions", "confirm", `{"action":"confirm","version":6}`).Code}
	}()
	go func() {
		ch <- attempt{x.user, businessPost(f.router, x.user, "orders/"+f.child+"/actions", "appeal", `{"action":"appeal","version":6,"note":"退货争议"}`).Code}
	}()
	one, two := <-ch, <-ch
	if two.code == 200 {
		one, two = two, one
	}
	if one.code != 200 || two.code != 409 {
		t.Fatal(one, two)
	}
	state := "completed"
	if one.user == "buyer" {
		f.check("buyer", 525, 0, 0)
		f.check(x.user, 475, 0, 475)
		f.check("seller", 3000, 0, 3000)
	} else {
		state = "disputed"
		f.check("buyer", 525, 3475, 0)
		f.check(x.user, 0, 0, 0)
		f.check("seller", 0, 0, 0)
	}
	for _, row := range f.rows("buyer", "/orders") {
		if row.(map[string]any)["state"] != state {
			t.Fatal(row)
		}
	}
}
func TestDeliveryModeration(t *testing.T) {
	f := newDelivery(t)
	mustExec(t, f.db, "INSERT INTO account_grants VALUES ('demo',1,'case.resolve'),('demo',1,'content.moderate')")
	f.post(f.admin, "admin/posts", "review", `{"id":"1","version":2,"reason":"内容违规"}`, 200)
	f.act("runner", f.child, "accept", 2, 409)
	mustExec(t, f.db, "UPDATE orders SET deadline=now()-interval '1 minute' WHERE id=?", f.child)
	if err := order.NewService(f.db).Expire(t.Context(), "demo"); err != nil {
		t.Fatal(err)
	}
	f.check("buyer", 525, 3475, 0)
	c := f.rows(f.admin, "/admin/cases")[0].(map[string]any)
	resolve := "admin/cases/" + c["id"].(string) + "/resolve"
	f.post(f.admin, resolve, "no", `{"version":2,"decision":"cancel","responsibility":"none","reason":"核实","returned":true,"freight":"pay"}`, 400)
	f.post(f.admin, resolve, "yes", `{"version":2,"decision":"cancel","responsibility":"none","reason":"核实"}`, 200)
	f.check("buyer", 4000, 0, 0)
	if len(f.rows("buyer", "/posts")) != 0 {
		t.Fatal("违规商品重新可见")
	}
}
