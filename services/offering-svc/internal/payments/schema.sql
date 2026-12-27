CREATE TABLE IF NOT EXISTS payment_options (
    id text PRIMARY KEY,
    account_id text NOT NULL,
    payee_kind text NOT NULL CHECK (payee_kind IN ('provider','office')),
    payee_id text NOT NULL,
    label text NOT NULL,
    recipient_name text NOT NULL,
    upi_id text NOT NULL,
    apps jsonb NOT NULL DEFAULT '[]',
    enabled boolean NOT NULL DEFAULT true,
    revision bigint NOT NULL DEFAULT 1,
    updated_by text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS payment_options_scope ON payment_options(account_id,payee_kind,payee_id);
CREATE TABLE IF NOT EXISTS payment_contexts (
    id text PRIMARY KEY,
    account_id text NOT NULL,
    payee_kind text NOT NULL CHECK (payee_kind IN ('provider','office')),
    payee_id text NOT NULL,
    app text NOT NULL,
    business_ref text NOT NULL,
    customer_id text NOT NULL,
    purpose text NOT NULL,
    payee_name text NOT NULL,
    due_minor bigint NOT NULL CHECK (due_minor >= 0),
    partial boolean NOT NULL,
    UNIQUE(account_id,payee_kind,payee_id,app,business_ref,customer_id)
);
CREATE TABLE IF NOT EXISTS payment_receipts (
    id text PRIMARY KEY,
    context_id text NOT NULL REFERENCES payment_contexts(id),
    client_key text NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    method text NOT NULL CHECK (method IN ('cash','upi','external')),
    option_id text REFERENCES payment_options(id),
    upi_id text NOT NULL DEFAULT '',
    recipient_name text NOT NULL DEFAULT '',
    state text NOT NULL CHECK (state IN ('started','reported','confirmed','reversed')),
    origin text NOT NULL CHECK (origin IN ('customer','provider')),
    initiated_by text NOT NULL,
    initiated_at timestamptz NOT NULL DEFAULT now(),
    reference text NOT NULL DEFAULT '',
    confirmed_by text NOT NULL DEFAULT '',
    confirmation text NOT NULL DEFAULT '',
    received_at timestamptz,
    confirmed_at timestamptz,
    evidence bytea,
    evidence_type text NOT NULL DEFAULT '',
    UNIQUE(context_id,client_key)
);
CREATE INDEX IF NOT EXISTS payment_receipts_context ON payment_receipts(context_id,initiated_at,id);
CREATE TABLE IF NOT EXISTS payment_credit_refs (
    account_id text NOT NULL,
    reference text NOT NULL,
    receipt_id text NOT NULL UNIQUE REFERENCES payment_receipts(id),
    PRIMARY KEY(account_id,reference)
);
CREATE TABLE IF NOT EXISTS payment_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    receipt_id text NOT NULL REFERENCES payment_receipts(id),
    kind text NOT NULL,
    actor text NOT NULL,
    source text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS payment_option_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    option_id text NOT NULL REFERENCES payment_options(id),
    snapshot jsonb NOT NULL,
    actor text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS payment_report_credits (
    id text PRIMARY KEY,
    account_id text NOT NULL,
    payee_kind text NOT NULL,
    payee_id text NOT NULL,
    option_id text NOT NULL REFERENCES payment_options(id),
    upi_id text NOT NULL,
    reference text NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    received_at timestamptz NOT NULL,
    imported_by text NOT NULL,
    receipt_id text UNIQUE REFERENCES payment_receipts(id),
    UNIQUE(account_id,reference)
);
