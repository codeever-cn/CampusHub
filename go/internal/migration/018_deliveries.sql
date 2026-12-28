-- 老商品不自动开启配送，存量线下订单保持不变。
ALTER TABLE posts ADD COLUMN origin varchar(32);
ALTER TABLE posts ADD FOREIGN KEY(school,origin) REFERENCES buildings(school,code);
ALTER TABLE posts DROP CONSTRAINT posts_check;
ALTER TABLE posts ADD CONSTRAINT post_modes CHECK (
 (kind='talk' AND price_fen=0 AND NOT meet AND NOT pickup AND origin IS NULL AND stock='available' AND campus IS NULL)
 OR (kind='item' AND price_fen>0 AND (meet OR pickup OR origin IS NOT NULL) AND campus IS NOT NULL AND title<>'' AND condition<>''));
ALTER TABLE sales DROP CONSTRAINT sales_delivery_mode_check;
ALTER TABLE sales ADD CONSTRAINT sales_delivery_mode_check CHECK(delivery_mode IN ('meet','pickup','errand'));
CREATE TABLE deliveries (
 school varchar(32) NOT NULL,
 sale_id bigint PRIMARY KEY REFERENCES sales(order_id),
 child_id bigint NOT NULL UNIQUE REFERENCES errands(id),
 goods_fen bigint NOT NULL CHECK(goods_fen>0),
 fee_fen bigint NOT NULL CHECK(fee_fen>0),
 picked_at timestamptz,
 UNIQUE(sale_id,child_id),
 CHECK(child_id<>sale_id),
 FOREIGN KEY(school,sale_id) REFERENCES orders(school,id),
 FOREIGN KEY(school,child_id) REFERENCES orders(school,id)
);

-- 案件归闲置单。指定的聊天证据只能来自该单或唯一关联的配送会话。
ALTER TABLE cases
 DROP CONSTRAINT cases_school_order_id_evidence_id_fkey,
 ADD COLUMN delivery_id bigint,
 ADD COLUMN proof_order_id bigint GENERATED ALWAYS AS (coalesce(delivery_id,order_id)) STORED,
 ADD FOREIGN KEY(order_id,delivery_id) REFERENCES deliveries(sale_id,child_id),
 ADD FOREIGN KEY(school,proof_order_id,evidence_id) REFERENCES messages(school,order_id,id);
ALTER TABLE case_statements
 DROP CONSTRAINT case_statements_school_order_id_evidence_id_fkey,
 ADD COLUMN delivery_id bigint,
 ADD COLUMN proof_order_id bigint GENERATED ALWAYS AS (coalesce(delivery_id,order_id)) STORED,
 ADD FOREIGN KEY(order_id,delivery_id) REFERENCES deliveries(sale_id,child_id),
 ADD FOREIGN KEY(school,proof_order_id,evidence_id) REFERENCES messages(school,order_id,id);
ALTER TABLE cases DROP CONSTRAINT cases_responsibility_check;
ALTER TABLE cases ADD CONSTRAINT cases_responsibility_check CHECK(responsibility IN ('none','payer','provider','both','courier'));
ALTER TABLE cases ADD COLUMN returned boolean NOT NULL DEFAULT false,
 ADD COLUMN freight text NOT NULL DEFAULT '',
 ADD CHECK ((NOT returned AND freight='') OR (returned AND decision IS NOT NULL AND decision='cancel' AND freight IN ('pay','refund')));
