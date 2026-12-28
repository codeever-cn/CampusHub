CREATE TABLE import_batches (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school varchar(32) NOT NULL,
 operator_id bigint NOT NULL,
 fingerprint text NOT NULL,
 key_check text NOT NULL,
 row_count integer NOT NULL CHECK (row_count>0),
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(school,id),
 UNIQUE(school,fingerprint),
 FOREIGN KEY(school,operator_id) REFERENCES accounts(school,id)
);

CREATE TABLE roster (
 school varchar(32) NOT NULL,
 number varchar(32) NOT NULL,
 digest text NOT NULL,
 document_digest text NOT NULL,
 key_version smallint NOT NULL DEFAULT 1,
 batch_id bigint NOT NULL,
 account_id bigint,
 PRIMARY KEY(school,number),
 UNIQUE(school,document_digest),
 UNIQUE(account_id),
 FOREIGN KEY(school,batch_id) REFERENCES import_batches(school,id),
 FOREIGN KEY(school,account_id) REFERENCES accounts(school,id)
);

-- 切换到新版时令原会话失效，保留账号和审核历史。
DELETE FROM sessions;
