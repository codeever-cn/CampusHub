ALTER TABLE skills ADD COLUMN locked boolean NOT NULL DEFAULT false,
 ADD CHECK(NOT locked OR NOT active);
CREATE TABLE skill_moderations (
 released boolean NOT NULL,
 school varchar(32) NOT NULL,
 skill_id bigint NOT NULL,
 version integer NOT NULL,
 actor_id bigint NOT NULL,
 reason text NOT NULL CHECK(length(trim(reason)) BETWEEN 1 AND 500),
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(school,skill_id,version),
 FOREIGN KEY(school,skill_id) REFERENCES skills(school,id),
 FOREIGN KEY(school,actor_id) REFERENCES accounts(school,id)
);
