-- 已关联楼栋及技能标签保留原主键。删除强制停用，以便已有业务查询继续使用原名称。
ALTER TABLE buildings ADD COLUMN deleted_at timestamptz, ADD CHECK (deleted_at IS NULL OR NOT enabled);
ALTER TABLE skill_tags ADD COLUMN deleted_at timestamptz, ADD CHECK (deleted_at IS NULL OR NOT enabled);
ALTER TABLE filter_words ADD COLUMN deleted_at timestamptz, ADD CHECK (deleted_at IS NULL OR NOT enabled);

ALTER TABLE catalog_log DROP CONSTRAINT catalog_log_check;
ALTER TABLE catalog_log ADD CONSTRAINT catalog_log_deleted_check
 CHECK (NOT deleted OR (previous IS NOT NULL AND NOT enabled));
CREATE INDEX catalog_building_versions ON catalog_log(school,target,version DESC) WHERE kind='building';
