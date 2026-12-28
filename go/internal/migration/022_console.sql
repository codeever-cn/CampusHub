-- 原活动保留展示顺序及发行条款，未选封面时沿用湖畔插画。
ALTER TABLE campaigns ADD COLUMN cover text NOT NULL DEFAULT ''
 CHECK(cover IN ('','lake','hall','delivery','clock','garden'));

CREATE TABLE publish_versions(
 school varchar(32) NOT NULL,
 kind text NOT NULL CHECK(kind IN ('errand','skill','item','talk')),
 version integer NOT NULL CHECK(version>0),
 hint text NOT NULL,
 labels jsonb NOT NULL,
 reason text NOT NULL,
 actor_id bigint NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(school,kind,version),
 FOREIGN KEY(school,actor_id) REFERENCES accounts(school,id)
);
CREATE INDEX console_order_date ON orders(school,created_at);
CREATE INDEX console_completion_date ON order_events(created_at,order_id) WHERE state='completed';
CREATE INDEX console_income_date ON ledger(school,created_at) WHERE kind='income';
