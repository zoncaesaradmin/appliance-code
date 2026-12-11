CREATE TABLE IF NOT EXISTS offering_catalog (
    slug text PRIMARY KEY CHECK (slug ~ '^[a-z0-9-]{2,64}$'),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 160),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
    menu_enabled boolean NOT NULL DEFAULT false,
    provider_types text[] NOT NULL DEFAULT ARRAY['external'] CHECK (cardinality(provider_types)>0 AND provider_types <@ ARRAY['external','internal']),
    updated_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE offering_catalog ADD COLUMN IF NOT EXISTS menu_enabled boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS offering_operator_catalog (
    operator_account_id text NOT NULL,
    catalog_slug text NOT NULL REFERENCES offering_catalog(slug),
    provider_type text NOT NULL DEFAULT 'external' CHECK (provider_type IN ('external','internal')),
    enabled boolean NOT NULL DEFAULT false,
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (operator_account_id, catalog_slug, provider_type)
);

CREATE TABLE IF NOT EXISTS offering_access_requests (
    id text PRIMARY KEY,
    provider_id text NOT NULL,
    operator_account_id text NOT NULL,
    catalog_slug text NOT NULL REFERENCES offering_catalog(slug),
    requested_by text NOT NULL,
    request_reason text NOT NULL DEFAULT '' CHECK(char_length(request_reason)<=2000),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected')),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    review_reason text NOT NULL DEFAULT '',
    requested_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    reviewed_at timestamptz,
    reviewed_by text,
    previous_request_id text REFERENCES offering_access_requests(id)
);

CREATE UNIQUE INDEX IF NOT EXISTS offering_pending_request_idx
    ON offering_access_requests(provider_id,catalog_slug) WHERE status='pending';

CREATE INDEX IF NOT EXISTS offering_request_queue_idx
    ON offering_access_requests(operator_account_id,status,requested_at,id);

CREATE TABLE IF NOT EXISTS offering_participations (
    provider_id text NOT NULL,
    operator_account_id text NOT NULL,
    catalog_slug text NOT NULL REFERENCES offering_catalog(slug),
    current_request_id text NOT NULL REFERENCES offering_access_requests(id),
    enabled boolean NOT NULL DEFAULT false,
    suspended boolean NOT NULL DEFAULT false,
    PRIMARY KEY (provider_id,catalog_slug)
);

CREATE TABLE IF NOT EXISTS offering_audit_events (
    id bigserial PRIMARY KEY,
    actor_id text NOT NULL,
    operator_account_id text NOT NULL,
    action text NOT NULL,
    target_id text NOT NULL,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);
