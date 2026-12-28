ALTER TABLE catalog_log DROP CONSTRAINT catalog_log_kind_check;
ALTER TABLE catalog_log ADD CHECK(kind IN ('word','building','tag'));
CREATE TABLE skill_tags (
 school varchar(32) NOT NULL REFERENCES schools(code),
 name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 12),
 enabled boolean NOT NULL DEFAULT true,
 version integer NOT NULL DEFAULT 1,
 PRIMARY KEY(school,name)
);
INSERT INTO skill_tags(school,name)
 SELECT code,tag FROM schools CROSS JOIN (VALUES ('摄影'),('编程'),('设计'),('语言学习')) AS t(tag)
 WHERE code='demo';

-- 原收藏卡保留，未补齐服务详情与时段前不进入大厅。
ALTER TABLE skills ADD COLUMN version integer NOT NULL DEFAULT 1,
 ADD COLUMN content text,
 ADD COLUMN tag text,
 ADD COLUMN building text,
 ADD FOREIGN KEY(school,tag) REFERENCES skill_tags(school,name),
 ADD FOREIGN KEY(school,building) REFERENCES buildings(school,code);
CREATE INDEX skills_hall ON skills(school,active,id DESC);
CREATE TABLE skill_slots (
 school varchar(32) NOT NULL,
 skill_id bigint NOT NULL,
 starts_at timestamptz NOT NULL,
 ends_at timestamptz NOT NULL,
 PRIMARY KEY(school,skill_id,starts_at),
 FOREIGN KEY(school,skill_id) REFERENCES skills(school,id),
 CHECK(starts_at<ends_at)
);
