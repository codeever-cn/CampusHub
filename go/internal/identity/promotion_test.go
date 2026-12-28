package identity

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func promotionFixture(t *testing.T) *deliveryFixture {
	db, r, admin := campusFixture(t)
	f := &deliveryFixture{t: t, db: db, router: r, admin: admin}
	for i, u := range []string{"seller", "buyer", "runner"} {
		mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student',?,'dummy',now())", u)
		mustExec(t, db, "INSERT INTO sessions VALUES (?,?,now()+interval '1 hour')", digest(u), i+2)
	}
	requestV2(t, r, "/admin/banners", admin, "", 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'promotion.manage')")
	return f
}
func (f *deliveryFixture) rule(scope string, value int) string {
	body := fmt.Sprintf(`{"campus":"east","title":"同窗优惠","body":"校内活动","scope":"%s","thresholdFen":500,"valueFen":%d,"quota":1,"perUser":1,"start":"2020-01-01T00:00:00Z","end":"2035-01-01T00:00:00Z","reason":"测试活动"}`, scope, value)
	return f.post(f.admin, "admin/banners", scope+fmt.Sprint(value), body, 201)["id"].(string)
}
func (f *deliveryFixture) claim(rule string) {
	for range 2 {
		f.post("buyer", "coupons/"+rule+"/claim", "claim"+rule, "{}", 201)
	}
}
func TestCouponRace(t *testing.T) {
	f := promotionFixture(t)
	rule := f.rule("errand", 500)
	claim := "coupons/" + rule + "/claim"
	f.claim(rule)
	f.post("buyer", claim, "another", "{}", 409)
	f.post("runner", claim, "quota", "{}", 409)
	if len(f.rows("buyer", "/banners?campus=east")) != 1 {
		t.Fatal("轮播")
	}
	const input = `{"kind":"errand","pickup":"east-library","amountFen":500}`
	preview := func(body string) map[string]any { return f.post("buyer", "quotes", "", body, 200) }
	if preview(strings.Replace(input, "500", "499", 1))["discountFen"] != float64(0) {
		t.Fatal("门槛")
	}
	q := preview(input)
	if q["payableFen"] != float64(1) || q["discountFen"] != float64(499) {
		t.Fatal(q)
	}
	body := fmt.Sprintf(`{"quoteId":"%s","title":"代取","category":"pickup","pickup":"east-library","destination":"east-canteen","details":"测试地址","amountFen":500,"deadline":"%s"}`, q["quoteId"], time.Now().Add(time.Hour).Format(time.RFC3339))
	f.post("buyer", "errands", "short", body, 422)
	if preview(input)["quoteId"] != q["quoteId"] {
		t.Fatal("失败占券")
	}
	f.post("buyer", "wallet/topups", "deposit", `{"amountFen":1000}`, 201)
	type reply struct {
		code int
		id   string
	}
	ch := make(chan reply, 2)
	for _, key := range []string{"a", "b"} {
		go func() {
			w := businessPost(f.router, "buyer", "errands", key, body)
			var out struct {
				ID string `json:"id"`
			}
			json.Unmarshal(w.Body.Bytes(), &out)
			ch <- reply{w.Code, out.ID}
		}()
	}
	x, y := <-ch, <-ch
	if y.code == 201 {
		x, y = y, x
	}
	if x.code != 201 || y.code != 409 {
		t.Fatal(x, y)
	}
	f.check("buyer", 999, 1, 0)
	f.act("buyer", x.id, "cancel", 1, 200)
	f.check("buyer", 1000, 0, 0)
	if preview(input)["discountFen"] != float64(499) {
		t.Fatal("未退券")
	}
	mustExec(t, f.db, "UPDATE campaigns SET ends_at=now()-interval '1 hour'")
	if preview(input)["discountFen"] != float64(0) {
		t.Fatal("过期券")
	}
	f.post("buyer", "errands", "stale", body, 409)
}
func TestSubsidy(t *testing.T) {
	f := promotionFixture(t)
	f.claim(f.rule("sale", 400))
	f.claim(f.rule("skill", 200))
	f.post("buyer", "wallet/topups", "budget", `{"amountFen":4100}`, 201)
	item := f.post("seller", "posts", "book", `{"kind":"item","title":"教材","body":"无缺页","condition":"九成新","campus":"east","origin":"east-library","priceFen":3000}`, 201)
	quote := f.post("buyer", "quotes", "", fmt.Sprintf(`{"kind":"sale","id":"%s","version":1,"deliveryFen":500}`, item["id"]), 200)
	if quote["payableFen"] != float64(3100) {
		t.Fatal(quote)
	}
	sale := f.post("buyer", "sales", "buy", fmt.Sprintf(`{"quoteId":"%s","itemId":"%s","version":1,"deliveryMode":"errand","deliveryFen":500,"deadline":"2030-01-01T00:00:00Z","destination":"east-canteen","instructions":"说明"}`, quote["quoteId"], item["id"]), 201)
	if sale["discountFen"] != float64(400) || sale["frozenFen"] != float64(3100) {
		t.Fatal(sale)
	}
	child := sale["deliveryId"].(string)
	f.act("runner", child, "accept", 1, 200)
	f.act("runner", child, "pickup", 2, 200)
	f.act("runner", child, "submit", 3, 200)
	f.act("buyer", sale["orderId"].(string), "confirm", 4, 200)
	f.check("buyer", 1000, 0, 0)
	f.check("seller", 3000, 0, 3000)
	f.check("runner", 500, 0, 500)
	card := f.post("seller", "skills", "skill", `{"title":"摄影","tag":"摄影","priceFen":1200,"content":"精修","building":"east-library","slots":[{"start":"2030-01-01T01:00:00Z","end":"2030-01-01T02:00:00Z"}]}`, 201)
	q := f.post("buyer", "quotes", "", fmt.Sprintf(`{"kind":"skill","id":"%s","version":1}`, card["id"]), 200)
	id := f.post("buyer", "bookings", "book", fmt.Sprintf(`{"quoteId":"%s","skillId":"%s","version":1,"start":"2030-01-01T01:00:00Z"}`, q["quoteId"], card["id"]), 201)["id"].(string)
	f.act("seller", id, "accept", 1, 200)
	f.act("seller", id, "submit", 2, 200)
	f.act("buyer", id, "confirm", 3, 200)
	f.check("seller", 4200, 0, 4200)
	f.post("seller", "wallet/withdrawals", "withdraw", `{"amountFen":4200}`, 201)
	f.check("seller", 0, 0, 0)
	f.check("buyer", 0, 0, 0)
	mustExec(t, f.db, "INSERT INTO account_grants VALUES ('demo',1,'wallet.audit')")
	for _, order := range []string{id, child} {
		if report := requestV2(t, f.router, "/admin/reconciliations?orderId="+order, f.admin, "", 200); report["consistent"] != true {
			t.Fatal(report)
		}
	}
}

