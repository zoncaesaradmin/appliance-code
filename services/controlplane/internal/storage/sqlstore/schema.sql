-- Baseline pre-release SQLite schema for the appliance control plane.
--
-- This is the complete current control-plane schema for a clean installation.

CREATE TABLE IF NOT EXISTS operations (
    id            TEXT PRIMARY KEY,
    kind          TEXT NOT NULL,
    owner_id      TEXT,
    status        TEXT NOT NULL,
    result_body   BLOB,
    problem_body  BLOB,
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_operations_owner ON operations (owner_id);

CREATE TABLE IF NOT EXISTS idempotency_records (
    scope            TEXT NOT NULL,
    key              TEXT NOT NULL,
    request_hash     TEXT NOT NULL,
    response_status  INTEGER,
    response_body    BLOB,
    created_at       TEXT NOT NULL,
    expires_at       TEXT NOT NULL,
    PRIMARY KEY (scope, key)
);

CREATE INDEX IF NOT EXISTS idx_idempotency_expires ON idempotency_records (expires_at);

CREATE TABLE IF NOT EXISTS maintenance_checkpoints (
    task_name    TEXT PRIMARY KEY,
    last_run_at  TEXT,
    cursor       TEXT,
    updated_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS control_plane_users (
    id                 TEXT PRIMARY KEY,
    username           TEXT NOT NULL UNIQUE,
    display_name       TEXT NOT NULL,
    state              TEXT NOT NULL DEFAULT 'active',
    credential_version INTEGER NOT NULL DEFAULT 1,
    created_at         TEXT NOT NULL,
    updated_at         TEXT NOT NULL
);

-- A business operator account is not a login. It is the stable organization
-- boundary shared by all of that operator's staff users and provider data.
CREATE TABLE IF NOT EXISTS operator_accounts (
    id                TEXT PRIMARY KEY,
    display_name      TEXT NOT NULL,
    state             TEXT NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'disabled')),
    created_by_user_id TEXT REFERENCES control_plane_users (id),
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS operator_account_memberships (
    operator_account_id TEXT NOT NULL REFERENCES operator_accounts (id) ON DELETE CASCADE,
    operator_user_id    TEXT NOT NULL REFERENCES control_plane_users (id) ON DELETE CASCADE,
    state               TEXT NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'disabled')),
    created_by_user_id  TEXT REFERENCES control_plane_users (id),
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL,
    PRIMARY KEY (operator_account_id, operator_user_id),
    UNIQUE (operator_user_id)
);

CREATE INDEX IF NOT EXISTS idx_operator_memberships_user
    ON operator_account_memberships (operator_user_id);

