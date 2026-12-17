-- 001 仅用于新库，使用 psql -1 或 GORM 事务一次性导入。
CREATE TABLE schools (
    code varchar(32) PRIMARY KEY
);
INSERT INTO schools(code) VALUES ('demo');

CREATE TABLE accounts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    school varchar(32) NOT NULL REFERENCES schools(code),
    role text NOT NULL CHECK (role IN ('student', 'admin')),
    number varchar(32) NOT NULL,
    password_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (school, role, number),
    UNIQUE (school, id)
);

CREATE TABLE sessions (
    token_hash text PRIMARY KEY,
    account_id bigint NOT NULL REFERENCES accounts(id),
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_expiry ON sessions(expires_at);

-- 审核只允许从 pending 写入一次结论，重提插入新行，保留历史。
CREATE TABLE applications (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    school varchar(32) NOT NULL,
    student_id bigint NOT NULL,
    name varchar(64) NOT NULL,
    status text NOT NULL DEFAULT 'pending',
    submitted_at timestamptz NOT NULL DEFAULT now(),
    reviewer_id bigint,
    reviewed_at timestamptz,
    reason varchar(200) NOT NULL DEFAULT '',
    FOREIGN KEY (school, student_id) REFERENCES accounts(school, id),
    FOREIGN KEY (school, reviewer_id) REFERENCES accounts(school, id),
    CHECK (
        (status = 'pending' AND reviewer_id IS NULL AND reviewed_at IS NULL AND reason = '')
        OR (status IN ('approved', 'rejected') AND reviewer_id IS NOT NULL AND reviewed_at IS NOT NULL
            AND (status <> 'rejected' OR length(trim(reason)) > 0))
    )
);
CREATE UNIQUE INDEX one_open_application ON applications(student_id) WHERE status IN ('pending', 'approved');
CREATE INDEX application_history ON applications(student_id, id DESC);
CREATE INDEX review_queue ON applications(school, status, id);
