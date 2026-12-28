-- 只撤销仍处于初始密码状态的学生登录资格。保留账号主键、业务对象和管理员会话。
DELETE FROM sessions s USING accounts a
 WHERE s.account_id=a.id AND a.role='student' AND a.must_change_password;
UPDATE roster r SET account_id=NULL,version=r.version+1 FROM accounts a
 WHERE r.account_id=a.id AND a.school=r.school AND a.role='student' AND a.must_change_password;
UPDATE accounts SET verified_at=NULL,password_hash='!activation-required'
 WHERE role='student' AND must_change_password;

CREATE TABLE student_activations (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 roster_id bigint NOT NULL,
 roster_version integer NOT NULL CHECK(roster_version>0),
 actor_id bigint NOT NULL,
 request_id text NOT NULL,
 code_mac text,
 issued_at timestamptz NOT NULL DEFAULT now(),
 expires_at timestamptz NOT NULL,
 used_at timestamptz,
 revoked_at timestamptz,
 FOREIGN KEY(school,actor_id) REFERENCES accounts(school,id),
 FOREIGN KEY(school,roster_id) REFERENCES roster(school,roster_id),
 CHECK ((code_mac IS NOT NULL AND used_at IS NULL AND revoked_at IS NULL)
     OR (code_mac IS NULL AND num_nonnulls(used_at,revoked_at)=1))
);
CREATE UNIQUE INDEX activation_current ON student_activations(school,roster_id) WHERE code_mac IS NOT NULL;
CREATE INDEX activation_audit ON student_activations(school,issued_at DESC,actor_id,request_id);
