package identity

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestItemRace(t *testing.T) {
	db, r, admin := campusFixture(t)
	for i := 0; i < 3; i++ {
		token := fmt.Sprintf("u%d", i)
		mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student',?,'dummy',now())", token)
		mustExec(t, db, "INSERT INTO sessions VALUES (?,?::int+2,now()+interval '1 hour')", digest(token), i)
	}
	post := func(actor, path, key, body string, status int) map[string]any {
		t.Helper()
		w := businessPost(r, actor, path, key, body)
		if w.Code != status {
			t.Fatalf("%s %s got %d want %d", path, key, w.Code, status)
		}
		var data map[string]any
		json.Unmarshal(w.Body.Bytes(), &data)
		return data
	}
	list := func(query string) []any { return requestV2(t, r, "/posts"+query, "u1", "", 200)["items"].([]any) }
	const talk = `{"kind":"talk","body":"今天的晚霞很好看"}`
	for range 2 {
		post("u0", "posts", "talk", talk, 201)
	}
	if len(list("?kind=talk")) != 1 || len(requestV2(t, r, "/orders", "u0", "", 200)["items"].([]any)) != 0 {
		t.Fatal("吐槽不应创建订单")
	}
	post("u1", "posts/1/hide", "wrong", `{"version":1}`, 404)
	post("u0", "posts/1/hide", "hide", `{"version":1}`, 200)
	if len(list("")) != 0 {
		t.Fatal("撤下后仍可见")
	}
	const item = `{"kind":"item","title":"旧教材","body":"没有缺页","condition":"九成新","priceFen":3000,"campus":"east","meet":true,"pickup":true}`
	post("u0", "posts", "invalid", strings.Replace(item, "east", "other", 1), 400)
	post("u0", "posts", "invalid2", strings.Replace(item, "3000", "0", 1), 400)
	publish := func(key string) string { return post("u0", "posts", key, item, 201)["id"].(string) }
	buy := func(id, mode string) string {
		return `{"itemId":"` + id + `","version":1,"deliveryMode":"` + mode + `"}`
	}
	id := publish("item")
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('second','student','foreigner','dummy',now())")
	mustExec(t, db, "INSERT INTO posts(school,author_id,kind,body) VALUES ('second',5,'talk','外校')")
	if len(list("")) != 1 {
		t.Fatal("串校")
	}
	post("u1", "sales", "other", buy("3", "meet"), 404)
	post("u0", "sales", "self", buy(id, "meet"), 403)
	post("u1", "sales", "poor", buy(id, "meet"), 422)
	for _, actor := range []string{"u1", "u2"} {
		post(actor, "wallet/topups", "money", `{"amountFen":6000}`, 201)
	}
	type result struct {
		actor string
		code  int
	}
	ch := make(chan result, 2)
	for _, actor := range []string{"u1", "u2"} {
		go func() { ch <- result{actor, businessPost(r, actor, "sales", "race", buy(id, "meet")).Code} }()
	}
	win, lose := <-ch, <-ch
	if win.code != 201 {
		win, lose = lose, win
	}
	if win.code != 201 || lose.code != 409 {
		t.Fatal(win, lose)
	}
	balance := func(user, key string) float64 { return requestV2(t, r, "/wallet", user, "", 200)[key].(float64) }
	if balance(lose.actor, "availableFen") != 6000 || balance(win.actor, "frozenFen") != 3000 {
		t.Fatal("抢购扣款错误")
	}
	finish := func(actor, mode, key string, sale map[string]any) {
		t.Helper()
		if sale["goodsFen"] != float64(3000) || sale["deliveryFen"] != float64(0) || sale["frozenFen"] != float64(3000) {
			t.Fatal(sale)
		}
		orderID := sale["orderId"].(string)
		path := "orders/" + orderID + "/actions"
		post(actor, path, "fake"+key, `{"action":"submit","version":1,"note":"代交付"}`, 403)
		post("u0", path, "send"+key, `{"action":"submit","version":1,"note":"书已交接"}`, 200)
		post("u0", path, "fake"+key, `{"action":"confirm","version":2}`, 403)
		for range 2 {
			post(actor, path, "confirm"+key, `{"action":"confirm","version":2}`, 200)
		}
		rows := requestV2(t, r, "/orders?id="+orderID, actor, "", 200)["items"].([]any)
		if len(rows) != 1 || rows[0].(map[string]any)["deliveryMode"] != mode || rows[0].(map[string]any)["canReview"] != true {
			t.Fatal(rows)
		}
		post(actor, "orders/"+orderID+"/reviews", "review"+key, `{"stars":5}`, 201)
	}
	finish(win.actor, "meet", "first", post(win.actor, "sales", "race", buy(id, "meet"), 201))
	finish(lose.actor, "pickup", "second", post(lose.actor, "sales", "pickup", buy(publish("second"), "pickup"), 201))
	if balance("u0", "withdrawableFen") != 6000 {
		t.Fatal("卖家收入错误")
	}
	var total int64
	if err := db.Raw("SELECT count(*) FROM orders").Scan(&total).Error; err != nil || total != 2 {
		t.Fatal("不应创建配送单", total, err)
	}
	requestV2(t, r, "/admin/posts", admin, "", 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'content.moderate')")
	target := publish("moderate")
	post(admin, "admin/posts", "hide", `{"id":"`+target+`","version":1,"reason":"违规内容"}`, 200)
	if len(list("?id="+target)) != 0 {
		t.Fatal("违规内容未隐藏")
	}
	for i := 0; i < 3; i++ {
		id := publish(fmt.Sprint("test", i))
		receipt := post("u1", "sales", "purchase"+id, buy(id, "pickup"), 201)
		orderID := receipt["orderId"].(string)
		path := "orders/" + orderID + "/actions"
		post("u1", path, "ask"+id, `{"action":"cancel","version":1}`, 200)
		if balance("u1", "frozenFen") != 3000 {
			t.Fatal("单方操作解冻")
		}
		post("u1", path, "self"+id, `{"action":"agree","version":2}`, 403)
		if i == 0 {
			post("u0", "posts/"+id+"/hide", "hidden"+id, `{"version":2}`, 200)
			post("u0", path, "agree"+id, `{"action":"agree","version":2}`, 200)
			if len(list("?id="+id)) != 0 {
				t.Fatal("自动上架")
			}
		} else if i == 1 {
			post("u0", path, "agree"+id, `{"action":"agree","version":2}`, 200)
			if list("?id=" + id)[0].(map[string]any)["stock"] != "available" {
				t.Fatal("库存未释放")
			}
		} else {
			removal := `{"id":"` + id + `","version":2,"reason":"校方核查"}`
			mustExec(t, db, "ALTER TABLE cases ADD CHECK(reason<>'校方核查') NOT VALID")
			post(admin, "admin/posts", "review", removal, 500)
			if len(list("?id="+id)) != 1 {
				t.Fatal("核查失败后未回滚")
			}
			mustExec(t, db, "ALTER TABLE cases DROP CONSTRAINT cases_reason_check")
			for range 2 {
				post(admin, "admin/posts", "review", removal, 200)
			}
			if balance("u1", "frozenFen") != 3000 || len(list("?id="+id)) != 0 {
				t.Fatal("下架核查资金错误")
			}
			post("u0", path, "paused", `{"action":"agree","version":3}`, 409)
			post("u0", path, "submit", `{"action":"submit","version":3,"note":"交接"}`, 409)
			mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'case.resolve')")
			cases := requestV2(t, r, "/admin/cases", admin, "", 200)["items"].([]any)
			if len(cases) != 1 || cases[0].(map[string]any)["kind"] != "sale" {
				t.Fatal(cases)
			}
			resolve := "admin/cases/" + cases[0].(map[string]any)["id"].(string) + "/resolve"
			post(admin, resolve, "invalid", `{"version":3,"decision":"complete","responsibility":"none","reason":"核实"}`, 403)
			post(admin, resolve, "release", `{"version":3,"decision":"cancel","responsibility":"none","reason":"核实"}`, 200)
			if len(list("?id="+id)) != 0 {
				t.Fatal("校方撤下商品自动上架")
			}
		}
		if balance("u1", "availableFen") != 3000 || balance("u1", "frozenFen") != 0 {
			t.Fatal("取消资金未恢复")
		}
	}
}
