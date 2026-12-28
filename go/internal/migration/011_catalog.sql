ALTER TABLE buildings ADD COLUMN version integer NOT NULL DEFAULT 1;
ALTER TABLE filter_words ADD COLUMN enabled boolean NOT NULL DEFAULT true;
ALTER TABLE filter_words ADD COLUMN version integer NOT NULL DEFAULT 1;
CREATE TABLE catalog_log (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 actor_id bigint NOT NULL,
 kind text NOT NULL CHECK(kind IN ('word','building')),
 target text NOT NULL,
 name text NOT NULL,
 reason text NOT NULL,
 previous boolean,
 enabled boolean NOT NULL,
 version integer NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(school,actor_id) REFERENCES accounts(school,id)
);
CREATE INDEX catalog_history ON catalog_log(school,id DESC);
