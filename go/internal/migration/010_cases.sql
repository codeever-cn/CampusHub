ALTER TABLE orders DROP CONSTRAINT orders_state_check;
ALTER TABLE orders ADD CONSTRAINT orders_state_check CHECK(state IN ('open','active','submitted','cancelling','completed','cancelled','expired','disputed'));
CREATE TABLE cases (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 order_id bigint NOT NULL,
 opened_by bigint NOT NULL,
 reason text NOT NULL,
 evidence_id bigint,
 created_at timestamptz NOT NULL DEFAULT now(),
 decision text CHECK(decision IN ('continue','cancel','complete')),
 explanation text,
 responsibility text CHECK(responsibility IN ('none','payer','provider','both')),
 CHECK ((decision IS NULL)=(responsibility IS NULL)),
 UNIQUE(school,order_id,id),
 resolver_id bigint,
 resolved_at timestamptz,
 FOREIGN KEY(school,order_id) REFERENCES orders(school,id),
 FOREIGN KEY(school,order_id,evidence_id) REFERENCES messages(school,order_id,id),
 FOREIGN KEY(school,opened_by) REFERENCES accounts(school,id),
 FOREIGN KEY(school,resolver_id) REFERENCES accounts(school,id),
 CHECK((decision IS NULL AND explanation IS NULL AND resolver_id IS NULL AND resolved_at IS NULL)
 OR (decision IS NOT NULL AND explanation IS NOT NULL AND resolver_id IS NOT NULL AND resolved_at IS NOT NULL))
);
CREATE TABLE case_statements (
 school varchar(32) NOT NULL,
 order_id bigint NOT NULL,
 case_id bigint NOT NULL,
 version integer NOT NULL,
 author_id bigint NOT NULL,
 note text NOT NULL,
 evidence_id bigint,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(case_id,version),
 FOREIGN KEY(school,order_id,case_id) REFERENCES cases(school,order_id,id),
 FOREIGN KEY(school,order_id,evidence_id) REFERENCES messages(school,order_id,id),
 FOREIGN KEY(school,author_id) REFERENCES accounts(school,id)
);
CREATE UNIQUE INDEX one_pending_case ON cases(order_id) WHERE decision IS NULL;
CREATE INDEX case_history ON cases(school,order_id,id DESC);