func TestCampaignStock(t *testing.T) {
	f := promotionFixture(t)
	id := f.rule("all", 300)
	path := "coupons/" + id + "/claim"
	ch := make(chan int, 2)
	for _, u := range []string{"runner", "buyer"} {
		go func() { ch <- businessPost(f.router, u, path, "last", "{}").Code }()
	}
	if x, y := <-ch, <-ch; !((x == 201 && y == 409) || (x == 409 && y == 201)) {
		t.Fatal(x, y)
	}
	f.post("buyer", "admin/banners/"+id, "bad", `{"version":1,"position":2,"enabled":false,"reason":"测试"}`, 403)
	f.post(f.admin, "admin/banners/"+id, "hide", `{"version":1,"position":2,"enabled":false,"reason":"测试"}`, 200)
	f.post(f.admin, "admin/banners/"+id, "stale", `{"version":1,"position":2,"enabled":true,"reason":"测试"}`, 409)
	if len(f.rows("buyer", "/banners?campus=east")) != 0 {
		t.Fatal("已撤下")
	}
	f.post(f.admin, "admin/banners", "activity", `{"campus":"east","title":"读书会","body":"图书馆见","scope":"activity","start":"2020-01-01T00:00:00Z","end":"2035-01-01T00:00:00Z","reason":"测试"}`, 201)
	if len(f.rows("buyer", "/banners?campus=west")) != 0 || len(f.rows("buyer", "/banners?campus=east")) != 1 {
		t.Fatal("校区切换")
	}
	requestV2(t, f.router, "/admin/subsidies", "buyer", "", 403)
}

