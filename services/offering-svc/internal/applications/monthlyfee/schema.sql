CREATE TABLE IF NOT EXISTS monthly_fee_exclusions (
    account_id text NOT NULL,
    provider_id text NOT NULL,
    zonity_id text NOT NULL,
    user_id text NOT NULL,
    PRIMARY KEY (account_id, provider_id, zonity_id, user_id)
);

CREATE TABLE IF NOT EXISTS monthly_fee_batches (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id text NOT NULL,
    provider_id text NOT NULL,
    zonity_id text NOT NULL,
    zonity_name text NOT NULL,
    provider_name text NOT NULL,
    month date NOT NULL CHECK (extract(day FROM month)=1),
    due_date date NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor BETWEEN 1 AND 1000000000),
    description text NOT NULL CHECK (char_length(description) BETWEEN 1 AND 200),
    issued_by text NOT NULL,
    issued_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (account_id, provider_id, zonity_id, month),
    UNIQUE (account_id, id),
    CHECK (due_date >= month)
);

CREATE TABLE IF NOT EXISTS monthly_fee_bills (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    batch_id bigint NOT NULL,
    account_id text NOT NULL,
    user_id text NOT NULL,
    phone_suffix text NOT NULL,
    paid_at timestamptz,
    recorded_by text,
    payment_reference text CHECK (char_length(payment_reference) BETWEEN 1 AND 100),
    UNIQUE (batch_id, user_id),
    FOREIGN KEY (account_id, batch_id) REFERENCES monthly_fee_batches(account_id, id),
    CHECK ((paid_at IS NULL AND recorded_by IS NULL AND payment_reference IS NULL)
        OR (paid_at IS NOT NULL AND recorded_by IS NOT NULL AND payment_reference IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS monthly_fee_bills_customer_idx ON monthly_fee_bills(account_id, user_id, id DESC);
