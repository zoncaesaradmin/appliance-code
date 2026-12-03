CREATE TABLE tenants (
    id           TEXT PRIMARY KEY,
    display_name TEXT NOT NULL,
    state        TEXT NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'disabled')),
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

INSERT INTO tenants (id, display_name, state, created_at, updated_at)
VALUES ('default-tenant', 'Default tenant', 'active', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now'));

ALTER TABLE operator_accounts ADD COLUMN tenant_id TEXT NOT NULL DEFAULT 'default-tenant' REFERENCES tenants (id);
CREATE INDEX idx_operator_accounts_tenant ON operator_accounts (tenant_id);
