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

CREATE TABLE IF NOT EXISTS offering_order_feedback (
 order_id text PRIMARY KEY REFERENCES offering_orders(id) ON DELETE CASCADE,
 rating integer CHECK (rating BETWEEN 1 AND 5), not_served boolean NOT NULL DEFAULT false,
 comment text NOT NULL DEFAULT '' CHECK (char_length(comment) <= 500), updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK (rating IS NOT NULL OR not_served OR length(btrim(comment)) > 0)
);

CREATE TABLE IF NOT EXISTS offering_order_lines (
    order_id text NOT NULL REFERENCES offering_orders(id) ON DELETE CASCADE, line_number integer NOT NULL CHECK (line_number > 0), offering_id text NOT NULL REFERENCES offering_offerings(id), offering_name text NOT NULL, unit_price_minor bigint NOT NULL CHECK (unit_price_minor >= 0), quantity integer NOT NULL CHECK (quantity BETWEEN 1 AND 1000), line_total_minor bigint NOT NULL CHECK (line_total_minor >= 0), PRIMARY KEY (order_id, line_number)
);
ALTER TABLE offering_order_lines ADD COLUMN IF NOT EXISTS water_base_price_minor bigint CHECK (water_base_price_minor >= 0);
CREATE INDEX IF NOT EXISTS offering_orders_open_customer_idx ON offering_orders
    (operator_account_id, provider_id, user_id, currency, id)
    WHERE status IN ('submitted','acknowledged','accepted');

CREATE TABLE IF NOT EXISTS offering_idempotency_keys (
    user_id text NOT NULL CHECK (user_id ~ '^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$'), request_key text NOT NULL CHECK (request_key ~ '^[A-Za-z0-9._:-]{8,128}$'), request_hash bytea NOT NULL, order_id text REFERENCES offering_orders(id), created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY (user_id, request_key)
);

CREATE INDEX IF NOT EXISTS offering_zonity_coverage_geo_zone_idx ON offering_zonity_coverage (geo_zone_id, offering_id);

CREATE INDEX IF NOT EXISTS offering_orders_user_idx ON offering_orders (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS offering_orders_account_provider_idx ON offering_orders (operator_account_id, provider_id);

CREATE TABLE IF NOT EXISTS offering_menu_products (
    id text PRIMARY KEY, operator_account_id text NOT NULL, provider_id text NOT NULL,
    catalog_slug text NOT NULL, name text NOT NULL, description text NOT NULL
);
CREATE TABLE IF NOT EXISTS offering_menu_variants (
    item_id text PRIMARY KEY REFERENCES offering_offerings(id),
    product_id text NOT NULL REFERENCES offering_menu_products(id), label text NOT NULL
);
CREATE INDEX IF NOT EXISTS offering_menu_variants_product_idx ON offering_menu_variants (product_id, item_id);
CREATE INDEX IF NOT EXISTS offering_menu_products_scope_idx ON offering_menu_products (operator_account_id, provider_id, catalog_slug, id);
CREATE TABLE IF NOT EXISTS offering_menu_zonity_prices (
    item_id text NOT NULL REFERENCES offering_menu_variants(item_id) ON DELETE CASCADE,
    geo_zone_id text NOT NULL,
    currency text NOT NULL,
    price_minor bigint NOT NULL CHECK (price_minor BETWEEN 0 AND 1000000000),
    updated_by text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (item_id, geo_zone_id)
);
CREATE TABLE IF NOT EXISTS offering_menu_customer_adjustments (
    operator_account_id text NOT NULL,
    provider_id text NOT NULL REFERENCES offering_provider_refs(provider_id),
    catalog_slug text NOT NULL,
    user_id text NOT NULL,
    currency text NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor BETWEEN -1000000000 AND 1000000000 AND amount_minor <> 0),
    updated_by text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (operator_account_id, provider_id, catalog_slug, user_id, currency)
);
CREATE TABLE IF NOT EXISTS offering_menu_zonity_coverage (
    operator_account_id text NOT NULL,
    provider_id text NOT NULL REFERENCES offering_provider_refs(provider_id),
    catalog_slug text NOT NULL,
    geo_zone_id text NOT NULL CHECK (geo_zone_id ~ '^[A-Za-z0-9_-]{2,128}$'),
    enabled boolean NOT NULL,
    PRIMARY KEY (operator_account_id, provider_id, catalog_slug, geo_zone_id)
);
CREATE INDEX IF NOT EXISTS offering_menu_zonity_coverage_lookup_idx ON offering_menu_zonity_coverage (operator_account_id, geo_zone_id, provider_id, catalog_slug) WHERE enabled;
-- A saved offering setting controls every variant in that zonity. Keep legacy
-- item selections for pairs that have never been configured at offering level.
CREATE OR REPLACE VIEW offering_effective_menu_coverage AS
    SELECT p.operator_account_id, p.provider_id, p.catalog_slug, v.item_id, c.geo_zone_id
    FROM offering_menu_zonity_coverage c
    JOIN offering_menu_products p USING (operator_account_id, provider_id, catalog_slug)
    JOIN offering_menu_variants v ON v.product_id=p.id
    WHERE c.enabled AND NOT EXISTS (
        SELECT 1 FROM offering_zonity_coverage z WHERE z.offering_id=v.item_id AND z.geo_zone_id=c.geo_zone_id AND z.restricted
    )
    UNION ALL
    SELECT p.operator_account_id, p.provider_id, p.catalog_slug, v.item_id, z.geo_zone_id
    FROM offering_zonity_coverage z
    JOIN offering_menu_variants v ON v.item_id=z.offering_id
    JOIN offering_menu_products p ON p.id=v.product_id
    WHERE z.active AND NOT z.restricted AND NOT EXISTS (
        SELECT 1 FROM offering_menu_zonity_coverage c WHERE c.operator_account_id=p.operator_account_id
        AND c.provider_id=p.provider_id AND c.catalog_slug=p.catalog_slug AND c.geo_zone_id=z.geo_zone_id
    );
