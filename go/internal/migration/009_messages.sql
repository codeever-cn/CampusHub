-- 已接单订单即会话，双方身份始终从订单读取，兼容已有成交记录。
CREATE TABLE messages (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 order_id bigint NOT NULL,
 sender_id bigint NOT NULL,
 client_msg_id varchar(96) NOT NULL,
 body text NOT NULL CHECK(length(body) BETWEEN 1 AND 500),
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(school,sender_id,client_msg_id),
 UNIQUE(school,order_id,id),
 FOREIGN KEY(school,order_id) REFERENCES orders(school,id),
 FOREIGN KEY(school,sender_id) REFERENCES accounts(school,id)
);
CREATE TABLE message_reads (
 school varchar(32) NOT NULL,
 order_id bigint NOT NULL,
 account_id bigint NOT NULL,
 message_id bigint NOT NULL,
 PRIMARY KEY(school,order_id,account_id),
 FOREIGN KEY(school,order_id,message_id) REFERENCES messages(school,order_id,id),
 FOREIGN KEY(school,account_id) REFERENCES accounts(school,id)
);
CREATE TABLE filter_words (
 school varchar(32) NOT NULL REFERENCES schools(code),
 word text NOT NULL CHECK(length(trim(word))>0),
 PRIMARY KEY(school,word)
);
CREATE TABLE notifications (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 account_id bigint NOT NULL,
 event_key text NOT NULL,
 kind text NOT NULL,
 target text NOT NULL,
 target_id bigint NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 read_at timestamptz,
 UNIQUE(school,account_id,event_key),
 FOREIGN KEY(school,account_id) REFERENCES accounts(school,id)
);
CREATE INDEX notifications_owner ON notifications(school,account_id,id DESC);
