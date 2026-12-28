CREATE TABLE wallet_holds (
 school varchar(32) NOT NULL,
 order_id bigint NOT NULL CHECK(order_id>0),
 owner_id bigint NOT NULL,
 state text NOT NULL CHECK(state IN ('held','released','settled')),
 PRIMARY KEY(school,order_id),
 UNIQUE(school,owner_id,order_id),
 FOREIGN KEY(school,owner_id) REFERENCES wallets(school,owner_id)
);
CREATE TABLE hold_parts (
 school varchar(32) NOT NULL,
 order_id bigint NOT NULL,
 owner_id bigint NOT NULL,
 fund_id bigint NOT NULL,
 amount_fen bigint NOT NULL CHECK(amount_fen>0),
 PRIMARY KEY(school,order_id,fund_id),
 FOREIGN KEY(school,owner_id,order_id) REFERENCES wallet_holds(school,owner_id,order_id),
 FOREIGN KEY(school,owner_id,fund_id) REFERENCES funds(school,owner_id,id)
);
ALTER TABLE ledger ADD COLUMN order_id bigint,
 ADD COLUMN frozen_delta_fen bigint NOT NULL DEFAULT 0,
 ADD FOREIGN KEY(school,order_id) REFERENCES wallet_holds(school,order_id);
