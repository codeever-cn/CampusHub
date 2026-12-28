ALTER TABLE accounts ADD COLUMN restriction_version integer NOT NULL DEFAULT 1;
CREATE TABLE restriction_log (
 school varchar(32) NOT NULL,
 account_id bigint NOT NULL,
 version integer NOT NULL,
 actor_id bigint NOT NULL,
 reason text NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500),
 previous_until timestamptz,
 restricted_until timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(school,account_id,version),
 FOREIGN KEY(school,account_id) REFERENCES accounts(school,id),
 FOREIGN KEY(school,actor_id) REFERENCES accounts(school,id)
);
CREATE TABLE moderation_log (
 school varchar(32) NOT NULL,
 order_id bigint NOT NULL,
 version integer NOT NULL,
 actor_id bigint NOT NULL,
 reason text NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500),
 previous_state text NOT NULL,
 state text NOT NULL CHECK(state IN ('cancelled','disputed')),
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(school,order_id,version),
 FOREIGN KEY(school,order_id) REFERENCES orders(school,id),
 FOREIGN KEY(school,actor_id) REFERENCES accounts(school,id)
);
