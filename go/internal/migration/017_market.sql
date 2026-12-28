CREATE TABLE posts (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 author_id bigint NOT NULL,
 kind text NOT NULL CHECK(kind IN ('talk','item')),
 body text NOT NULL CHECK(length(trim(body)) BETWEEN 1 AND 1000),
 title text NOT NULL DEFAULT '',
 condition text NOT NULL DEFAULT '',
 campus varchar(32),
 price_fen bigint NOT NULL DEFAULT 0,
 meet boolean NOT NULL DEFAULT false,
 pickup boolean NOT NULL DEFAULT false,
 stock text NOT NULL DEFAULT 'available' CHECK(stock IN ('available','reserved','sold')),
 visible boolean NOT NULL DEFAULT true,
 version integer NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(school,id),
 FOREIGN KEY(school,author_id) REFERENCES accounts(school,id),
 FOREIGN KEY(school,campus) REFERENCES campuses(school,code),
 CHECK((kind='talk' AND price_fen=0 AND NOT meet AND NOT pickup AND stock='available' AND campus IS NULL)
 OR (kind='item' AND price_fen>0 AND (meet OR pickup) AND campus IS NOT NULL AND title<>'' AND condition<>''))
);
CREATE INDEX post_feed ON posts(school,kind,id DESC) WHERE visible;
CREATE INDEX author_feed ON posts(school,author_id,id DESC);

-- 线下交易下单即履约，无待接单截止时间。
ALTER TABLE orders ALTER COLUMN deadline DROP NOT NULL;
ALTER TABLE orders ADD CHECK(state<>'open' OR deadline IS NOT NULL);
CREATE TABLE sales (
 school varchar(32) NOT NULL,
 order_id bigint PRIMARY KEY,
 item_id bigint NOT NULL,
 delivery_mode text NOT NULL CHECK(delivery_mode IN ('meet','pickup')),
 title text NOT NULL,
 details text NOT NULL,
 place text NOT NULL,
 note text NOT NULL DEFAULT '',
 FOREIGN KEY(school,order_id) REFERENCES orders(school,id),
 FOREIGN KEY(school,item_id) REFERENCES posts(school,id)
);
CREATE INDEX sale_history ON sales(school,item_id,order_id DESC);
CREATE TABLE post_removals (
 school varchar(32) NOT NULL,
 post_id bigint NOT NULL,
 actor_id bigint NOT NULL,
 version integer NOT NULL,
 reason text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(school,post_id),
 FOREIGN KEY(school,post_id) REFERENCES posts(school,id),
 FOREIGN KEY(school,actor_id) REFERENCES accounts(school,id)
);
CREATE OR REPLACE VIEW service_titles AS
 SELECT school,id,title,'errand' AS kind FROM errands
 UNION ALL SELECT school,order_id,title,'skill' FROM bookings
 UNION ALL SELECT school,order_id,title,'sale' FROM sales;
