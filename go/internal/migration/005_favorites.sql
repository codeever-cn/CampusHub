-- 收藏仅引用技能卡的基础信息，预约与排期由技能业务后续迁移扩展。
CREATE TABLE skills (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    school varchar(32) NOT NULL,
    provider_id bigint NOT NULL,
    title text NOT NULL,
    price_fen bigint NOT NULL CHECK (price_fen > 0),
    active boolean NOT NULL DEFAULT true,
    UNIQUE(school,id),
    FOREIGN KEY (school,provider_id) REFERENCES accounts(school,id)
);
CREATE TABLE favorites (
    school varchar(32) NOT NULL,
    owner_id bigint NOT NULL,
    skill_id bigint NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (school,owner_id,skill_id),
    FOREIGN KEY (school,owner_id) REFERENCES accounts(school,id),
    FOREIGN KEY (school,skill_id) REFERENCES skills(school,id)
);
