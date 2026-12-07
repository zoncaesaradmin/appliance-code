CREATE TABLE IF NOT EXISTS provider_providers (
    id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'),
    operator_account_id text NOT NULL CHECK (operator_account_id ~ '^[a-z][a-z0-9.-]{1,62}$'),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 160),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS provider_memberships (
    provider_id text NOT NULL REFERENCES provider_providers(id) ON DELETE CASCADE,
    user_id text NOT NULL CHECK (user_id ~ '^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$'),
    role text NOT NULL CHECK (role IN ('provider-admin', 'provider-operator', 'provider-viewer', 'admin', 'operator')),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider_id, user_id)
);

CREATE INDEX IF NOT EXISTS provider_memberships_user_idx
    ON provider_memberships (user_id, provider_id);

CREATE TABLE IF NOT EXISTS provider_applications (
    id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'),
    applicant_user_id text NOT NULL UNIQUE CHECK (applicant_user_id ~ '^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$'),
    provider_id text REFERENCES provider_providers(id) ON DELETE SET NULL,
    business_name text NOT NULL CHECK (char_length(business_name) BETWEEN 1 AND 160),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
    contact_notes text NOT NULL DEFAULT '' CHECK (char_length(contact_notes) <= 2000),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'needs-info', 'approved', 'rejected')),
    review_reason text NOT NULL DEFAULT '' CHECK (char_length(review_reason) <= 2000),
    requested_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    reviewed_at timestamptz,
    reviewed_by text CHECK (reviewed_by IS NULL OR reviewed_by ~ '^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$')
);

CREATE INDEX IF NOT EXISTS provider_applications_status_idx
    ON provider_applications (status, requested_at, id);

CREATE TABLE IF NOT EXISTS provider_offering_access_requests (
    id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'),
    provider_id text NOT NULL REFERENCES provider_providers(id) ON DELETE CASCADE,
    operator_account_id text NOT NULL CHECK (operator_account_id ~ '^[a-z][a-z0-9.-]{1,62}$'),
    catalog_slug text NOT NULL CHECK (catalog_slug ~ '^[a-z0-9-]{2,64}$'),
    requested_by text NOT NULL CHECK (requested_by ~ '^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$'),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    review_reason text NOT NULL DEFAULT '' CHECK (char_length(review_reason) <= 2000),
    requested_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    reviewed_at timestamptz,
    reviewed_by text CHECK (reviewed_by IS NULL OR reviewed_by ~ '^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$'),
    UNIQUE (provider_id, catalog_slug)
);

CREATE INDEX IF NOT EXISTS provider_offering_access_operator_idx
    ON provider_offering_access_requests (operator_account_id, status, requested_at, id);

CREATE TABLE IF NOT EXISTS provider_tools (
    provider_id text NOT NULL REFERENCES provider_providers(id) ON DELETE CASCADE,
    tool_id text NOT NULL CHECK (tool_id ~ '^[A-Za-z0-9._:-]{2,128}$'),
    enabled boolean NOT NULL DEFAULT false,
    configuration jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider_id, tool_id)
);

CREATE TABLE IF NOT EXISTS provider_channel_bindings (
    provider_id text NOT NULL REFERENCES provider_providers(id) ON DELETE CASCADE,
    channel_id text PRIMARY KEY CHECK (channel_id ~ '^[A-Za-z0-9._:-]{2,128}$'),
    audience text NOT NULL CHECK (audience = 'provider'),
    secret_ref text NOT NULL CHECK (char_length(secret_ref) BETWEEN 1 AND 256),
    enabled boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS provider_audit_events (
    id bigserial PRIMARY KEY,
    actor_user_id text NOT NULL CHECK (actor_user_id ~ '^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$'),
    provider_id text REFERENCES provider_providers(id) ON DELETE SET NULL,
    action text NOT NULL CHECK (action ~ '^[A-Za-z0-9._:-]{2,128}$'),
    object_type text NOT NULL CHECK (object_type ~ '^[A-Za-z0-9._:-]{2,128}$'),
    object_id text NOT NULL DEFAULT '',
    correlation_id text NOT NULL DEFAULT '',
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS provider_channel_events (
    id bigserial PRIMARY KEY,
    channel_id text NOT NULL CHECK (channel_id ~ '^[A-Za-z0-9._:-]{2,128}$'),
    message_id text NOT NULL DEFAULT '',
    sender text NOT NULL DEFAULT '',
    event jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (channel_id, message_id)
);
