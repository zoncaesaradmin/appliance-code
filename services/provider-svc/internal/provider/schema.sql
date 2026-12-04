CREATE TABLE IF NOT EXISTS provider_schema_migrations (
    version integer PRIMARY KEY,
    applied_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS provider_providers (
    id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 160),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS provider_memberships (
    provider_id text NOT NULL REFERENCES provider_providers(id) ON DELETE CASCADE,
    user_id text NOT NULL CHECK (user_id ~ '^[0-9a-f]{32}$'),
    role text NOT NULL CHECK (role IN ('provider-admin', 'provider-operator', 'provider-viewer', 'admin', 'operator')),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider_id, user_id)
);
ALTER TABLE provider_memberships DROP CONSTRAINT IF EXISTS provider_memberships_role_check;
UPDATE provider_memberships SET role = 'provider-admin' WHERE role = 'manager';
ALTER TABLE provider_memberships ADD CONSTRAINT provider_memberships_role_check CHECK (role IN ('provider-admin', 'provider-operator', 'provider-viewer', 'admin', 'operator'));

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
    actor_user_id text NOT NULL CHECK (actor_user_id ~ '^[0-9a-f]{32}$'),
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

INSERT INTO provider_schema_migrations(version)
VALUES (2)
ON CONFLICT (version) DO NOTHING;

INSERT INTO provider_schema_migrations(version)
VALUES (1)
ON CONFLICT (version) DO NOTHING;
