-- 名册、普通管理员进入回收站后继续保留引用和原有唯一约束。
ALTER TABLE roster
 ADD COLUMN deleted_at timestamptz,
 ADD CHECK (deleted_at IS NULL OR account_id IS NULL);
ALTER TABLE student_record_events
 ADD COLUMN action text NOT NULL DEFAULT 'edit' CHECK(action IN ('create','edit','delete','restore'));

ALTER TABLE accounts
 ADD COLUMN admin_deleted_at timestamptz,
 ADD CHECK (admin_deleted_at IS NULL OR (role='admin' AND NOT school_admin));
ALTER TABLE manager_events DROP CONSTRAINT manager_events_action_check;
ALTER TABLE manager_events ADD CHECK (action IN ('bootstrap','create','permissions','disable','enable','reset','delete','restore'));

-- 校区只删除无引用的记录，删除事件不随主记录消失。
ALTER TABLE catalog_log ADD COLUMN deleted boolean NOT NULL DEFAULT false CHECK (NOT deleted OR kind='campus');
CREATE INDEX catalog_campus_versions ON catalog_log(school,target,version DESC) WHERE kind='campus';
