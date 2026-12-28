-- 只有原始资料与核验记录一致时才能补录旧行，迁移不猜测旧号码。
ALTER TABLE roster ADD COLUMN document_cipher bytea;

CREATE TABLE student_document_views (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 roster_id bigint NOT NULL,
 version integer NOT NULL CHECK(version>0),
 actor_id bigint NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(school,roster_id) REFERENCES roster(school,roster_id),
 FOREIGN KEY(school,actor_id) REFERENCES accounts(school,id)
);
CREATE INDEX student_document_views_recent ON student_document_views(school,created_at DESC);
