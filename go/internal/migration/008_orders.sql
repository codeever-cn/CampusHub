CREATE TABLE orders (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 payer_id bigint NOT NULL,
 provider_id bigint,
 state text NOT NULL DEFAULT 'open' CHECK(state IN ('open','active','submitted','cancelling','completed','cancelled','expired')),
 version integer NOT NULL DEFAULT 1,
 resume_state text NOT NULL DEFAULT '',
 cancel_by bigint,
 deadline timestamptz NOT NULL,
 amount_fen bigint NOT NULL CHECK(amount_fen>0),
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(school,id),
 CHECK(provider_id IS DISTINCT FROM payer_id),
 FOREIGN KEY(school,payer_id) REFERENCES accounts(school,id),
 FOREIGN KEY(school,provider_id) REFERENCES accounts(school,id)
);
CREATE INDEX open_orders ON orders(school,deadline) WHERE state='open';
CREATE TABLE reconciliation_cases (
 school varchar(32) NOT NULL,
 order_id bigint NOT NULL,
 detected_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(school,order_id),
 FOREIGN KEY(school,order_id) REFERENCES orders(school,id)
);
CREATE INDEX payer_orders ON orders(school,payer_id,id DESC);
CREATE INDEX provider_orders ON orders(school,provider_id,id DESC);
CREATE TABLE errands (
 id bigint PRIMARY KEY,
 school varchar(32) NOT NULL,
 title text NOT NULL,
 category text NOT NULL,
 pickup text NOT NULL,
 destination text NOT NULL,
 details text NOT NULL,
 note text NOT NULL DEFAULT '',
 FOREIGN KEY(school,id) REFERENCES orders(school,id),
 FOREIGN KEY(school,pickup) REFERENCES buildings(school,code),
 FOREIGN KEY(school,destination) REFERENCES buildings(school,code)
);
CREATE TABLE order_events (
 order_id bigint NOT NULL REFERENCES orders(id),
 version integer NOT NULL,
 actor_id bigint REFERENCES accounts(id),
 state text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(order_id,version)
);
