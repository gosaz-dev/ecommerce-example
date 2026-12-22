-- PostgreSQL-native partial unique indexes and GIN JSONB indexes

CREATE UNIQUE INDEX IF NOT EXISTS uidx_addresses_default_per_user_type
    ON addresses (user_id, address_type)
    WHERE is_default = TRUE;

CREATE UNIQUE INDEX IF NOT EXISTS uidx_product_images_primary_per_product
    ON product_images (product_id)
    WHERE is_primary = TRUE;

CREATE UNIQUE INDEX IF NOT EXISTS uidx_carts_active_per_user
    ON carts (user_id)
    WHERE status = 'active' AND user_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_products_attributes_gin
    ON products USING GIN (attributes);

CREATE INDEX IF NOT EXISTS idx_product_variants_options_gin
    ON product_variants USING GIN (options);

CREATE INDEX IF NOT EXISTS idx_company_accounts_metadata_gin
    ON company_accounts USING GIN (metadata);

CREATE INDEX IF NOT EXISTS idx_quote_requests_items_gin
    ON quote_requests USING GIN (requested_items);

CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_payload_gin
    ON webhook_deliveries USING GIN (payload);

CREATE INDEX IF NOT EXISTS idx_products_published_active
    ON products (published_at DESC)
    WHERE status = 'active';

CREATE INDEX IF NOT EXISTS idx_stock_reservations_active_expires
    ON stock_reservations (expires_at)
    WHERE status = 'active';

CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_pending
    ON webhook_deliveries (created_at ASC)
    WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS idx_back_in_stock_subscribed_variant
    ON back_in_stock_alerts (variant_id)
    WHERE status = 'subscribed';

-- gosaz:down

DROP INDEX IF EXISTS idx_back_in_stock_subscribed_variant;
DROP INDEX IF EXISTS idx_webhook_deliveries_pending;
DROP INDEX IF EXISTS idx_stock_reservations_active_expires;
DROP INDEX IF EXISTS idx_products_published_active;
DROP INDEX IF EXISTS idx_webhook_deliveries_payload_gin;
DROP INDEX IF EXISTS idx_quote_requests_items_gin;
DROP INDEX IF EXISTS idx_company_accounts_metadata_gin;
DROP INDEX IF EXISTS idx_product_variants_options_gin;
DROP INDEX IF EXISTS idx_products_attributes_gin;
DROP INDEX IF EXISTS uidx_carts_active_per_user;
DROP INDEX IF EXISTS uidx_product_images_primary_per_product;
DROP INDEX IF EXISTS uidx_addresses_default_per_user_type;