CREATE TABLE IF NOT EXISTS offering_menu_price_history (
    item_id text NOT NULL REFERENCES offering_menu_variants(item_id), version bigint NOT NULL,
    actor_id text NOT NULL, old_price bigint NOT NULL, new_price bigint NOT NULL,
    old_currency text NOT NULL, new_currency text NOT NULL, changed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (item_id, version)
);
CREATE TABLE IF NOT EXISTS offering_menu_carts (
    account_id text NOT NULL, user_id text NOT NULL, zone_id text NOT NULL,
    version bigint NOT NULL DEFAULT 0, PRIMARY KEY (account_id, user_id, zone_id)
);
CREATE TABLE IF NOT EXISTS offering_menu_cart_lines (
    account_id text NOT NULL, user_id text NOT NULL, zone_id text NOT NULL,
    item_id text NOT NULL REFERENCES offering_menu_variants(item_id), quantity integer NOT NULL CHECK (quantity BETWEEN 1 AND 1000),
    PRIMARY KEY (account_id, user_id, zone_id, item_id),
    FOREIGN KEY (account_id, user_id, zone_id) REFERENCES offering_menu_carts(account_id,user_id,zone_id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS offering_purchases (
    id text PRIMARY KEY, account_id text NOT NULL, user_id text NOT NULL, provider_id text NOT NULL,
    zone_id text NOT NULL, request_key text NOT NULL, quote text NOT NULL,
    currency text NOT NULL, provider_name text NOT NULL, fulfillment_details text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (account_id,user_id,request_key)
);
CREATE INDEX IF NOT EXISTS offering_purchases_customer_idx ON offering_purchases (account_id,user_id,created_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS offering_purchases_provider_idx ON offering_purchases (account_id,provider_id,created_at DESC,id DESC);
CREATE TABLE IF NOT EXISTS offering_purchase_orders (
    order_id text PRIMARY KEY REFERENCES offering_orders(id), purchase_id text NOT NULL REFERENCES offering_purchases(id),
    catalog_slug text NOT NULL, UNIQUE (purchase_id,catalog_slug)
);
CREATE TABLE IF NOT EXISTS offering_water_deliveries (
    order_id text PRIMARY KEY REFERENCES offering_orders(id),
    delivered_by text NOT NULL, delivered_at timestamptz NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor >= 0)
);
CREATE TABLE IF NOT EXISTS offering_water_delivery_lines (
    order_id text NOT NULL REFERENCES offering_water_deliveries(order_id),
    line_number integer NOT NULL, delivered_quantity integer NOT NULL CHECK (delivered_quantity BETWEEN 0 AND 1000),
    PRIMARY KEY (order_id,line_number),
    FOREIGN KEY (order_id,line_number) REFERENCES offering_order_lines(order_id,line_number)
);
CREATE TABLE IF NOT EXISTS offering_water_khata_months (
    account_id text NOT NULL, provider_id text NOT NULL REFERENCES offering_provider_refs(provider_id),
    user_id text NOT NULL, currency text NOT NULL, month date NOT NULL CHECK (EXTRACT(DAY FROM month)=1),
    provider_name text NOT NULL, cans bigint NOT NULL CHECK (cans >= 0),
    charges_minor bigint NOT NULL CHECK (charges_minor >= 0), payments_minor bigint NOT NULL CHECK (payments_minor >= 0),
    PRIMARY KEY (account_id,user_id,provider_id,currency,month)
);
CREATE INDEX IF NOT EXISTS offering_water_khata_provider_month_idx ON offering_water_khata_months (account_id,provider_id,month,user_id);
CREATE TABLE IF NOT EXISTS offering_water_khata_payments (
    account_id text NOT NULL, provider_id text NOT NULL REFERENCES offering_provider_refs(provider_id),
    user_id text NOT NULL, currency text NOT NULL, request_key text NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0), reference text NOT NULL,
    recorded_by text NOT NULL, recorded_at timestamptz NOT NULL,
    PRIMARY KEY (account_id,user_id,provider_id,currency,request_key)
);
-- Physical cans are scoped to the supplier and customer, independent of currency.
-- Existing deliveries have unknown returns and are deliberately not backfilled.
CREATE TABLE IF NOT EXISTS offering_water_can_movements (
    account_id text NOT NULL, provider_id text NOT NULL REFERENCES offering_provider_refs(provider_id),
    user_id text NOT NULL, movement_key text NOT NULL, order_id text NOT NULL REFERENCES offering_orders(id),
    provider_name text NOT NULL, opening_cans bigint NOT NULL CHECK (opening_cans >= 0),
    delivered_cans bigint NOT NULL CHECK (delivered_cans >= 0), returned_cans bigint NOT NULL CHECK (returned_cans >= 0),
    recorded_by text NOT NULL, recorded_at timestamptz NOT NULL,
    PRIMARY KEY (account_id,user_id,provider_id,movement_key)
);
CREATE INDEX IF NOT EXISTS offering_water_can_provider_month_idx ON offering_water_can_movements (account_id,provider_id,recorded_at,user_id);

CREATE TABLE IF NOT EXISTS offering_water_schedules (
    account_id text NOT NULL, provider_id text NOT NULL, zone_id text NOT NULL,
    version bigint NOT NULL CHECK (version > 0), settings jsonb NOT NULL,
    PRIMARY KEY (account_id,provider_id,zone_id)
);
CREATE TABLE IF NOT EXISTS offering_water_order_windows (
    order_id text PRIMARY KEY REFERENCES offering_orders(id),
    window_start timestamptz NOT NULL, window_end timestamptz NOT NULL,
    CHECK (window_start < window_end)
);
CREATE INDEX IF NOT EXISTS offering_water_order_windows_start_idx
    ON offering_water_order_windows (window_start,order_id);

CREATE TABLE IF NOT EXISTS offering_water_delivery_changes (
    order_id text PRIMARY KEY REFERENCES offering_orders(id),
    previous_start timestamptz NOT NULL,
    previous_end timestamptz NOT NULL,
    changed_at timestamptz NOT NULL,
    CHECK (previous_start < previous_end)
);

CREATE TABLE IF NOT EXISTS offering_advertisements (
    id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'),
    operator_account_id text NOT NULL CHECK (char_length(operator_account_id) BETWEEN 2 AND 256),
    title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 80),
    href text NOT NULL CHECK (char_length(href) BETWEEN 1 AND 500),
    image bytea,
    image_type text CHECK (image_type IS NULL OR image_type IN ('image/jpeg','image/png','image/webp')),
    enabled boolean NOT NULL DEFAULT true,
    sponsored boolean NOT NULL DEFAULT false,
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((image IS NULL) = (image_type IS NULL))
);
CREATE UNIQUE INDEX IF NOT EXISTS offering_advertisements_account_id_idx
    ON offering_advertisements (operator_account_id, id);

