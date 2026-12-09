-- Provider master data is owned by provider-svc. This table is only an opaque
-- reference kept in the offering database so offerings and orders can
-- enforce local referential integrity without reading the provider database.
CREATE TABLE IF NOT EXISTS offering_provider_refs (
    provider_id text PRIMARY KEY CHECK (provider_id ~ '^[0-9a-f]{32}$')
);

CREATE TABLE IF NOT EXISTS offering_offerings (
    id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'), provider_id text NOT NULL REFERENCES offering_provider_refs(provider_id), catalog_slug text NOT NULL, name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 160),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000), price_minor bigint NOT NULL CHECK (price_minor >= 0), currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'), active boolean NOT NULL DEFAULT true, status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published','archived')), version bigint NOT NULL DEFAULT 1, capabilities jsonb NOT NULL DEFAULT '[]'::jsonb, availability jsonb NOT NULL DEFAULT '{}'::jsonb, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS offering_zonity_coverage (
    active boolean NOT NULL DEFAULT true, restricted boolean NOT NULL DEFAULT false,
    offering_id text NOT NULL REFERENCES offering_offerings(id) ON DELETE CASCADE, geo_zone_id text NOT NULL CHECK (geo_zone_id ~ '^[A-Za-z0-9_-]{2,128}$'), PRIMARY KEY (offering_id, geo_zone_id)
);

CREATE TABLE IF NOT EXISTS offering_orders (
    operator_account_id text NOT NULL, id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'), user_id text NOT NULL CHECK (user_id ~ '^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$'), provider_id text NOT NULL REFERENCES offering_provider_refs(provider_id), geo_zone_id text NOT NULL CHECK (geo_zone_id ~ '^[A-Za-z0-9_-]{2,128}$'), channel_id text NOT NULL CHECK (channel_id ~ '^[A-Za-z0-9._:-]{2,128}$'), conversation_id text CHECK (conversation_id IS NULL OR char_length(conversation_id) BETWEEN 2 AND 256 AND conversation_id ~ '^[A-Za-z0-9._:-]+$'), correlation_id text NOT NULL CHECK (correlation_id ~ '^[A-Za-z0-9._:-]{2,128}$'), status text NOT NULL CHECK (status IN ('submitted','acknowledged','accepted','declined','fulfilled','cancelled')), currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'), total_minor bigint NOT NULL CHECK (total_minor >= 0), created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS offering_order_lines (
    order_id text NOT NULL REFERENCES offering_orders(id) ON DELETE CASCADE, line_number integer NOT NULL CHECK (line_number > 0), offering_id text NOT NULL REFERENCES offering_offerings(id), offering_name text NOT NULL, unit_price_minor bigint NOT NULL CHECK (unit_price_minor >= 0), quantity integer NOT NULL CHECK (quantity BETWEEN 1 AND 1000), line_total_minor bigint NOT NULL CHECK (line_total_minor >= 0), PRIMARY KEY (order_id, line_number)
);

CREATE TABLE IF NOT EXISTS offering_idempotency_keys (
    user_id text NOT NULL CHECK (user_id ~ '^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$'), request_key text NOT NULL CHECK (request_key ~ '^[A-Za-z0-9._:-]{8,128}$'), request_hash bytea NOT NULL, order_id text REFERENCES offering_orders(id), created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY (user_id, request_key)
);

CREATE INDEX IF NOT EXISTS offering_zonity_coverage_geo_zone_idx ON offering_zonity_coverage (geo_zone_id, offering_id);

CREATE INDEX IF NOT EXISTS offering_orders_user_idx ON offering_orders (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS offering_orders_account_provider_idx ON offering_orders (operator_account_id, provider_id);
