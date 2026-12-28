package identity

import (
	"testing"

	"campushub/internal/wallet"
	"gorm.io/gorm"
)

func TestWalletJourney(t *testing.T) {
	db, r, _ := campusFixture(t)
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student','a','test',now()),('demo','student','b','test',now())")
	mustExec(t, db, "INSERT INTO sessions VALUES (?,2,now()+interval '1 hour'),(?,3,now()+interval '1 hour')", digest("a"), digest("b"))
	a, b := wallet.Owner{School: "demo", ID: 2}, wallet.Owner{School: "demo", ID: 3}
	if w := walletRequest(r, "a", "topups", "1", `{"amountFen":2000}`); w.Code != 201 {
		t.Fatal(w.Code)
	}
	if err := db.Transaction(func(tx *gorm.DB) error { return wallet.Freeze(tx, a, 4, 800) }); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error { return wallet.Freeze(tx, a, 5, 1300) }); err != wallet.ErrLimit {
		t.Fatal(err)
	}
	mustExec(t, db, "ALTER TABLE ledger ADD CONSTRAINT fail_income CHECK (kind<>'income')")
	settle := func(tx *gorm.DB) error { return wallet.Settle(tx, a, b, 4, 800) }
	if db.Transaction(settle) == nil {
		t.Fatal("故障未触发")
	}
	if requestV2(t, r, "/wallet", "a", "", 200)["frozenFen"] != float64(800) {
		t.Fatal("结算失败丢失冻结款")
	}
	mustExec(t, db, "ALTER TABLE ledger DROP CONSTRAINT fail_income")
	if err := db.Transaction(settle); err != nil {
		t.Fatal(err)
	}
	if w := walletRequest(r, "b", "withdrawals", "2", `{"amountFen":300}`); w.Code != 201 {
		t.Fatal(w.Code)
	}
	if w := walletRequest(r, "a", "refunds", "3", `{"amountFen":200,"topupId":"1"}`); w.Code != 201 {
		t.Fatal(w.Code)
	}
	for token, want := range map[string]float64{"a": 1000, "b": 500} {
		result := requestV2(t, r, "/wallet", token, "", 200)
		if result["availableFen"] != want || result["frozenFen"] != float64(0) {
			t.Fatal(result)
		}
	}
	entries := requestV2(t, r, "/wallet/entries?kind=topup", "a", "", 200)["items"].([]any)
	if entries[0].(map[string]any)["refundableFen"] != float64(1000) {
		t.Fatal(entries)
	}
}
