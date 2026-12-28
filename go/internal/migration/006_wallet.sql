CREATE TABLE wallets (
    school varchar(32) NOT NULL,
    owner_id bigint PRIMARY KEY,
    UNIQUE (school,owner_id),
    FOREIGN KEY (school,owner_id) REFERENCES accounts(school,id)
);
CREATE TABLE funds (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    school varchar(32) NOT NULL,
    owner_id bigint NOT NULL,
    source text NOT NULL CHECK (source IN ('topup','income')),
    original_fen bigint NOT NULL CHECK (original_fen>0),
    available_fen bigint NOT NULL CHECK (available_fen>=0),
    frozen_fen bigint NOT NULL DEFAULT 0 CHECK (frozen_fen>=0),
    spent_fen bigint NOT NULL DEFAULT 0 CHECK (spent_fen>=0),
    returned_fen bigint NOT NULL DEFAULT 0 CHECK (returned_fen>=0),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (original_fen=available_fen+frozen_fen+spent_fen+returned_fen),
    UNIQUE (school,owner_id,id),
    FOREIGN KEY (school,owner_id) REFERENCES wallets(school,owner_id)
);
CREATE TABLE ledger (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    school varchar(32) NOT NULL,
    owner_id bigint NOT NULL,
    fund_id bigint NOT NULL,
    kind text NOT NULL,
    delta_fen bigint NOT NULL,
    before_fen bigint NOT NULL CHECK (before_fen>=0),
    after_fen bigint NOT NULL CHECK (after_fen>=0),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (after_fen=before_fen+delta_fen),
    FOREIGN KEY (school,owner_id,fund_id) REFERENCES funds(school,owner_id,id)
);
CREATE INDEX ledger_by_owner ON ledger(school,owner_id,id DESC);
CREATE TABLE requests (
    school varchar(32) NOT NULL,
    actor_id bigint NOT NULL,
    action text NOT NULL,
    request_id varchar(96) NOT NULL,
    payload_hash text NOT NULL,
    result jsonb,
    PRIMARY KEY (school,actor_id,action,request_id),
    FOREIGN KEY (school,actor_id) REFERENCES accounts(school,id)
);
