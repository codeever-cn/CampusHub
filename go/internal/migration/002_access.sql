ALTER TABLE accounts
    ADD COLUMN verified_at timestamptz,
    ADD COLUMN must_change_password boolean NOT NULL DEFAULT false,
    ADD COLUMN restricted_until timestamptz;

CREATE TABLE account_grants (
    school varchar(32) NOT NULL,
    account_id bigint NOT NULL,
    permission text NOT NULL,
    PRIMARY KEY (school, account_id, permission),
    FOREIGN KEY (school, account_id) REFERENCES accounts(school, id)
);