func TestCouponDeliveryReversal(t *testing.T) {
	for _, outcome := range []string{"refund", "pay", "expire"} {
		t.Run(outcome, func(t *testing.T) {
			f := promotionFixture(t)
			mustExec(t, f.db, "INSERT INTO account_grants VALUES ('demo',1,'case.resolve')")
			f.claim(f.rule("all", 200))
			f.claim(f.rule("sale", 400))
			f.post("buyer", "wallet/topups", "budget", `{"amountFen":3100}`, 201)
			f.post("seller", "posts", "small", `{"kind":"item","title":"铅笔","body":"图书","condition":"新","campus":"east","origin":"east-library","priceFen":499}`, 201)
			if q := f.post("buyer", "quotes", "", `{"kind":"sale","id":"1","version":1,"deliveryFen":500}`, 200); q["discountFen"] != float64(0) {
				t.Fatal("运费参与门槛", q)
			}
			f.post("seller", "posts", "normal", `{"kind":"item","title":"教材","body":"图书","condition":"新","campus":"east","origin":"east-library","priceFen":3000}`, 201)
			q := f.post("buyer", "quotes", "", `{"kind":"sale","id":"2","version":1,"deliveryFen":500}`, 200)
			if q["discountFen"] != float64(400) {
				t.Fatal("没有挑选最优券", q)
			}
			body := fmt.Sprintf(`{"quoteId":"%s","itemId":"2","version":1,"deliveryMode":"errand","deliveryFen":500,"deadline":"2030-01-01T00:00:00Z","destination":"east-canteen","instructions":"说明"}`, q["quoteId"])
			f.post("buyer", "sales", "change", strings.Replace(body, "500", "501", 1), 409)
			sale := f.post("buyer", "sales", "buy", body, 201)
			child := sale["deliveryId"].(string)
			root := sale["orderId"].(string)
			if outcome == "expire" {
				mustExec(t, f.db, "UPDATE campaigns SET ends_at=now()-interval '1 minute'")
				f.act("buyer", root, "cancel", 1, 200)
				f.act("seller", root, "agree", 2, 200)
			} else {
				f.act("runner", child, "accept", 1, 200)
				f.act("runner", child, "pickup", 2, 200)
				f.act("runner", child, "appeal", 3, 200)
				c := f.rows(f.admin, "/admin/cases")[0].(map[string]any)
				if c["amountFen"] != float64(3100) {
					t.Fatal(c)
				}
				path := "admin/cases/" + c["id"].(string) + "/resolve"
				resolution := fmt.Sprintf(`{"version":4,"decision":"cancel","responsibility":"none","reason":"核实退货","returned":true,"freight":"%s"}`, outcome)
				mustExec(t, f.db, "ALTER TABLE subsidies ADD CONSTRAINT blocked CHECK(NOT reversal)")
				f.post(f.admin, path, "resolve", resolution, 500)
				f.check("buyer", 0, 3100, 0)
				if f.rows("buyer", "/coupons")[0].(map[string]any)["state"] != "used" {
					t.Fatal("冲销失败提前退券")
				}
				mustExec(t, f.db, "ALTER TABLE subsidies DROP CONSTRAINT blocked")
				for range 2 {
					f.post(f.admin, path, "resolve", resolution, 200)
				}
			}
			mustExec(t, f.db, "INSERT INTO account_grants VALUES ('demo',1,'wallet.audit')")
			if report := requestV2(t, f.router, "/admin/reconciliations?orderId="+root, f.admin, "", 200); report["consistent"] != true {
				t.Fatal(report)
			}
			logs := f.rows(f.admin, "/admin/subsidies?orderId="+root)
			if len(logs) != 2 || logs[0].(map[string]any)["reversal"] != true {
				t.Fatal(logs)
			}
			state := "available"
			if outcome == "expire" {
				state = "expired"
			}
			if f.rows("buyer", "/coupons")[0].(map[string]any)["state"] != state {
				t.Fatal("退券状态错误")
			}
			f.check("seller", 0, 0, 0)
			if outcome == "pay" {
				f.check("buyer", 2600, 0, 0)
				f.check("runner", 500, 0, 500)
			} else {
				f.check("buyer", 3100, 0, 0)
				f.check("runner", 0, 0, 0)
			}
		})
	}
}
