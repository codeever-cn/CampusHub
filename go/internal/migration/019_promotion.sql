-- 轮播规则发行后保留原面额、范围与期限。上下架只改变展示和新领取。
CREATE TABLE campaigns(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 campus varchar(32) NOT NULL,
 title text NOT NULL,
 body text NOT NULL,
 scope text NOT NULL CHECK (scope IN ('activity','all','sale','skill','errand')),
 position integer NOT NULL CHECK(position>=0),
 starts_at timestamptz NOT NULL,
 ends_at timestamptz NOT NULL,
 threshold_fen bigint NOT NULL CHECK(threshold_fen>=0),
 value_fen bigint NOT NULL,
 quota integer NOT NULL,
 per_user integer NOT NULL,
 enabled boolean NOT NULL DEFAULT true,
 version integer NOT NULL DEFAULT 1,
 CHECK(starts_at<ends_at),
 CHECK((scope='activity' AND quota=0 AND per_user=0 AND value_fen=0 AND threshold_fen=0)
 OR (scope<>'activity' AND value_fen>0 AND quota>=per_user AND per_user>0)),
 UNIQUE(school,id),
 FOREIGN KEY(school,campus) REFERENCES campuses(school,code)
);
CREATE INDEX campus_banners ON campaigns(school,campus,position,id);
CREATE TABLE campaign_events(
 school varchar(32) NOT NULL,
 campaign_id bigint NOT NULL,
 actor_id bigint NOT NULL,
 version integer NOT NULL,
 position integer NOT NULL,
 enabled boolean NOT NULL,
 reason text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(campaign_id,version),
 FOREIGN KEY(school,campaign_id) REFERENCES campaigns(school,id),
 FOREIGN KEY(school,actor_id) REFERENCES accounts(school,id)
);
CREATE TABLE coupons(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 campaign_id bigint NOT NULL,
 owner_id bigint NOT NULL,
 order_id bigint UNIQUE,
 claimed_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(school,id,owner_id),
 FOREIGN KEY(school,owner_id) REFERENCES accounts(school,id),
 FOREIGN KEY(school,campaign_id) REFERENCES campaigns(school,id),
 FOREIGN KEY(school,order_id) REFERENCES orders(school,id)
);
CREATE INDEX campaign_claims ON coupons(campaign_id,owner_id);
CREATE INDEX owner_coupons ON coupons(school,owner_id,id);
-- 核销、冲销各追加一条。即使已退券再次核销，原订单仍可追溯。
CREATE TABLE subsidies(
 school varchar(32) NOT NULL,
 order_id bigint NOT NULL,
 coupon_id bigint NOT NULL,
 owner_id bigint NOT NULL,
 reversal boolean NOT NULL,
 amount_fen bigint NOT NULL CHECK(amount_fen>0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(order_id,reversal),
 FOREIGN KEY(school,order_id) REFERENCES orders(school,id),
 FOREIGN KEY(school,coupon_id,owner_id) REFERENCES coupons(school,id,owner_id)
);
