-- 稳定的名册编号独立于学号和登录账号。迁移不删除或自动绑定旧名册。
ALTER TABLE roster
 ADD COLUMN roster_id bigint GENERATED ALWAYS AS IDENTITY,
 ADD COLUMN version integer NOT NULL DEFAULT 1 CHECK(version>0),
 ADD COLUMN enrollment_year varchar(4) NOT NULL DEFAULT '',
 ADD COLUMN name varchar(64) NOT NULL DEFAULT '',
 ADD COLUMN gender varchar(4) NOT NULL DEFAULT '',
 ADD COLUMN phone_cipher bytea,
 ADD COLUMN department varchar(64) NOT NULL DEFAULT '',
 ADD COLUMN class_name varchar(64) NOT NULL DEFAULT '',
 ADD UNIQUE(school,roster_id);

CREATE TABLE student_record_events (
 school varchar(32) NOT NULL,
 roster_id bigint NOT NULL,
 version integer NOT NULL,
 actor_id bigint NOT NULL,
 identity_changed boolean NOT NULL,
 reason varchar(200) NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(school,roster_id,version),
 FOREIGN KEY(school,roster_id) REFERENCES roster(school,roster_id),
 FOREIGN KEY(school,actor_id) REFERENCES accounts(school,id)
);
