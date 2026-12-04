CREATE TABLE identity_zones (
    id text PRIMARY KEY,
    operator_account_id text NOT NULL REFERENCES identity_operator_accounts (id),
    zone_type text NOT NULL DEFAULT 'residential' CHECK (zone_type IN ('residential', 'commercial')),
    join_radius_m integer NOT NULL DEFAULT 1000 CHECK (join_radius_m BETWEEN 1 AND 10000),
    created_at timestamptz NOT NULL
);
CREATE INDEX identity_zones_operator_account_idx ON identity_zones (operator_account_id);

CREATE TABLE identity_discovery_links (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_id text NOT NULL REFERENCES identity_users (id),
    operator_account_id text NOT NULL REFERENCES identity_operator_accounts (id),
    channel_id text NOT NULL REFERENCES identity_channels (id),
    audience text NOT NULL,
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    created_at timestamptz NOT NULL
);
CREATE INDEX identity_discovery_links_expiry_idx ON identity_discovery_links (expires_at);

CREATE TABLE identity_zone_join_requests (
    user_id text NOT NULL REFERENCES identity_users (id),
    operator_account_id text NOT NULL REFERENCES identity_operator_accounts (id),
    zone_id text NOT NULL REFERENCES identity_zones (id),
    status text NOT NULL CHECK (status IN ('pending', 'approved', 'rejected')),
    approval_mode text NOT NULL CHECK (approval_mode IN ('admin_review', 'auto_no_admin')),
    approved_at timestamptz,
    approved_by_user_id text REFERENCES identity_users (id),
    requested_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, operator_account_id, zone_id)
);
CREATE INDEX identity_zone_join_requests_operator_account_status_idx ON identity_zone_join_requests (operator_account_id, status);

CREATE TABLE identity_zone_admins (
    user_id text NOT NULL REFERENCES identity_users (id),
    operator_account_id text NOT NULL REFERENCES identity_operator_accounts (id),
    zone_id text NOT NULL REFERENCES identity_zones (id),
    status text NOT NULL CHECK (status IN ('active', 'revoked')),
    assigned_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, operator_account_id, zone_id)
);
CREATE INDEX identity_zone_admins_zone_status_idx ON identity_zone_admins (zone_id, status);

CREATE TABLE identity_zone_memberships (
    user_id text NOT NULL REFERENCES identity_users (id),
    operator_account_id text NOT NULL REFERENCES identity_operator_accounts (id),
    zone_id text NOT NULL REFERENCES identity_zones (id),
    status text NOT NULL CHECK (status IN ('active', 'revoked')),
    joined_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, operator_account_id, zone_id)
);
CREATE INDEX identity_zone_memberships_zone_status_idx ON identity_zone_memberships (zone_id, status);

CREATE TABLE identity_zone_creation_requests (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id text NOT NULL REFERENCES identity_users (id),
    operator_account_id text NOT NULL REFERENCES identity_operator_accounts (id),
    requested_name text NOT NULL CHECK (char_length(requested_name) BETWEEN 2 AND 100),
    status text NOT NULL CHECK (status IN ('pending', 'accepted', 'rejected')),
    requested_at timestamptz NOT NULL
);
CREATE UNIQUE INDEX identity_zone_creation_requests_user_name_idx ON identity_zone_creation_requests (user_id, operator_account_id, requested_name);
CREATE INDEX identity_zone_creation_requests_operator_account_status_idx ON identity_zone_creation_requests (operator_account_id, status);

CREATE TABLE identity_channel_contexts (
    operator_account_id text NOT NULL REFERENCES identity_operator_accounts (id),
    channel_id text NOT NULL REFERENCES identity_channels (id),
    subject_id text NOT NULL REFERENCES identity_channel_subjects (id),
    user_id text NOT NULL REFERENCES identity_users (id),
    state text NOT NULL,
    latitude double precision,
    longitude double precision,
    candidate_zone_ids jsonb NOT NULL DEFAULT '[]'::jsonb,
    expires_at timestamptz NOT NULL,
    last_event_id text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    PRIMARY KEY (operator_account_id, channel_id, subject_id)
);
CREATE INDEX identity_channel_contexts_expiry_idx ON identity_channel_contexts (expires_at);

CREATE TABLE identity_channel_interactions (
    channel_id text NOT NULL REFERENCES identity_channels (id),
    event_id text NOT NULL,
    response jsonb NOT NULL,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (channel_id, event_id)
);