CREATE TABLE IF NOT EXISTS offering_advertisement_seeds (
    operator_account_id text PRIMARY KEY CHECK (char_length(operator_account_id) BETWEEN 2 AND 256),
    seeded_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS offering_zonity_advertisement_sets (
    operator_account_id text NOT NULL CHECK (char_length(operator_account_id) BETWEEN 2 AND 256),
    geo_zone_id text NOT NULL CHECK (geo_zone_id ~ '^[A-Za-z0-9_-]{2,128}$'),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (operator_account_id, geo_zone_id)
);

CREATE TABLE IF NOT EXISTS offering_zonity_advertisements (
    operator_account_id text NOT NULL CHECK (char_length(operator_account_id) BETWEEN 2 AND 256),
    geo_zone_id text NOT NULL CHECK (geo_zone_id ~ '^[A-Za-z0-9_-]{2,128}$'),
    advertisement_id text NOT NULL,
    sort_order integer NOT NULL CHECK (sort_order >= 0),
    enabled boolean NOT NULL DEFAULT true,
    PRIMARY KEY (operator_account_id, geo_zone_id, advertisement_id),
    UNIQUE (operator_account_id, geo_zone_id, sort_order),
    FOREIGN KEY (operator_account_id, advertisement_id) REFERENCES offering_advertisements(operator_account_id, id) ON DELETE CASCADE,
    FOREIGN KEY (operator_account_id, geo_zone_id) REFERENCES offering_zonity_advertisement_sets(operator_account_id, geo_zone_id) ON DELETE CASCADE
);
