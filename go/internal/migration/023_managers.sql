-- 原管理员沿用已有授权。校级账号单独初始化，禁止根据账号名自动提权。
ALTER TABLE accounts
 ADD COLUMN school_admin boolean NOT NULL DEFAULT false,
 ADD COLUMN admin_disabled boolean NOT NULL DEFAULT false,
 ADD COLUMN admin_version integer NOT NULL DEFAULT 1 CHECK(admin_version>0),
 ADD CONSTRAINT manager_role CHECK (role='admin' OR NOT (school_admin OR admin_disabled)),
 ADD CONSTRAINT active_school_admin CHECK (NOT (school_admin AND admin_disabled));
CREATE UNIQUE INDEX one_school_admin ON accounts(school) WHERE school_admin;

CREATE TABLE manager_events (
 school varchar(32) NOT NULL,
 account_id bigint NOT NULL,
 version integer NOT NULL,
 actor_id bigint NOT NULL,
 action text NOT NULL CHECK(action IN ('bootstrap','create','permissions','disable','enable','reset')),
 permissions jsonb NOT NULL,
 reason text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(school,account_id,version),
 FOREIGN KEY(school,account_id) REFERENCES accounts(school,id),
 FOREIGN KEY(school,actor_id) REFERENCES accounts(school,id)
);

-- 旧管理端会话没有管理员层级信息。仅在升级时注销，学生会话保留。
DELETE FROM sessions s USING accounts a WHERE s.account_id=a.id AND a.role='admin';
