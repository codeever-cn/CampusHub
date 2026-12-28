-- 仅记录核查行为和处理结论。核查页面没有改账操作。
CREATE TABLE wallet_audits(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 order_id bigint NOT NULL,
 actor_id bigint NOT NULL,
 version integer NOT NULL,
 consistent boolean NOT NULL,
 conclusion text NOT NULL DEFAULT '' CHECK(length(conclusion)<=500),
 created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(school,order_id) REFERENCES orders(school,id),
 FOREIGN KEY(school,actor_id) REFERENCES accounts(school,id)
);
CREATE INDEX audit_notes ON wallet_audits(school,order_id,id DESC) WHERE conclusion<>'';
CREATE INDEX reconciliation_ledger ON ledger(school,order_id,id) WHERE order_id IS NOT NULL;
CREATE INDEX fund_ledger ON ledger(school,fund_id);
CREATE INDEX fund_holds ON hold_parts(school,fund_id);
