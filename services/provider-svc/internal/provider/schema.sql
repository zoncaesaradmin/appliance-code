CREATE TABLE IF NOT EXISTS provider_providers (
    id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'),
    operator_account_id text NOT NULL CHECK (operator_account_id ~ '^[a-z][a-z0-9.-]{1,62}$'),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 160),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE provider_providers ADD COLUMN IF NOT EXISTS settings jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE provider_providers ADD COLUMN IF NOT EXISTS provider_type text NOT NULL DEFAULT 'external'
    CHECK (provider_type IN ('external', 'internal'));
ALTER TABLE provider_providers ADD COLUMN IF NOT EXISTS managed_zonities jsonb NOT NULL DEFAULT '[]'::jsonb
    CHECK (CASE provider_type
        WHEN 'external' THEN managed_zonities = '[]'::jsonb
        WHEN 'internal' THEN CASE WHEN jsonb_typeof(managed_zonities) = 'array' THEN jsonb_array_length(managed_zonities) = 1 ELSE false END
            AND COALESCE(managed_zonities->0->>'id', '') ~ '^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$'
            AND COALESCE(btrim(managed_zonities->0->>'name'), '') <> ''
    END);

-- The primary administrator is a standard provider-admin membership.
ALTER TABLE provider_providers ADD COLUMN IF NOT EXISTS primary_admin_user_id text;
ALTER TABLE provider_providers ADD COLUMN IF NOT EXISTS primary_admin_version bigint NOT NULL DEFAULT 0;

CREATE UNIQUE INDEX IF NOT EXISTS provider_active_zonity_uidx
    ON provider_providers ((managed_zonities->0->>'id'))
    WHERE active AND provider_type = 'internal';


CREATE TABLE IF NOT EXISTS provider_memberships (
    provider_id text NOT NULL REFERENCES provider_providers(id) ON DELETE CASCADE,
    user_id text NOT NULL CHECK (user_id ~ '^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$'),
    role text NOT NULL CHECK (role IN ('provider-admin', 'provider-operator', 'provider-viewer')),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider_id, user_id)
);

CREATE INDEX IF NOT EXISTS provider_memberships_user_idx
    ON provider_memberships (user_id, provider_id);

CREATE TABLE IF NOT EXISTS provider_tools (
    provider_id text NOT NULL REFERENCES provider_providers(id) ON DELETE CASCADE,
    tool_id text NOT NULL CHECK (tool_id ~ '^[A-Za-z0-9._:-]{2,128}$'),
    enabled boolean NOT NULL DEFAULT false,
    configuration jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider_id, tool_id)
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
