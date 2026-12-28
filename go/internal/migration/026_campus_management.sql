-- 校区编码是楼栋、活动与闲置商品的引用键。改名、停用不更改这些关联。
ALTER TABLE campuses ADD COLUMN version integer NOT NULL DEFAULT 1 CHECK (version > 0);
ALTER TABLE catalog_log DROP CONSTRAINT catalog_log_kind_check;
ALTER TABLE catalog_log ADD CHECK (kind IN ('word','building','tag','campus'));
