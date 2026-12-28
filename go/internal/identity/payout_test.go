package identity

import (
	"campushub/internal/wallet"
	"gorm.io/gorm"
	"testing"
)

func TestWalletSplit(t *testing.T) {
	db, _, _ := campusFixture(t)
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student','buyer','dummy',now()),('demo','student','seller','dummy',now()),('demo','student','runner','dummy',now())")
	payer := wallet.Owner{School: "demo", ID: 2}
	seller := wallet.Owner{School: "demo", ID: 3}
	courier := wallet.Owner{School: "demo", ID: 4}
	service := wallet.NewService(db)
	for _, key := range []string{"a", "b"} {
		if _, err := service.Topup(t.Context(), payer, key, 1800); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Transaction(func(tx *gorm.DB) error { return wallet.Freeze(tx, payer, 9, 3500) }); err != nil {
		t.Fatal(err)
	}
	check := func(o wallet.Owner, available, frozen, income int64) {
		t.Helper()
		b, err := service.Balance(t.Context(), o)
		if err != nil || b.AvailableFen != available || b.FrozenFen != frozen || b.WithdrawableFen != income {
			t.Fatal(o, b, err)
		}
	}
	pay := func(a, b wallet.Owner, x, y int64) error {
		return db.Transaction(func(tx *gorm.DB) error {
			return wallet.Split(tx, payer, 9, 3500, wallet.Payout{Owner: a, AmountFen: x}, wallet.Payout{Owner: b, AmountFen: y})
		})
	}
	if pay(seller, courier, 3000, 499) == nil || pay(seller, seller, 3000, 500) == nil || pay(payer, courier, 3000, 500) == nil || pay(seller, wallet.Owner{School: "second", ID: 4}, 3000, 500) == nil {
		t.Fatal("非法分账")
	}
	mustExec(t, db, "ALTER TABLE ledger ADD CONSTRAINT block_income CHECK(kind<>'income' OR owner_id<>4)")
	if pay(seller, courier, 3000, 500) == nil {
		t.Fatal("第二笔应失败")
	}
	check(payer, 100, 3500, 0)
	check(seller, 0, 0, 0)
	check(courier, 0, 0, 0)
	mustExec(t, db, "ALTER TABLE ledger DROP CONSTRAINT block_income")
	if err := pay(seller, courier, 3000, 500); err != nil {
		t.Fatal(err)
	}
	if pay(seller, courier, 3000, 500) != wallet.ErrHold {
		t.Fatal("重复分账")
	}
	check(payer, 100, 0, 0)
	check(seller, 3000, 0, 3000)
	check(courier, 500, 0, 500)
}

func TestFreightSources(t *testing.T) {
	db, _, _ := campusFixture(t)
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student','owner','dummy',now()),('demo','student','buyer','dummy',now()),('demo','student','runner','dummy',now())")
	owner := wallet.Owner{School: "demo", ID: 2}
	buyer := wallet.Owner{School: "demo", ID: 3}
	runner := wallet.Owner{School: "demo", ID: 4}
	svc := wallet.NewService(db)
	if _, err := svc.Topup(t.Context(), owner, "income", 3000); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := wallet.Freeze(tx, owner, 1, 3000); err != nil {
			return err
		}
		return wallet.Settle(tx, owner, buyer, 1, 3000)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Topup(t.Context(), buyer, "recharge", 1000); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := wallet.Freeze(tx, buyer, 2, 3500); err != nil {
			return err
		}
		return wallet.PayFreight(tx, buyer, 2, 3500, wallet.Payout{Owner: runner, AmountFen: 500})
	}); err != nil {
		t.Fatal(err)
	}
	b, err := svc.Balance(t.Context(), buyer)
	if err != nil || b.AvailableFen != 3500 || b.WithdrawableFen != 3000 || b.FrozenFen != 0 {
		t.Fatal(b, err)
	}
}
