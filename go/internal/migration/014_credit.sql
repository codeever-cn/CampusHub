CREATE TABLE credit_scores (
 school varchar(32) NOT NULL,
 account_id bigint NOT NULL,
 score integer NOT NULL DEFAULT 80 CHECK(score BETWEEN 0 AND 100),
 PRIMARY KEY(school,account_id),
 FOREIGN KEY(school,account_id) REFERENCES accounts(school,id)
);
CREATE TABLE reviews (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 order_id bigint NOT NULL,
 reviewer_id bigint NOT NULL,
 recipient_id bigint NOT NULL,
 stars integer NOT NULL CHECK(stars BETWEEN 1 AND 5),
 body text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(school,order_id,reviewer_id),
 CHECK(reviewer_id<>recipient_id),
 FOREIGN KEY(school,order_id) REFERENCES orders(school,id),
 FOREIGN KEY(school,reviewer_id) REFERENCES accounts(school,id),
 FOREIGN KEY(school,recipient_id) REFERENCES accounts(school,id)
);
CREATE TABLE credit_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 account_id bigint NOT NULL,
 order_id bigint NOT NULL,
 kind text NOT NULL CHECK(kind IN ('completion','review','violation')),
 source_id bigint NOT NULL,
 rule_version integer NOT NULL DEFAULT 1,
 previous integer NOT NULL CHECK(previous BETWEEN 0 AND 100),
 score integer NOT NULL CHECK(score BETWEEN 0 AND 100),
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(school,account_id,order_id,kind),
 FOREIGN KEY(school,account_id) REFERENCES credit_scores(school,account_id),
 FOREIGN KEY(school,order_id) REFERENCES orders(school,id)
);
CREATE INDEX credit_history ON credit_events(school,account_id,id DESC);