CREATE TABLE IF NOT EXISTS password_credentials (
    operator_user_id    TEXT PRIMARY KEY REFERENCES control_plane_users (id),
    algorithm  TEXT NOT NULL,
    params     TEXT NOT NULL,
    salt       BLOB NOT NULL,
    hash       BLOB NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS password_reset_credentials (
    id          TEXT PRIMARY KEY,
    operator_user_id     TEXT NOT NULL REFERENCES control_plane_users (id),
    lookup_id   TEXT NOT NULL UNIQUE,
    digest      BLOB NOT NULL,
    created_at  TEXT NOT NULL,
    expires_at  TEXT NOT NULL,
    used_at     TEXT
);

CREATE INDEX IF NOT EXISTS idx_password_reset_operator ON password_reset_credentials (operator_user_id);

CREATE TABLE IF NOT EXISTS permissions (
    name        TEXT PRIMARY KEY,
    description TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS roles (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    built_in   INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS role_permissions (
    role_id         TEXT NOT NULL REFERENCES roles (id),
    permission_name TEXT NOT NULL REFERENCES permissions (name),
    PRIMARY KEY (role_id, permission_name)
);

CREATE TABLE IF NOT EXISTS operator_roles (
    operator_user_id    TEXT NOT NULL REFERENCES control_plane_users (id),
    role_id    TEXT NOT NULL REFERENCES roles (id),
    created_at TEXT NOT NULL,
    PRIMARY KEY (operator_user_id, role_id)
);

CREATE TABLE IF NOT EXISTS api_tokens (
    id            TEXT PRIMARY KEY,
    operator_user_id       TEXT NOT NULL REFERENCES control_plane_users (id),
    name          TEXT NOT NULL,
    lookup_id     TEXT NOT NULL UNIQUE,
    digest        BLOB NOT NULL,
    scopes        TEXT,
    created_at    TEXT NOT NULL,
    expires_at    TEXT NOT NULL,
    last_used_at  TEXT,
    revoked_at    TEXT
);

CREATE INDEX IF NOT EXISTS idx_api_tokens_operator ON api_tokens (operator_user_id);

CREATE TABLE IF NOT EXISTS session_families (
    id                   TEXT PRIMARY KEY,
    operator_user_id              TEXT NOT NULL REFERENCES control_plane_users (id),
    auth_domain          TEXT NOT NULL DEFAULT 'local',
    display_name         TEXT NOT NULL DEFAULT '',
    created_at           TEXT NOT NULL,
    last_used_at         TEXT NOT NULL,
    absolute_expires_at  TEXT NOT NULL,
    revoked_at           TEXT,
    revoked_reason       TEXT
);

CREATE INDEX IF NOT EXISTS idx_session_families_operator ON session_families (operator_user_id);

CREATE TABLE IF NOT EXISTS focus_content (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    resource_type TEXT NOT NULL,
    resource_path TEXT NOT NULL,
    title         TEXT NOT NULL,
    message       TEXT NOT NULL DEFAULT '',
    published_at  TEXT NOT NULL,
    published_by  TEXT NOT NULL REFERENCES control_plane_users (id)
);

CREATE TABLE IF NOT EXISTS refresh_credentials (
    family_id        TEXT PRIMARY KEY REFERENCES session_families (id),
    current_digest   BLOB NOT NULL,
    previous_digest  BLOB,
    version          INTEGER NOT NULL DEFAULT 1,
    expires_at       TEXT NOT NULL,
    rotated_at       TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS auth_throttle_state (
    username         TEXT PRIMARY KEY,
    failure_count    INTEGER NOT NULL DEFAULT 0,
    first_failure_at TEXT,
    last_failure_at  TEXT,
    locked_until     TEXT
);

CREATE TABLE IF NOT EXISTS audit_events (
    id             TEXT PRIMARY KEY,
    sequence       INTEGER NOT NULL,
    occurred_at    TEXT NOT NULL,
    actor_operator_user_id  TEXT,
    actor_type     TEXT NOT NULL,
    auth_method    TEXT,
    credential_id  TEXT,
    action         TEXT NOT NULL,
    target_type    TEXT,
    target_id      TEXT,
    outcome        TEXT NOT NULL,
    reason_code    TEXT,
    request_id     TEXT,
    source_addr    TEXT,
    severity       TEXT NOT NULL DEFAULT 'info',
    details        TEXT,
    prev_hash      BLOB,
    hash           BLOB NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_audit_events_sequence ON audit_events (sequence);
CREATE INDEX IF NOT EXISTS idx_audit_events_occurred ON audit_events (occurred_at);
CREATE INDEX IF NOT EXISTS idx_audit_events_actor ON audit_events (actor_operator_user_id);

CREATE TABLE IF NOT EXISTS audit_checkpoints (
    id             TEXT PRIMARY KEY,
    created_at     TEXT NOT NULL,
    last_sequence  INTEGER NOT NULL,
    chain_hash     BLOB NOT NULL
);

CREATE TABLE IF NOT EXISTS registry_grants (
    id           TEXT PRIMARY KEY,
    subject_type TEXT NOT NULL,
    subject_id   TEXT NOT NULL,
    path_prefix  TEXT NOT NULL,
    actions      TEXT NOT NULL,
    created_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_registry_grants_subject ON registry_grants (subject_type, subject_id);

CREATE TABLE IF NOT EXISTS builds (
    id                   TEXT PRIMARY KEY,
    owner_id             TEXT NOT NULL,
    status               TEXT NOT NULL,
    source_repo_url      TEXT NOT NULL,
    source_commit_sha    TEXT NOT NULL,
    containerfile_path   TEXT NOT NULL DEFAULT 'Containerfile',
    image_repository     TEXT NOT NULL,
    image_tag            TEXT NOT NULL,
    builder_image_digest TEXT NOT NULL,
    workflow_name        TEXT,
    cancel_requested     INTEGER NOT NULL DEFAULT 0,
    reason_code          TEXT,
    error_message        TEXT,
    created_at           TEXT NOT NULL,
    updated_at           TEXT NOT NULL,
    started_at           TEXT,
    completed_at         TEXT,
    deadline_at          TEXT NOT NULL,
    push_token_id        TEXT,
    registry_secret_name TEXT
);

CREATE INDEX IF NOT EXISTS idx_builds_owner ON builds (owner_id);
CREATE INDEX IF NOT EXISTS idx_builds_status ON builds (status);

CREATE TABLE IF NOT EXISTS workspaces (
    id                    TEXT PRIMARY KEY,
    owner_id              TEXT NOT NULL REFERENCES control_plane_users(id) ON DELETE CASCADE,
    name                  TEXT NOT NULL,
    work_profile          TEXT NOT NULL,
    source_repo_url       TEXT NOT NULL,
    source_ref            TEXT NOT NULL,
    source_credential_ref TEXT,
    status                TEXT NOT NULL,
    reason_code           TEXT,
    error_message         TEXT,
    created_at            TEXT NOT NULL,
    updated_at            TEXT NOT NULL,
    deleted_at            TEXT,
    UNIQUE(owner_id, name)
);

CREATE INDEX IF NOT EXISTS idx_workspaces_owner ON workspaces(owner_id, created_at DESC);

CREATE TABLE IF NOT EXISTS current_workspaces (
    operator_user_id      TEXT PRIMARY KEY REFERENCES control_plane_users(id) ON DELETE CASCADE,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    updated_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS jobs (
    id            TEXT PRIMARY KEY,
    owner_id      TEXT NOT NULL REFERENCES control_plane_users(id) ON DELETE CASCADE,
    workspace_id  TEXT REFERENCES workspaces(id) ON DELETE SET NULL,
    build_id      TEXT REFERENCES builds(id) ON DELETE SET NULL,
    type          TEXT NOT NULL,
    status        TEXT NOT NULL,
    target_name   TEXT,
    artifact_ref  TEXT,
    reason_code   TEXT,
    error_message TEXT,
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    started_at    TEXT,
    completed_at  TEXT
);

CREATE INDEX IF NOT EXISTS idx_jobs_owner ON jobs(owner_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_jobs_build ON jobs(build_id);

CREATE TABLE IF NOT EXISTS job_steps (
    id           TEXT PRIMARY KEY,
    job_id       TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    status       TEXT NOT NULL,
    message      TEXT,
    created_at   TEXT NOT NULL,
    started_at   TEXT,
    completed_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_job_steps_job ON job_steps(job_id, created_at ASC);

CREATE TABLE IF NOT EXISTS dns_records (
    name              TEXT PRIMARY KEY,
    ipv4              TEXT NOT NULL,
    ttl               INTEGER NOT NULL,
    source            TEXT NOT NULL,
    owner             TEXT NOT NULL DEFAULT '',
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL,
    lease_expires_at  TEXT
);

CREATE INDEX IF NOT EXISTS idx_dns_records_lease ON dns_records (lease_expires_at);

CREATE TABLE IF NOT EXISTS licensing_state (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    state TEXT NOT NULL,
    license_document TEXT,
    license_summary_json TEXT NOT NULL DEFAULT '{}',
    accepted_at TEXT,
    accepted_by_operator_user_id TEXT,
    updated_at TEXT NOT NULL
);

INSERT INTO licensing_state (id, state, updated_at)
VALUES (1, 'unresolved', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS appliance_custom_profiles (
    id TEXT PRIMARY KEY,
    display_name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    capabilities_json TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    created_by_operator_user_id TEXT
);

CREATE TABLE IF NOT EXISTS appliance_profile_activation (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    desired_profile_id TEXT,
    status TEXT NOT NULL,
    message TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL,
    updated_by_operator_user_id TEXT
);

INSERT INTO appliance_profile_activation (id, desired_profile_id, status, message, updated_at)
VALUES (1, NULL, 'active', '', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS notification_acknowledgements (
    notification_id TEXT PRIMARY KEY,
    operator_user_id TEXT NOT NULL,
    acknowledged_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS metadata_bundle_state (
    slot TEXT PRIMARY KEY CHECK (slot IN ('active', 'previous')),
    metadata_version TEXT NOT NULL,
    software_version TEXT NOT NULL,
    digest TEXT NOT NULL DEFAULT '',
    directory_name TEXT NOT NULL,
    directory_path TEXT NOT NULL,
    signature TEXT NOT NULL DEFAULT '',
    installed_at TEXT NOT NULL,
    installed_by TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS builder_catalog (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    document_text TEXT NOT NULL DEFAULT '',
    content_type TEXT NOT NULL DEFAULT 'application/json',
    updated_at TEXT NOT NULL
);

INSERT INTO builder_catalog (id, document_text, content_type, updated_at)
VALUES (1, '', 'application/json', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS application_definitions (
    name TEXT NOT NULL,
    version TEXT NOT NULL,
    document BLOB NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (name, version)
);

CREATE TABLE IF NOT EXISTS application_instances (
    name TEXT PRIMARY KEY,
    definition_name TEXT NOT NULL,
    definition_version TEXT NOT NULL,
    desired_state TEXT NOT NULL,
    observed_state TEXT NOT NULL,
    message TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS webui_launch_grants (
    id         TEXT PRIMARY KEY,
    lookup_id  TEXT NOT NULL UNIQUE,
    digest     BLOB NOT NULL,
    operator_user_id TEXT NOT NULL REFERENCES control_plane_users (id),
    family_id  TEXT NOT NULL REFERENCES session_families (id),
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    used_at    TEXT
);
CREATE INDEX IF NOT EXISTS idx_webui_launch_grants_family ON webui_launch_grants (family_id);

CREATE TABLE IF NOT EXISTS webui_bridge_sessions (
    id         TEXT PRIMARY KEY,
    lookup_id  TEXT NOT NULL UNIQUE,
    digest     BLOB NOT NULL,
    operator_user_id TEXT NOT NULL REFERENCES control_plane_users (id),
    family_id  TEXT NOT NULL REFERENCES session_families (id),
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    revoked_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_webui_bridge_sessions_family ON webui_bridge_sessions (family_id);

CREATE TABLE IF NOT EXISTS configuration_revisions (
    id             TEXT PRIMARY KEY,
    schema_version TEXT NOT NULL,
    payload        BLOB NOT NULL,
    payload_digest TEXT NOT NULL,
    created_at     TEXT NOT NULL,
    created_by     TEXT,
    status         TEXT NOT NULL,
    apply_message  TEXT NOT NULL DEFAULT '',
    applied_at     TEXT
);

CREATE INDEX IF NOT EXISTS idx_configuration_revisions_created
    ON configuration_revisions (created_at DESC, id DESC);
