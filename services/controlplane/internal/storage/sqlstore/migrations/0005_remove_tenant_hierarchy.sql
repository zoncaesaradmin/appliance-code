-- One appliance represents one operator scope. Remove the legacy tenant
-- hierarchy and keep the operator scope marker only in Geo/application data.
ALTER TABLE tenants RENAME TO legacy_operator_scopes;
DROP INDEX idx_operator_accounts_tenant;
ALTER TABLE operator_accounts DROP COLUMN operator_scope_id;
DROP TABLE legacy_operator_scopes;
