-- 退役学生发码，保留签发审计和已绑定账号。
UPDATE student_activations SET code_mac=NULL,revoked_at=now() WHERE code_mac IS NOT NULL;

-- 校内管理列表与原始交易、流水、办案记录分开。每次恢复仅关闭指定的删除记录。
CREATE TABLE admin_removals (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 kind text NOT NULL CHECK (kind IN ('order','case','audit','finding','campaign','batch','post','skill','errand')),
 target_id bigint NOT NULL CHECK (target_id>0),
 actor_id bigint NOT NULL,
 reason varchar(200) NOT NULL CHECK (length(btrim(reason))>0),
 deleted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 affected integer NOT NULL DEFAULT 1 CHECK (affected>=0),
 restored_by bigint,
 restored_at timestamptz,
 restore_reason varchar(200),
 UNIQUE(school,id),
 FOREIGN KEY(school,actor_id) REFERENCES accounts(school,id),
 FOREIGN KEY(school,restored_by) REFERENCES accounts(school,id),
 CHECK (num_nonnulls(restored_at,restored_by,restore_reason) IN (0,3))
);
CREATE UNIQUE INDEX admin_removal_current ON admin_removals(school,kind,target_id) WHERE restored_at IS NULL;
CREATE INDEX admin_removal_page ON admin_removals(school,kind,id DESC) WHERE restored_at IS NULL;
CREATE VIEW admin_trash AS SELECT * FROM admin_removals WHERE restored_at IS NULL;
ALTER TABLE student_record_events ADD COLUMN removal_id bigint,
 ADD FOREIGN KEY(school,removal_id) REFERENCES admin_removals(school,id);
CREATE INDEX closed_cases ON cases(school,id DESC) WHERE resolved_at IS NOT NULL;
