package identity

import (
	"campushub/internal/wallet"
	"gorm.io/gorm"
	"testing"
)

func TestFunds(t *testing.T) {
	db, r, _ := campusFixture(t)
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student','a','test',now()),('demo','student','b','test',now())")
	mustExec(t, db, "INSERT INTO sessions VALUES (?,2,now()+interval '1 hour'),(?,3,now()+interval '1 hour')", digest("a"), digest("b"))
	post := func(token, path, key, body string, status int) {
		t.Helper()
		w := walletRequest(r, token, path, key, body)
		if w.Code != status {
			t.Fatalf("%s %s: %d want %d", path, key, w.Code, status)
		}
	}
	post("a", "topups", "start", `{"amountFen":800}`, 201)
	mustExec(t, db, "INSERT INTO funds(school,owner_id,source,original_fen,available_fen) VALUES ('demo',2,'income',400,400)")
	a := wallet.Owner{School: "demo", ID: 2}
	b := wallet.Owner{School: "demo", ID: 3}
	run := func(fn func(*gorm.DB) error) {
		t.Helper()
		if err := db.Transaction(fn); err != nil {
			t.Fatal(err)
		}
	}
	assertBalance := func(owner wallet.Owner, available, income, frozen int64) {
		t.Helper()
		result, err := wallet.NewService(db).Balance(t.Context(), owner)
		if err != nil || result.AvailableFen != available || result.WithdrawableFen != income || result.FrozenFen != frozen {
			t.Fatal(result, err)
		}
	}
	run(func(tx *gorm.DB) error { return wallet.Freeze(tx, a, 1, 1000) })
	assertBalance(a, 200, 200, 1000)
	post("a", "withdrawals", "no", `{"amountFen":300}`, 422)
	post("a", "refunds", "no", `{"amountFen":100,"topupId":"1"}`, 422)
	run(func(tx *gorm.DB) error { return wallet.Release(tx, a, 1, 1000) })
	if db.Transaction(func(tx *gorm.DB) error { return wallet.Release(tx, a, 1, 1000) }) == nil {
		t.Fatal("重复解冻")
	}
	assertBalance(a, 1200, 400, 0)
	for range 2 {
		post("a", "refunds", "yes", `{"amountFen":300,"topupId":"1"}`, 201)
	}
	post("a", "refunds", "yes", `{"amountFen":301,"topupId":"1"}`, 409)
	post("a", "refunds", "over", `{"amountFen":501,"topupId":"1"}`, 422)
	post("b", "refunds", "other", `{"amountFen":1,"topupId":"1"}`, 404)
	assertBalance(a, 900, 400, 0)
	post("a", "topups", "extra", `{"amountFen":100}`, 201)
	run(func(tx *gorm.DB) error { return wallet.Freeze(tx, a, 2, 1000) })
	run(func(tx *gorm.DB) error { return wallet.Settle(tx, a, b, 2, 1000) })
	if db.Transaction(func(tx *gorm.DB) error { return wallet.Settle(tx, a, b, 2, 1000) }) == nil {
		t.Fatal("重复结算")
	}
	assertBalance(a, 0, 0, 0)
	assertBalance(b, 1000, 1000, 0)
	for range 2 {
		post("b", "withdrawals", "cash", `{"amountFen":400}`, 201)
	}
	assertBalance(b, 600, 600, 0)
	ch := make(chan int, 2)
	for _, key := range []string{"w1", "w2"} {
		go func() { ch <- walletRequest(r, "b", "withdrawals", key, `{"amountFen":500}`).Code }()
	}
	if x, y := <-ch, <-ch; !((x == 201 && y == 422) || (x == 422 && y == 201)) {
		t.Fatal(x, y)
	}
	assertBalance(b, 100, 100, 0)
}
