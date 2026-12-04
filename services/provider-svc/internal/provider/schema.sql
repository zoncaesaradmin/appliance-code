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
    role text NOT NULL CHECK (role IN ('admin', 'operator')),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider_id, user_id)
);

CREATE INDEX IF NOT EXISTS provider_memberships_user_idx
    ON provider_memberships (user_id, provider_id);

INSERT INTO provider_schema_migrations(version)
VALUES (1)
ON CONFLICT (version) DO NOTHING;
