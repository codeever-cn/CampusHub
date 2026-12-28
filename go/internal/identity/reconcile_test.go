package identity

import (
	"fmt"
	"strings"
	"testing"
)

func TestReconcile(t *testing.T) {
	f := newDelivery(t)
	path := "/admin/reconciliations?orderId=" + f.child
	for _, user := range []string{"buyer", f.admin} {
		requestV2(t, f.router, path, user, "", 403)
	}
	mustExec(t, f.db, "INSERT INTO account_grants VALUES ('demo',1,'wallet.audit')")
	requestV2(t, f.router, "/admin/cases", f.admin, "", 403)
	requestV2(t, f.router, "/admin/reconciliations?orderId=-1", f.admin, "", 400)
	requestV2(t, f.router, "/admin/reconciliations?orderId=99999", f.admin, "", 404)
	report := func() map[string]any { return requestV2(t, f.router, path, f.admin, "", 200) }
	good := report()
	if good["orderId"] != f.sale || good["consistent"] != true || good["frozenFen"] != float64(3475) || len(good["sources"].([]any)) != 1 {
		t.Fatal(good)
	}
	if strings.Contains(fmt.Sprint(good), "蓝色雨伞") || strings.Contains(fmt.Sprint(good), "ownerId") {
		t.Fatal("泄露了无关资料")
	}
	mustExec(t, f.db, "UPDATE funds SET available_fen=available_fen+100,frozen_fen=frozen_fen-100 WHERE owner_id=3")
	bad := report()
	if bad["consistent"] != false || bad["sources"].([]any)[0].(map[string]any)["consistent"] != false {
		t.Fatal(bad)
	}
	if len(f.rows(f.admin, "/admin/reconciliations")) != 1 {
		t.Fatal("未登记核查记录")
	}
	body := fmt.Sprintf(`{"orderId":"%s","version":1,"conclusion":"冻结差异已移交复核"}`, f.sale)
	f.post("buyer", "admin/reconciliations", "bad", body, 403)
	f.post(f.admin, "admin/reconciliations", "write", strings.Replace(body, "{", `{"balance":0,`, 1), 400)
	f.post(f.admin, "admin/reconciliations", "stale", strings.Replace(body, `"version":1`, `"version":9`, 1), 409)
	for range 2 {
		f.post(f.admin, "admin/reconciliations", "record", body, 201)
	}
	if len(report()["notes"].([]any)) != 1 {
		t.Fatal("重复登记")
	}
	f.check("buyer", 625, 3375, 0)
	mustExec(t, f.db, "UPDATE funds SET available_fen=available_fen-100,frozen_fen=frozen_fen+100 WHERE owner_id=3")
	f.act("runner", f.child, "accept", 1, 200)
	f.act("runner", f.child, "pickup", 2, 200)
	f.act("runner", f.child, "submit", 3, 200)
	f.act("buyer", f.sale, "confirm", 4, 200)
	if done := report(); done["consistent"] != true || done["frozenFen"] != float64(0) || done["incomeFen"] != float64(3475) {
		t.Fatal(done)
	}
	mustExec(t, f.db, "DELETE FROM account_grants")
	requestV2(t, f.router, path, f.admin, "", 403)
}

func TestCheckoutRollback(t *testing.T) {
	f := promotionFixture(t)
	f.claim(f.rule("sale", 400))
	f.post("buyer", "wallet/topups", "fund", `{"amountFen":3000}`, 201)
	f.post("seller", "posts", "item", `{"kind":"item","title":"教材","body":"已使用","condition":"九成新","campus":"east","meet":true,"priceFen":3000}`, 201)
	q := f.post("buyer", "quotes", "", `{"kind":"sale","id":"1","version":1}`, 200)
	body := fmt.Sprintf(`{"quoteId":"%s","itemId":"1","version":1,"deliveryMode":"meet"}`, q["quoteId"])
	for _, fault := range []struct{ table, check string }{
		{"sales", "item_id<>1"}, {"subsidies", "amount_fen<>400"}, {"ledger", "kind<>'freeze'"},
	} {
		mustExec(t, f.db, "ALTER TABLE "+fault.table+" ADD CONSTRAINT inject_failure CHECK("+fault.check+")")
		f.post("buyer", "sales", "purchase", body, 500)
		f.check("buyer", 3000, 0, 0)
		if f.rows("buyer", "/posts")[0].(map[string]any)["stock"] != "available" || len(f.rows("buyer", "/orders")) != 0 ||
			f.rows("buyer", "/coupons")[0].(map[string]any)["state"] != "available" {
			t.Fatal("提交中断残留状态", fault.table)
		}
		mustExec(t, f.db, "ALTER TABLE "+fault.table+" DROP CONSTRAINT inject_failure")
	}
	root := f.post("buyer", "sales", "purchase", body, 201)["orderId"].(string)
	f.act("seller", root, "submit", 1, 200)
	f.act("buyer", root, "confirm", 2, 200)
	var initial, replayed string
	const snapshot = "SELECT jsonb_agg(to_jsonb(l) ORDER BY id)::text FROM ledger l WHERE school='demo'"
	if err := f.db.Raw(snapshot).Scan(&initial).Error; err != nil {
		t.Fatal(err)
	}
	for range 10 {
		if f.post("buyer", "sales", "purchase", body, 201)["orderId"] != root {
			t.Fatal("重复生成订单")
		}
		f.act("buyer", root, "confirm", 2, 200)
	}
	if err := f.db.Raw(snapshot).Scan(&replayed).Error; err != nil || replayed != initial {
		t.Fatal("重放改变流水", err)
	}
	f.check("buyer", 400, 0, 0)
	f.check("seller", 3000, 0, 3000)
}
