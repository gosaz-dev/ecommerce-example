-- Create table: brands
CREATE TABLE IF NOT EXISTS brands (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "name" VARCHAR(120) NOT NULL,
    "slug" VARCHAR(140) NOT NULL UNIQUE,
    "logo_url" VARCHAR(500),
    "description" TEXT,
    "is_active" BOOLEAN DEFAULT TRUE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: categories
CREATE TABLE IF NOT EXISTS categories (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "parent_id" BIGINT,
    "name" VARCHAR(120) NOT NULL,
    "slug" VARCHAR(140) NOT NULL UNIQUE,
    "description" TEXT,
    "position" INTEGER DEFAULT 0,
    "is_active" BOOLEAN DEFAULT TRUE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: collections
CREATE TABLE IF NOT EXISTS collections (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "title" VARCHAR(160) NOT NULL,
    "slug" VARCHAR(180) NOT NULL UNIQUE,
    "description" TEXT,
    "is_active" BOOLEAN DEFAULT TRUE,
    "starts_at" TIMESTAMP WITH TIME ZONE,
    "ends_at" TIMESTAMP WITH TIME ZONE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: company_accounts
CREATE TABLE IF NOT EXISTS company_accounts (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "name" VARCHAR(160) NOT NULL,
    "slug" VARCHAR(160) NOT NULL UNIQUE,
    "tax_id" VARCHAR(64),
    "billing_email" VARCHAR(254) NOT NULL,
    "payment_terms" VARCHAR(20) DEFAULT 'net_30',
    "status" VARCHAR(24) DEFAULT 'pending_review',
    "credit_limit_cents" BIGINT DEFAULT 500000,
    "credit_used_cents" BIGINT DEFAULT 0,
    "currency" VARCHAR(3) DEFAULT 'USD',
    "metadata" JSONB DEFAULT '{}',
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: coupons
CREATE TABLE IF NOT EXISTS coupons (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "code" VARCHAR(40) NOT NULL UNIQUE,
    "name" VARCHAR(120) NOT NULL,
    "discount_type" VARCHAR(20) NOT NULL,
    "discount_value" BIGINT NOT NULL,
    "min_order_cents" BIGINT DEFAULT 0,
    "max_discount_cents" BIGINT,
    "usage_limit" INTEGER,
    "per_user_limit" INTEGER DEFAULT 1,
    "usage_count" INTEGER DEFAULT 0,
    "starts_at" TIMESTAMP WITH TIME ZONE,
    "ends_at" TIMESTAMP WITH TIME ZONE,
    "is_active" BOOLEAN DEFAULT TRUE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: loyalty_rules
CREATE TABLE IF NOT EXISTS loyalty_rules (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "code" VARCHAR(40) NOT NULL UNIQUE,
    "name" VARCHAR(140) NOT NULL,
    "min_tier" VARCHAR(20) DEFAULT 'standard',
    "points_per_dollar" INTEGER DEFAULT 1,
    "bonus_percent" INTEGER DEFAULT 0,
    "is_active" BOOLEAN DEFAULT TRUE,
    "starts_at" TIMESTAMP WITH TIME ZONE,
    "ends_at" TIMESTAMP WITH TIME ZONE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: price_lists
CREATE TABLE IF NOT EXISTS price_lists (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "code" VARCHAR(40) NOT NULL UNIQUE,
    "name" VARCHAR(140) NOT NULL,
    "company_id" BIGINT,
    "customer_tier" VARCHAR(20),
    "currency" VARCHAR(3) DEFAULT 'USD',
    "priority" INTEGER DEFAULT 100,
    "is_active" BOOLEAN DEFAULT TRUE,
    "starts_at" TIMESTAMP WITH TIME ZONE,
    "ends_at" TIMESTAMP WITH TIME ZONE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: products
CREATE TABLE IF NOT EXISTS products (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "brand_id" BIGINT,
    "category_id" BIGINT NOT NULL,
    "title" VARCHAR(200) NOT NULL,
    "slug" VARCHAR(220) NOT NULL UNIQUE,
    "subtitle" VARCHAR(300),
    "description" TEXT,
    "status" VARCHAR(20) DEFAULT 'draft',
    "tax_class" VARCHAR(32) DEFAULT 'standard',
    "attributes" JSONB DEFAULT '{}',
    "seo_title" VARCHAR(200),
    "seo_description" VARCHAR(320),
    "published_at" TIMESTAMP WITH TIME ZONE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: collection_products
CREATE TABLE IF NOT EXISTS collection_products (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "collection_id" BIGINT NOT NULL,
    "product_id" BIGINT NOT NULL,
    "position" INTEGER DEFAULT 0,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL
);

-- Create table: product_variants
CREATE TABLE IF NOT EXISTS product_variants (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "product_id" BIGINT NOT NULL,
    "sku" VARCHAR(64) NOT NULL UNIQUE,
    "barcode" VARCHAR(64),
    "title" VARCHAR(200) NOT NULL,
    "price_cents" BIGINT NOT NULL,
    "compare_at_cents" BIGINT,
    "cost_cents" BIGINT,
    "currency" VARCHAR(3) DEFAULT 'USD',
    "weight_grams" INTEGER DEFAULT 0,
    "options" JSONB DEFAULT '{}',
    "position" INTEGER DEFAULT 0,
    "is_active" BOOLEAN DEFAULT TRUE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: price_list_entries
CREATE TABLE IF NOT EXISTS price_list_entries (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "price_list_id" BIGINT NOT NULL,
    "variant_id" BIGINT NOT NULL,
    "min_quantity" INTEGER DEFAULT 1,
    "unit_price_cents" BIGINT NOT NULL,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: product_images
CREATE TABLE IF NOT EXISTS product_images (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "product_id" BIGINT NOT NULL,
    "variant_id" BIGINT,
    "url" VARCHAR(500) NOT NULL,
    "alt_text" VARCHAR(200),
    "position" INTEGER DEFAULT 0,
    "is_primary" BOOLEAN DEFAULT FALSE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: suppliers
CREATE TABLE IF NOT EXISTS suppliers (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "code" VARCHAR(32) NOT NULL UNIQUE,
    "name" VARCHAR(160) NOT NULL,
    "contact_name" VARCHAR(120),
    "contact_email" VARCHAR(254) NOT NULL,
    "phone" VARCHAR(32),
    "lead_time_days" INTEGER DEFAULT 14,
    "currency" VARCHAR(3) DEFAULT 'USD',
    "payment_terms" VARCHAR(24) DEFAULT 'net_30',
    "status" VARCHAR(20) DEFAULT 'active',
    "metadata" JSONB DEFAULT '{}',
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: tags
CREATE TABLE IF NOT EXISTS tags (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "name" VARCHAR(80) NOT NULL,
    "slug" VARCHAR(100) NOT NULL UNIQUE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: product_tags
CREATE TABLE IF NOT EXISTS product_tags (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "product_id" BIGINT NOT NULL,
    "tag_id" BIGINT NOT NULL,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL
);

-- Create table: addresses
CREATE TABLE IF NOT EXISTS addresses (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "user_id" BIGINT NOT NULL,
    "label" VARCHAR(64),
    "address_type" VARCHAR(16) DEFAULT 'shipping',
    "recipient_name" VARCHAR(120) NOT NULL,
    "phone" VARCHAR(32),
    "line1" VARCHAR(200) NOT NULL,
    "line2" VARCHAR(200),
    "city" VARCHAR(100) NOT NULL,
    "state" VARCHAR(100),
    "postal_code" VARCHAR(32) NOT NULL,
    "country_code" VARCHAR(2) NOT NULL,
    "is_default" BOOLEAN DEFAULT FALSE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: back_in_stock_alerts
CREATE TABLE IF NOT EXISTS back_in_stock_alerts (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "user_id" BIGINT,
    "email" VARCHAR(254) NOT NULL,
    "variant_id" BIGINT NOT NULL,
    "status" VARCHAR(20) DEFAULT 'subscribed',
    "notified_at" TIMESTAMP WITH TIME ZONE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: carts
CREATE TABLE IF NOT EXISTS carts (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "user_id" BIGINT,
    "session_token" VARCHAR(64) UNIQUE,
    "coupon_id" BIGINT,
    "currency" VARCHAR(3) DEFAULT 'USD',
    "status" VARCHAR(20) DEFAULT 'active',
    "expires_at" TIMESTAMP WITH TIME ZONE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: cart_items
CREATE TABLE IF NOT EXISTS cart_items (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "cart_id" BIGINT NOT NULL,
    "variant_id" BIGINT NOT NULL,
    "quantity" INTEGER NOT NULL,
    "unit_price_snapshot_cents" BIGINT NOT NULL,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: company_members
CREATE TABLE IF NOT EXISTS company_members (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "company_id" BIGINT NOT NULL,
    "user_id" BIGINT NOT NULL,
    "role" VARCHAR(24) DEFAULT 'buyer',
    "spending_limit_cents" BIGINT,
    "is_active" BOOLEAN DEFAULT TRUE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: gift_cards
CREATE TABLE IF NOT EXISTS gift_cards (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "code" VARCHAR(32) NOT NULL UNIQUE,
    "initial_balance_cents" BIGINT NOT NULL,
    "balance_cents" BIGINT NOT NULL,
    "currency" VARCHAR(3) DEFAULT 'USD',
    "status" VARCHAR(20) DEFAULT 'active',
    "issued_to_user_id" BIGINT,
    "recipient_email" VARCHAR(254),
    "note" VARCHAR(255),
    "expires_at" TIMESTAMP WITH TIME ZONE,
    "metadata" JSONB DEFAULT '{}',
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: orders
CREATE TABLE IF NOT EXISTS orders (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "order_number" VARCHAR(32) NOT NULL UNIQUE,
    "user_id" BIGINT,
    "guest_email" VARCHAR(254),
    "status" VARCHAR(24) DEFAULT 'pending_payment',
    "payment_status" VARCHAR(24) DEFAULT 'unpaid',
    "fulfillment_status" VARCHAR(24) DEFAULT 'unfulfilled',
    "currency" VARCHAR(3) DEFAULT 'USD',
    "subtotal_cents" BIGINT NOT NULL,
    "discount_cents" BIGINT DEFAULT 0,
    "shipping_cents" BIGINT DEFAULT 0,
    "tax_cents" BIGINT DEFAULT 0,
    "total_cents" BIGINT NOT NULL,
    "coupon_code_snapshot" VARCHAR(40),
    "shipping_address" JSONB NOT NULL,
    "billing_address" JSONB NOT NULL,
    "customer_notes" TEXT,
    "placed_at" TIMESTAMP WITH TIME ZONE NOT NULL,
    "cancelled_at" TIMESTAMP WITH TIME ZONE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: coupon_redemptions
CREATE TABLE IF NOT EXISTS coupon_redemptions (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "coupon_id" BIGINT NOT NULL,
    "user_id" BIGINT,
    "order_id" BIGINT NOT NULL,
    "discount_applied_cents" BIGINT NOT NULL,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL
);

-- Create table: gift_card_transactions
CREATE TABLE IF NOT EXISTS gift_card_transactions (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "gift_card_id" BIGINT NOT NULL,
    "tx_type" VARCHAR(20) NOT NULL,
    "amount_delta_cents" BIGINT NOT NULL,
    "balance_after_cents" BIGINT NOT NULL,
    "order_id" BIGINT,
    "actor_id" BIGINT,
    "reason" VARCHAR(255),
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL
);

-- Create table: loyalty_transactions
CREATE TABLE IF NOT EXISTS loyalty_transactions (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "user_id" BIGINT NOT NULL,
    "tx_type" VARCHAR(20) NOT NULL,
    "points_delta" BIGINT NOT NULL,
    "balance_after" BIGINT NOT NULL,
    "order_id" BIGINT,
    "reason" VARCHAR(255) NOT NULL,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL
);

-- Create table: order_items
CREATE TABLE IF NOT EXISTS order_items (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "order_id" BIGINT NOT NULL,
    "variant_id" BIGINT,
    "sku_snapshot" VARCHAR(64) NOT NULL,
    "product_title_snapshot" VARCHAR(200) NOT NULL,
    "variant_title_snapshot" VARCHAR(200) NOT NULL,
    "variant_options_snapshot" JSONB DEFAULT '{}',
    "quantity" INTEGER NOT NULL,
    "fulfilled_quantity" INTEGER DEFAULT 0,
    "refunded_quantity" INTEGER DEFAULT 0,
    "unit_price_cents" BIGINT NOT NULL,
    "discount_cents" BIGINT DEFAULT 0,
    "tax_cents" BIGINT DEFAULT 0,
    "line_total_cents" BIGINT NOT NULL,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: payments
CREATE TABLE IF NOT EXISTS payments (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "order_id" BIGINT NOT NULL,
    "provider" VARCHAR(32) DEFAULT 'simulated',
    "provider_reference" VARCHAR(128),
    "method" VARCHAR(32) DEFAULT 'card',
    "status" VARCHAR(24) DEFAULT 'pending',
    "amount_cents" BIGINT NOT NULL,
    "currency" VARCHAR(3) DEFAULT 'USD',
    "idempotency_key" VARCHAR(128) UNIQUE,
    "failure_reason" VARCHAR(255),
    "authorized_at" TIMESTAMP WITH TIME ZONE,
    "captured_at" TIMESTAMP WITH TIME ZONE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: quote_requests
CREATE TABLE IF NOT EXISTS quote_requests (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "quote_number" VARCHAR(32) NOT NULL UNIQUE,
    "company_id" BIGINT NOT NULL,
    "requested_by_id" BIGINT NOT NULL,
    "status" VARCHAR(24) DEFAULT 'submitted',
    "requested_items" JSONB NOT NULL,
    "quoted_total_cents" BIGINT DEFAULT 0,
    "currency" VARCHAR(3) DEFAULT 'USD',
    "notes" TEXT,
    "expires_at" TIMESTAMP WITH TIME ZONE,
    "converted_order_id" BIGINT,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: refunds
CREATE TABLE IF NOT EXISTS refunds (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "payment_id" BIGINT NOT NULL,
    "order_id" BIGINT NOT NULL,
    "amount_cents" BIGINT NOT NULL,
    "currency" VARCHAR(3) DEFAULT 'USD',
    "reason" VARCHAR(255) NOT NULL,
    "status" VARCHAR(24) DEFAULT 'pending',
    "provider_reference" VARCHAR(128),
    "created_by_id" BIGINT,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: reviews
CREATE TABLE IF NOT EXISTS reviews (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "product_id" BIGINT NOT NULL,
    "user_id" BIGINT NOT NULL,
    "order_item_id" BIGINT,
    "rating" INTEGER NOT NULL,
    "title" VARCHAR(160) NOT NULL,
    "body" TEXT NOT NULL,
    "status" VARCHAR(20) DEFAULT 'published',
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: warehouses
CREATE TABLE IF NOT EXISTS warehouses (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "code" VARCHAR(32) NOT NULL UNIQUE,
    "name" VARCHAR(120) NOT NULL,
    "country_code" VARCHAR(2) NOT NULL,
    "city" VARCHAR(100) NOT NULL,
    "priority" INTEGER DEFAULT 100,
    "is_active" BOOLEAN DEFAULT TRUE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: purchase_orders
CREATE TABLE IF NOT EXISTS purchase_orders (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "po_number" VARCHAR(32) NOT NULL UNIQUE,
    "supplier_id" BIGINT NOT NULL,
    "destination_warehouse_id" BIGINT NOT NULL,
    "status" VARCHAR(24) DEFAULT 'submitted',
    "total_cost_cents" BIGINT DEFAULT 0,
    "currency" VARCHAR(3) DEFAULT 'USD',
    "expected_at" TIMESTAMP WITH TIME ZONE,
    "received_at" TIMESTAMP WITH TIME ZONE,
    "notes" TEXT,
    "created_by_id" BIGINT,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: purchase_order_items
CREATE TABLE IF NOT EXISTS purchase_order_items (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "purchase_order_id" BIGINT NOT NULL,
    "variant_id" BIGINT NOT NULL,
    "quantity_ordered" INTEGER NOT NULL,
    "quantity_received" INTEGER DEFAULT 0,
    "unit_cost_cents" BIGINT NOT NULL,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: return_requests
CREATE TABLE IF NOT EXISTS return_requests (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "rma_number" VARCHAR(32) NOT NULL UNIQUE,
    "order_id" BIGINT NOT NULL,
    "user_id" BIGINT,
    "status" VARCHAR(24) DEFAULT 'requested',
    "reason" VARCHAR(255) NOT NULL,
    "customer_notes" TEXT,
    "restock_warehouse_id" BIGINT,
    "refund_id" BIGINT,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: return_items
CREATE TABLE IF NOT EXISTS return_items (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "return_request_id" BIGINT NOT NULL,
    "order_item_id" BIGINT NOT NULL,
    "quantity" INTEGER NOT NULL,
    "condition" VARCHAR(32) DEFAULT 'unopened',
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL
);

-- Create table: shipments
CREATE TABLE IF NOT EXISTS shipments (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "order_id" BIGINT NOT NULL,
    "warehouse_id" BIGINT NOT NULL,
    "carrier" VARCHAR(64) NOT NULL,
    "tracking_number" VARCHAR(128),
    "status" VARCHAR(24) DEFAULT 'pending',
    "shipped_at" TIMESTAMP WITH TIME ZONE,
    "delivered_at" TIMESTAMP WITH TIME ZONE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: shipment_items
CREATE TABLE IF NOT EXISTS shipment_items (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "shipment_id" BIGINT NOT NULL,
    "order_item_id" BIGINT NOT NULL,
    "quantity" INTEGER NOT NULL,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL
);

-- Create table: stock_items
CREATE TABLE IF NOT EXISTS stock_items (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "warehouse_id" BIGINT NOT NULL,
    "variant_id" BIGINT NOT NULL,
    "on_hand" INTEGER DEFAULT 0,
    "reserved" INTEGER DEFAULT 0,
    "safety_stock" INTEGER DEFAULT 0,
    "version" BIGINT DEFAULT 1,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: stock_movements
CREATE TABLE IF NOT EXISTS stock_movements (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "stock_item_id" BIGINT NOT NULL,
    "movement_type" VARCHAR(24) NOT NULL,
    "quantity_delta" INTEGER NOT NULL,
    "on_hand_after" INTEGER NOT NULL,
    "reserved_after" INTEGER NOT NULL,
    "reference_type" VARCHAR(40),
    "reference_id" BIGINT,
    "reason" VARCHAR(255),
    "actor_id" BIGINT,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL
);

-- Create table: stock_reservations
CREATE TABLE IF NOT EXISTS stock_reservations (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "stock_item_id" BIGINT NOT NULL,
    "order_id" BIGINT,
    "cart_id" BIGINT,
    "quantity" INTEGER NOT NULL,
    "status" VARCHAR(20) DEFAULT 'active',
    "expires_at" TIMESTAMP WITH TIME ZONE NOT NULL,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: stock_transfers
CREATE TABLE IF NOT EXISTS stock_transfers (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "transfer_number" VARCHAR(32) NOT NULL UNIQUE,
    "from_warehouse_id" BIGINT NOT NULL,
    "to_warehouse_id" BIGINT NOT NULL,
    "variant_id" BIGINT NOT NULL,
    "quantity" INTEGER NOT NULL,
    "status" VARCHAR(20) DEFAULT 'in_transit',
    "notes" VARCHAR(255),
    "created_by_id" BIGINT,
    "shipped_at" TIMESTAMP WITH TIME ZONE,
    "received_at" TIMESTAMP WITH TIME ZONE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: webhook_endpoints
CREATE TABLE IF NOT EXISTS webhook_endpoints (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "name" VARCHAR(120) NOT NULL,
    "url" VARCHAR(500) NOT NULL,
    "secret" VARCHAR(128) NOT NULL,
    "subscribed_events" JSONB DEFAULT '["*"]',
    "is_active" BOOLEAN DEFAULT TRUE,
    "failure_count" INTEGER DEFAULT 0,
    "last_delivered_at" TIMESTAMP WITH TIME ZONE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: webhook_deliveries
CREATE TABLE IF NOT EXISTS webhook_deliveries (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "endpoint_id" BIGINT NOT NULL,
    "event_type" VARCHAR(64) NOT NULL,
    "idempotency_key" VARCHAR(128) NOT NULL UNIQUE,
    "payload" JSONB NOT NULL,
    "status" VARCHAR(20) DEFAULT 'pending',
    "response_status" INTEGER,
    "attempts" INTEGER DEFAULT 0,
    "last_error" VARCHAR(500),
    "delivered_at" TIMESTAMP WITH TIME ZONE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: wishlist_items
CREATE TABLE IF NOT EXISTS wishlist_items (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "user_id" BIGINT NOT NULL,
    "variant_id" BIGINT NOT NULL,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL
);

ALTER TABLE users ADD COLUMN "display_name" VARCHAR(150);

ALTER TABLE users ADD COLUMN "phone" VARCHAR(32);

ALTER TABLE users ADD COLUMN "customer_tier" VARCHAR(20) DEFAULT 'standard';

ALTER TABLE users ADD COLUMN "loyalty_points" BIGINT DEFAULT 0;

ALTER TABLE users ADD COLUMN "marketing_opt_in" BOOLEAN DEFAULT FALSE;

ALTER TABLE users ADD COLUMN "default_currency" VARCHAR(3) DEFAULT 'USD';

COMMENT ON TABLE "brands" IS 'Product brands and manufacturers';

COMMENT ON TABLE "categories" IS 'Hierarchical product taxonomy';

COMMENT ON TABLE "collections" IS 'Curated merchandising collections';

COMMENT ON TABLE "company_accounts" IS 'Enterprise B2B customer organizations with credit limits and payment terms';

COMMENT ON COLUMN "company_accounts"."credit_limit_cents" IS 'Maximum open B2B credit balance in minor units';

COMMENT ON COLUMN "company_accounts"."credit_used_cents" IS 'Current open credit exposure in minor units';

COMMENT ON COLUMN "company_accounts"."metadata" IS 'Procurement portal settings and ERP identifiers';

COMMENT ON TABLE "coupons" IS 'Promotional discount codes and usage limits';

COMMENT ON COLUMN "coupons"."code" IS 'Uppercase coupon code';

COMMENT ON COLUMN "coupons"."discount_type" IS 'percentage, fixed_amount, or free_shipping';

COMMENT ON COLUMN "coupons"."discount_value" IS 'Percent 1..100 for percentage, minor units for fixed_amount, 1 for free_shipping';

COMMENT ON TABLE "loyalty_rules" IS 'Configurable loyalty point earn rates and tier multipliers';

COMMENT ON COLUMN "loyalty_rules"."bonus_percent" IS 'Extra percentage bonus applied on top of base points';

COMMENT ON TABLE "price_lists" IS 'Negotiated B2B contract and loyalty-tier price lists';

COMMENT ON COLUMN "price_lists"."priority" IS 'Lower priority takes precedence';

COMMENT ON TABLE "products" IS 'Standard Product Units (SPUs) in the catalog';

COMMENT ON COLUMN "products"."status" IS 'draft, active, or archived';

COMMENT ON COLUMN "products"."attributes" IS 'Arbitrary structured product specs';

COMMENT ON TABLE "collection_products" IS 'Ordered product membership inside collections';

COMMENT ON TABLE "product_variants" IS 'Sellable product SKUs with integer minor-unit pricing';

COMMENT ON COLUMN "product_variants"."price_cents" IS 'Current selling price in minor currency units';

COMMENT ON COLUMN "product_variants"."compare_at_cents" IS 'Optional MSRP/strike-through price in minor units';

COMMENT ON COLUMN "product_variants"."cost_cents" IS 'Internal unit cost in minor units';

COMMENT ON COLUMN "product_variants"."options" IS 'Variant option values, e.g. color/size';

COMMENT ON TABLE "price_list_entries" IS 'Volume-tiered SKU unit prices for a price list';

COMMENT ON TABLE "product_images" IS 'Ordered media assets for products and variants';

COMMENT ON TABLE "suppliers" IS 'Upstream inventory vendors and manufacturers';

COMMENT ON COLUMN "suppliers"."metadata" IS 'EDI/ASN integration and compliance attributes';

COMMENT ON TABLE "tags" IS 'Product discovery tags';

COMMENT ON TABLE "product_tags" IS 'Many-to-many join table between products and tags';

COMMENT ON COLUMN "users"."display_name" IS 'Public display name for storefront and reviews';

COMMENT ON COLUMN "users"."phone" IS 'Customer contact phone in E.164 or local format';

COMMENT ON COLUMN "users"."customer_tier" IS 'Loyalty tier: standard, silver, gold, vip';

COMMENT ON COLUMN "users"."loyalty_points" IS 'Accumulated loyalty points balance';

COMMENT ON COLUMN "users"."marketing_opt_in" IS 'Whether the customer opted into marketing emails';

COMMENT ON COLUMN "users"."default_currency" IS 'Preferred ISO-4217 currency code';

COMMENT ON TABLE "addresses" IS 'Saved shipping and billing addresses for customers';

COMMENT ON COLUMN "addresses"."address_type" IS 'shipping or billing';

COMMENT ON COLUMN "addresses"."country_code" IS 'ISO-3166-1 alpha-2 country code';

COMMENT ON TABLE "back_in_stock_alerts" IS 'Customer notifications triggered when out-of-stock SKUs are replenished';

COMMENT ON TABLE "carts" IS 'Customer and guest shopping carts';

COMMENT ON COLUMN "carts"."status" IS 'active, converted, or abandoned';

COMMENT ON TABLE "cart_items" IS 'Line items inside a shopping cart';

COMMENT ON TABLE "company_members" IS 'Users authorized to purchase on behalf of a B2B company account';

COMMENT ON COLUMN "company_members"."spending_limit_cents" IS 'Optional per-order approval threshold';

COMMENT ON TABLE "gift_cards" IS 'Prepaid digital gift cards and store credit balances';

COMMENT ON COLUMN "gift_cards"."code" IS 'Uppercase gift card redemption code';

COMMENT ON COLUMN "gift_cards"."balance_cents" IS 'Current remaining balance in minor units';

COMMENT ON COLUMN "gift_cards"."metadata" IS 'Campaign or corporate issuance metadata';

COMMENT ON TABLE "orders" IS 'Customer orders with immutable financial and address snapshots';

COMMENT ON COLUMN "orders"."shipping_address" IS 'Immutable JSON snapshot of shipping address';

COMMENT ON COLUMN "orders"."billing_address" IS 'Immutable JSON snapshot of billing address';

COMMENT ON TABLE "coupon_redemptions" IS 'Per-order coupon redemption audit log';

COMMENT ON TABLE "gift_card_transactions" IS 'Immutable append-only ledger of gift card issuances, redemptions, and refunds';

COMMENT ON TABLE "loyalty_transactions" IS 'Immutable append-only ledger of customer loyalty points earned and redeemed';

COMMENT ON TABLE "order_items" IS 'Immutable line-item snapshots for customer orders';

COMMENT ON TABLE "payments" IS 'Order payment attempts and captures';

COMMENT ON TABLE "quote_requests" IS 'Enterprise B2B Requests for Quote (RFQs) with approval and order conversion workflow';

COMMENT ON COLUMN "quote_requests"."requested_items" IS 'JSON array of requested SKU/variant quantities and target prices';

COMMENT ON TABLE "refunds" IS 'Partial or full refunds issued against captured payments';

COMMENT ON TABLE "reviews" IS 'Product ratings and verified-purchase customer reviews';

COMMENT ON COLUMN "reviews"."order_item_id" IS 'Non-null when linked to a verified purchase';

COMMENT ON TABLE "warehouses" IS 'Multi-warehouse fulfillment locations';

COMMENT ON COLUMN "warehouses"."priority" IS 'Lower priority value is allocated first';

COMMENT ON TABLE "purchase_orders" IS 'Inbound supplier replenishment purchase orders';

COMMENT ON TABLE "purchase_order_items" IS 'Line items on inbound supplier purchase orders';

COMMENT ON TABLE "return_requests" IS 'Customer Return Merchandise Authorization (RMA) requests';

COMMENT ON TABLE "return_items" IS 'Order line items included in a return request';

COMMENT ON TABLE "shipments" IS 'Warehouse dispatch shipments for customer orders';

COMMENT ON TABLE "shipment_items" IS 'Order line items packed inside each shipment';

COMMENT ON TABLE "stock_items" IS 'Per-warehouse SKU inventory counters';

COMMENT ON COLUMN "stock_items"."on_hand" IS 'Physical units currently in warehouse';

COMMENT ON COLUMN "stock_items"."reserved" IS 'Units held for active reservations or unshipped orders';

COMMENT ON COLUMN "stock_items"."safety_stock" IS 'Low-stock alert threshold';

COMMENT ON COLUMN "stock_items"."version" IS 'Optimistic concurrency version';

COMMENT ON TABLE "stock_movements" IS 'Immutable append-only inventory movement ledger';

COMMENT ON COLUMN "stock_movements"."movement_type" IS 'receive, reserve, release, commit, adjust, return_restock, transfer_in, transfer_out';

COMMENT ON TABLE "stock_reservations" IS 'Time-bounded inventory reservations for orders and carts';

COMMENT ON COLUMN "stock_reservations"."status" IS 'active, committed, released, or expired';

COMMENT ON TABLE "stock_transfers" IS 'Inter-warehouse SKU inventory transfers';

COMMENT ON TABLE "webhook_endpoints" IS 'Enterprise outbound webhook subscriptions for commerce domain events';

COMMENT ON COLUMN "webhook_endpoints"."secret" IS 'HMAC-SHA256 signing secret (write-only, never serialized in responses)';

COMMENT ON COLUMN "webhook_endpoints"."subscribed_events" IS 'JSON array of event names subscribed by this endpoint';

COMMENT ON TABLE "webhook_deliveries" IS 'Outbound webhook outbox and delivery audit records';

COMMENT ON COLUMN "webhook_deliveries"."payload" IS 'Structured JSON event payload';

COMMENT ON TABLE "wishlist_items" IS 'Customer saved product variants';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_categories_parent_id' 
        AND conrelid = 'categories'::regclass
    ) THEN
        ALTER TABLE categories ADD CONSTRAINT fk_categories_parent_id FOREIGN KEY ("parent_id") REFERENCES categories (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_price_lists_company_id' 
        AND conrelid = 'price_lists'::regclass
    ) THEN
        ALTER TABLE price_lists ADD CONSTRAINT fk_price_lists_company_id FOREIGN KEY ("company_id") REFERENCES company_accounts (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_products_brand_id' 
        AND conrelid = 'products'::regclass
    ) THEN
        ALTER TABLE products ADD CONSTRAINT fk_products_brand_id FOREIGN KEY ("brand_id") REFERENCES brands (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_products_category_id' 
        AND conrelid = 'products'::regclass
    ) THEN
        ALTER TABLE products ADD CONSTRAINT fk_products_category_id FOREIGN KEY ("category_id") REFERENCES categories (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_collection_products_collection_id' 
        AND conrelid = 'collection_products'::regclass
    ) THEN
        ALTER TABLE collection_products ADD CONSTRAINT fk_collection_products_collection_id FOREIGN KEY ("collection_id") REFERENCES collections (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_collection_products_product_id' 
        AND conrelid = 'collection_products'::regclass
    ) THEN
        ALTER TABLE collection_products ADD CONSTRAINT fk_collection_products_product_id FOREIGN KEY ("product_id") REFERENCES products (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_product_variants_product_id' 
        AND conrelid = 'product_variants'::regclass
    ) THEN
        ALTER TABLE product_variants ADD CONSTRAINT fk_product_variants_product_id FOREIGN KEY ("product_id") REFERENCES products (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_price_list_entries_price_list_id' 
        AND conrelid = 'price_list_entries'::regclass
    ) THEN
        ALTER TABLE price_list_entries ADD CONSTRAINT fk_price_list_entries_price_list_id FOREIGN KEY ("price_list_id") REFERENCES price_lists (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_price_list_entries_variant_id' 
        AND conrelid = 'price_list_entries'::regclass
    ) THEN
        ALTER TABLE price_list_entries ADD CONSTRAINT fk_price_list_entries_variant_id FOREIGN KEY ("variant_id") REFERENCES product_variants (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_product_images_product_id' 
        AND conrelid = 'product_images'::regclass
    ) THEN
        ALTER TABLE product_images ADD CONSTRAINT fk_product_images_product_id FOREIGN KEY ("product_id") REFERENCES products (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_product_images_variant_id' 
        AND conrelid = 'product_images'::regclass
    ) THEN
        ALTER TABLE product_images ADD CONSTRAINT fk_product_images_variant_id FOREIGN KEY ("variant_id") REFERENCES product_variants (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_product_tags_product_id' 
        AND conrelid = 'product_tags'::regclass
    ) THEN
        ALTER TABLE product_tags ADD CONSTRAINT fk_product_tags_product_id FOREIGN KEY ("product_id") REFERENCES products (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_product_tags_tag_id' 
        AND conrelid = 'product_tags'::regclass
    ) THEN
        ALTER TABLE product_tags ADD CONSTRAINT fk_product_tags_tag_id FOREIGN KEY ("tag_id") REFERENCES tags (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_addresses_user_id' 
        AND conrelid = 'addresses'::regclass
    ) THEN
        ALTER TABLE addresses ADD CONSTRAINT fk_addresses_user_id FOREIGN KEY ("user_id") REFERENCES users (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_back_in_stock_alerts_user_id' 
        AND conrelid = 'back_in_stock_alerts'::regclass
    ) THEN
        ALTER TABLE back_in_stock_alerts ADD CONSTRAINT fk_back_in_stock_alerts_user_id FOREIGN KEY ("user_id") REFERENCES users (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_back_in_stock_alerts_variant_id' 
        AND conrelid = 'back_in_stock_alerts'::regclass
    ) THEN
        ALTER TABLE back_in_stock_alerts ADD CONSTRAINT fk_back_in_stock_alerts_variant_id FOREIGN KEY ("variant_id") REFERENCES product_variants (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_carts_coupon_id' 
        AND conrelid = 'carts'::regclass
    ) THEN
        ALTER TABLE carts ADD CONSTRAINT fk_carts_coupon_id FOREIGN KEY ("coupon_id") REFERENCES coupons (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_carts_user_id' 
        AND conrelid = 'carts'::regclass
    ) THEN
        ALTER TABLE carts ADD CONSTRAINT fk_carts_user_id FOREIGN KEY ("user_id") REFERENCES users (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_cart_items_cart_id' 
        AND conrelid = 'cart_items'::regclass
    ) THEN
        ALTER TABLE cart_items ADD CONSTRAINT fk_cart_items_cart_id FOREIGN KEY ("cart_id") REFERENCES carts (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_cart_items_variant_id' 
        AND conrelid = 'cart_items'::regclass
    ) THEN
        ALTER TABLE cart_items ADD CONSTRAINT fk_cart_items_variant_id FOREIGN KEY ("variant_id") REFERENCES product_variants (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_company_members_company_id' 
        AND conrelid = 'company_members'::regclass
    ) THEN
        ALTER TABLE company_members ADD CONSTRAINT fk_company_members_company_id FOREIGN KEY ("company_id") REFERENCES company_accounts (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_company_members_user_id' 
        AND conrelid = 'company_members'::regclass
    ) THEN
        ALTER TABLE company_members ADD CONSTRAINT fk_company_members_user_id FOREIGN KEY ("user_id") REFERENCES users (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_gift_cards_issued_to_user_id' 
        AND conrelid = 'gift_cards'::regclass
    ) THEN
        ALTER TABLE gift_cards ADD CONSTRAINT fk_gift_cards_issued_to_user_id FOREIGN KEY ("issued_to_user_id") REFERENCES users (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_orders_user_id' 
        AND conrelid = 'orders'::regclass
    ) THEN
        ALTER TABLE orders ADD CONSTRAINT fk_orders_user_id FOREIGN KEY ("user_id") REFERENCES users (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_coupon_redemptions_coupon_id' 
        AND conrelid = 'coupon_redemptions'::regclass
    ) THEN
        ALTER TABLE coupon_redemptions ADD CONSTRAINT fk_coupon_redemptions_coupon_id FOREIGN KEY ("coupon_id") REFERENCES coupons (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_coupon_redemptions_order_id' 
        AND conrelid = 'coupon_redemptions'::regclass
    ) THEN
        ALTER TABLE coupon_redemptions ADD CONSTRAINT fk_coupon_redemptions_order_id FOREIGN KEY ("order_id") REFERENCES orders (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_coupon_redemptions_user_id' 
        AND conrelid = 'coupon_redemptions'::regclass
    ) THEN
        ALTER TABLE coupon_redemptions ADD CONSTRAINT fk_coupon_redemptions_user_id FOREIGN KEY ("user_id") REFERENCES users (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_gift_card_transactions_gift_card_id' 
        AND conrelid = 'gift_card_transactions'::regclass
    ) THEN
        ALTER TABLE gift_card_transactions ADD CONSTRAINT fk_gift_card_transactions_gift_card_id FOREIGN KEY ("gift_card_id") REFERENCES gift_cards (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_gift_card_transactions_order_id' 
        AND conrelid = 'gift_card_transactions'::regclass
    ) THEN
        ALTER TABLE gift_card_transactions ADD CONSTRAINT fk_gift_card_transactions_order_id FOREIGN KEY ("order_id") REFERENCES orders (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_loyalty_transactions_order_id' 
        AND conrelid = 'loyalty_transactions'::regclass
    ) THEN
        ALTER TABLE loyalty_transactions ADD CONSTRAINT fk_loyalty_transactions_order_id FOREIGN KEY ("order_id") REFERENCES orders (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_loyalty_transactions_user_id' 
        AND conrelid = 'loyalty_transactions'::regclass
    ) THEN
        ALTER TABLE loyalty_transactions ADD CONSTRAINT fk_loyalty_transactions_user_id FOREIGN KEY ("user_id") REFERENCES users (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_order_items_order_id' 
        AND conrelid = 'order_items'::regclass
    ) THEN
        ALTER TABLE order_items ADD CONSTRAINT fk_order_items_order_id FOREIGN KEY ("order_id") REFERENCES orders (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_order_items_variant_id' 
        AND conrelid = 'order_items'::regclass
    ) THEN
        ALTER TABLE order_items ADD CONSTRAINT fk_order_items_variant_id FOREIGN KEY ("variant_id") REFERENCES product_variants (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_payments_order_id' 
        AND conrelid = 'payments'::regclass
    ) THEN
        ALTER TABLE payments ADD CONSTRAINT fk_payments_order_id FOREIGN KEY ("order_id") REFERENCES orders (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_quote_requests_company_id' 
        AND conrelid = 'quote_requests'::regclass
    ) THEN
        ALTER TABLE quote_requests ADD CONSTRAINT fk_quote_requests_company_id FOREIGN KEY ("company_id") REFERENCES company_accounts (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_quote_requests_converted_order_id' 
        AND conrelid = 'quote_requests'::regclass
    ) THEN
        ALTER TABLE quote_requests ADD CONSTRAINT fk_quote_requests_converted_order_id FOREIGN KEY ("converted_order_id") REFERENCES orders (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_quote_requests_requested_by_id' 
        AND conrelid = 'quote_requests'::regclass
    ) THEN
        ALTER TABLE quote_requests ADD CONSTRAINT fk_quote_requests_requested_by_id FOREIGN KEY ("requested_by_id") REFERENCES users (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_refunds_created_by_id' 
        AND conrelid = 'refunds'::regclass
    ) THEN
        ALTER TABLE refunds ADD CONSTRAINT fk_refunds_created_by_id FOREIGN KEY ("created_by_id") REFERENCES users (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_refunds_order_id' 
        AND conrelid = 'refunds'::regclass
    ) THEN
        ALTER TABLE refunds ADD CONSTRAINT fk_refunds_order_id FOREIGN KEY ("order_id") REFERENCES orders (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_refunds_payment_id' 
        AND conrelid = 'refunds'::regclass
    ) THEN
        ALTER TABLE refunds ADD CONSTRAINT fk_refunds_payment_id FOREIGN KEY ("payment_id") REFERENCES payments (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_reviews_order_item_id' 
        AND conrelid = 'reviews'::regclass
    ) THEN
        ALTER TABLE reviews ADD CONSTRAINT fk_reviews_order_item_id FOREIGN KEY ("order_item_id") REFERENCES order_items (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_reviews_product_id' 
        AND conrelid = 'reviews'::regclass
    ) THEN
        ALTER TABLE reviews ADD CONSTRAINT fk_reviews_product_id FOREIGN KEY ("product_id") REFERENCES products (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_reviews_user_id' 
        AND conrelid = 'reviews'::regclass
    ) THEN
        ALTER TABLE reviews ADD CONSTRAINT fk_reviews_user_id FOREIGN KEY ("user_id") REFERENCES users (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_purchase_orders_created_by_id' 
        AND conrelid = 'purchase_orders'::regclass
    ) THEN
        ALTER TABLE purchase_orders ADD CONSTRAINT fk_purchase_orders_created_by_id FOREIGN KEY ("created_by_id") REFERENCES users (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_purchase_orders_destination_warehouse_id' 
        AND conrelid = 'purchase_orders'::regclass
    ) THEN
        ALTER TABLE purchase_orders ADD CONSTRAINT fk_purchase_orders_destination_warehouse_id FOREIGN KEY ("destination_warehouse_id") REFERENCES warehouses (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_purchase_orders_supplier_id' 
        AND conrelid = 'purchase_orders'::regclass
    ) THEN
        ALTER TABLE purchase_orders ADD CONSTRAINT fk_purchase_orders_supplier_id FOREIGN KEY ("supplier_id") REFERENCES suppliers (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_purchase_order_items_purchase_order_id' 
        AND conrelid = 'purchase_order_items'::regclass
    ) THEN
        ALTER TABLE purchase_order_items ADD CONSTRAINT fk_purchase_order_items_purchase_order_id FOREIGN KEY ("purchase_order_id") REFERENCES purchase_orders (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_purchase_order_items_variant_id' 
        AND conrelid = 'purchase_order_items'::regclass
    ) THEN
        ALTER TABLE purchase_order_items ADD CONSTRAINT fk_purchase_order_items_variant_id FOREIGN KEY ("variant_id") REFERENCES product_variants (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_return_requests_order_id' 
        AND conrelid = 'return_requests'::regclass
    ) THEN
        ALTER TABLE return_requests ADD CONSTRAINT fk_return_requests_order_id FOREIGN KEY ("order_id") REFERENCES orders (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_return_requests_refund_id' 
        AND conrelid = 'return_requests'::regclass
    ) THEN
        ALTER TABLE return_requests ADD CONSTRAINT fk_return_requests_refund_id FOREIGN KEY ("refund_id") REFERENCES refunds (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_return_requests_restock_warehouse_id' 
        AND conrelid = 'return_requests'::regclass
    ) THEN
        ALTER TABLE return_requests ADD CONSTRAINT fk_return_requests_restock_warehouse_id FOREIGN KEY ("restock_warehouse_id") REFERENCES warehouses (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_return_requests_user_id' 
        AND conrelid = 'return_requests'::regclass
    ) THEN
        ALTER TABLE return_requests ADD CONSTRAINT fk_return_requests_user_id FOREIGN KEY ("user_id") REFERENCES users (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_return_items_order_item_id' 
        AND conrelid = 'return_items'::regclass
    ) THEN
        ALTER TABLE return_items ADD CONSTRAINT fk_return_items_order_item_id FOREIGN KEY ("order_item_id") REFERENCES order_items (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_return_items_return_request_id' 
        AND conrelid = 'return_items'::regclass
    ) THEN
        ALTER TABLE return_items ADD CONSTRAINT fk_return_items_return_request_id FOREIGN KEY ("return_request_id") REFERENCES return_requests (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_shipments_order_id' 
        AND conrelid = 'shipments'::regclass
    ) THEN
        ALTER TABLE shipments ADD CONSTRAINT fk_shipments_order_id FOREIGN KEY ("order_id") REFERENCES orders (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_shipments_warehouse_id' 
        AND conrelid = 'shipments'::regclass
    ) THEN
        ALTER TABLE shipments ADD CONSTRAINT fk_shipments_warehouse_id FOREIGN KEY ("warehouse_id") REFERENCES warehouses (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_shipment_items_order_item_id' 
        AND conrelid = 'shipment_items'::regclass
    ) THEN
        ALTER TABLE shipment_items ADD CONSTRAINT fk_shipment_items_order_item_id FOREIGN KEY ("order_item_id") REFERENCES order_items (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_shipment_items_shipment_id' 
        AND conrelid = 'shipment_items'::regclass
    ) THEN
        ALTER TABLE shipment_items ADD CONSTRAINT fk_shipment_items_shipment_id FOREIGN KEY ("shipment_id") REFERENCES shipments (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_stock_items_variant_id' 
        AND conrelid = 'stock_items'::regclass
    ) THEN
        ALTER TABLE stock_items ADD CONSTRAINT fk_stock_items_variant_id FOREIGN KEY ("variant_id") REFERENCES product_variants (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_stock_items_warehouse_id' 
        AND conrelid = 'stock_items'::regclass
    ) THEN
        ALTER TABLE stock_items ADD CONSTRAINT fk_stock_items_warehouse_id FOREIGN KEY ("warehouse_id") REFERENCES warehouses (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_stock_movements_stock_item_id' 
        AND conrelid = 'stock_movements'::regclass
    ) THEN
        ALTER TABLE stock_movements ADD CONSTRAINT fk_stock_movements_stock_item_id FOREIGN KEY ("stock_item_id") REFERENCES stock_items (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_stock_reservations_cart_id' 
        AND conrelid = 'stock_reservations'::regclass
    ) THEN
        ALTER TABLE stock_reservations ADD CONSTRAINT fk_stock_reservations_cart_id FOREIGN KEY ("cart_id") REFERENCES carts (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_stock_reservations_order_id' 
        AND conrelid = 'stock_reservations'::regclass
    ) THEN
        ALTER TABLE stock_reservations ADD CONSTRAINT fk_stock_reservations_order_id FOREIGN KEY ("order_id") REFERENCES orders (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_stock_reservations_stock_item_id' 
        AND conrelid = 'stock_reservations'::regclass
    ) THEN
        ALTER TABLE stock_reservations ADD CONSTRAINT fk_stock_reservations_stock_item_id FOREIGN KEY ("stock_item_id") REFERENCES stock_items (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_stock_transfers_created_by_id' 
        AND conrelid = 'stock_transfers'::regclass
    ) THEN
        ALTER TABLE stock_transfers ADD CONSTRAINT fk_stock_transfers_created_by_id FOREIGN KEY ("created_by_id") REFERENCES users (id) ON DELETE SET NULL ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_stock_transfers_from_warehouse_id' 
        AND conrelid = 'stock_transfers'::regclass
    ) THEN
        ALTER TABLE stock_transfers ADD CONSTRAINT fk_stock_transfers_from_warehouse_id FOREIGN KEY ("from_warehouse_id") REFERENCES warehouses (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_stock_transfers_to_warehouse_id' 
        AND conrelid = 'stock_transfers'::regclass
    ) THEN
        ALTER TABLE stock_transfers ADD CONSTRAINT fk_stock_transfers_to_warehouse_id FOREIGN KEY ("to_warehouse_id") REFERENCES warehouses (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_stock_transfers_variant_id' 
        AND conrelid = 'stock_transfers'::regclass
    ) THEN
        ALTER TABLE stock_transfers ADD CONSTRAINT fk_stock_transfers_variant_id FOREIGN KEY ("variant_id") REFERENCES product_variants (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_webhook_deliveries_endpoint_id' 
        AND conrelid = 'webhook_deliveries'::regclass
    ) THEN
        ALTER TABLE webhook_deliveries ADD CONSTRAINT fk_webhook_deliveries_endpoint_id FOREIGN KEY ("endpoint_id") REFERENCES webhook_endpoints (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_wishlist_items_user_id' 
        AND conrelid = 'wishlist_items'::regclass
    ) THEN
        ALTER TABLE wishlist_items ADD CONSTRAINT fk_wishlist_items_user_id FOREIGN KEY ("user_id") REFERENCES users (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_wishlist_items_variant_id' 
        AND conrelid = 'wishlist_items'::regclass
    ) THEN
        ALTER TABLE wishlist_items ADD CONSTRAINT fk_wishlist_items_variant_id FOREIGN KEY ("variant_id") REFERENCES product_variants (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_categories_parent_id ON categories ("parent_id");

ALTER TABLE categories ADD CONSTRAINT chk_categories_not_self_parent CHECK (parent_id IS NULL OR parent_id <> id);

ALTER TABLE company_accounts ADD CONSTRAINT chk_company_accounts_status CHECK (status IN ('pending_review', 'approved', 'suspended'));

ALTER TABLE company_accounts ADD CONSTRAINT chk_company_accounts_terms CHECK (payment_terms IN ('prepaid', 'net_15', 'net_30', 'net_60'));

ALTER TABLE company_accounts ADD CONSTRAINT chk_company_accounts_credit CHECK (credit_limit_cents >= 0 AND credit_used_cents >= 0 AND credit_used_cents <= credit_limit_cents);

ALTER TABLE coupons ADD CONSTRAINT chk_coupons_discount_type CHECK (discount_type IN ('percentage', 'fixed_amount', 'free_shipping'));

ALTER TABLE coupons ADD CONSTRAINT chk_coupons_discount_value_pos CHECK (discount_value > 0);

ALTER TABLE coupons ADD CONSTRAINT chk_coupons_min_order_nonneg CHECK (min_order_cents >= 0);

ALTER TABLE coupons ADD CONSTRAINT chk_coupons_usage_bounds CHECK (usage_count >= 0 AND (usage_limit IS NULL OR usage_count <= usage_limit));

ALTER TABLE coupons ADD CONSTRAINT chk_coupons_per_user_pos CHECK (per_user_limit > 0);

ALTER TABLE loyalty_rules ADD CONSTRAINT chk_loyalty_rules_tier CHECK (min_tier IN ('standard', 'silver', 'gold', 'vip'));

ALTER TABLE loyalty_rules ADD CONSTRAINT chk_loyalty_rules_rates CHECK (points_per_dollar >= 1 AND bonus_percent >= 0);

CREATE INDEX IF NOT EXISTS idx_price_lists_company_id ON price_lists ("company_id");

CREATE INDEX IF NOT EXISTS idx_products_status_category ON products ("status", "category_id");

CREATE INDEX IF NOT EXISTS idx_products_brand_id ON products ("brand_id");

CREATE INDEX IF NOT EXISTS idx_products_category_id ON products ("category_id");

ALTER TABLE products ADD CONSTRAINT chk_products_status CHECK (status IN ('draft', 'active', 'archived'));

CREATE INDEX IF NOT EXISTS idx_collection_products_collection_id ON collection_products ("collection_id");

CREATE INDEX IF NOT EXISTS idx_collection_products_product_id ON collection_products ("product_id");

CREATE UNIQUE INDEX IF NOT EXISTS uniq_collection_products_collection_id_product_id ON collection_products ("collection_id", "product_id");

CREATE INDEX IF NOT EXISTS idx_variants_product_active ON product_variants ("product_id", "is_active");

CREATE INDEX IF NOT EXISTS idx_product_variants_product_id ON product_variants ("product_id");

ALTER TABLE product_variants ADD CONSTRAINT chk_variants_price_nonneg CHECK (price_cents >= 0);

ALTER TABLE product_variants ADD CONSTRAINT chk_variants_compare_at_gte_price CHECK (compare_at_cents IS NULL OR compare_at_cents >= price_cents);

ALTER TABLE product_variants ADD CONSTRAINT chk_variants_cost_nonneg CHECK (cost_cents IS NULL OR cost_cents >= 0);

ALTER TABLE product_variants ADD CONSTRAINT chk_variants_weight_nonneg CHECK (weight_grams >= 0);

CREATE INDEX IF NOT EXISTS idx_price_list_entries_price_list_id ON price_list_entries ("price_list_id");

CREATE INDEX IF NOT EXISTS idx_price_list_entries_variant_id ON price_list_entries ("variant_id");

CREATE UNIQUE INDEX IF NOT EXISTS uniq_price_list_entries_price_list_id_variant_id_min_quantity ON price_list_entries ("price_list_id", "variant_id", "min_quantity");

ALTER TABLE price_list_entries ADD CONSTRAINT chk_price_list_entries_bounds CHECK (min_quantity >= 1 AND unit_price_cents >= 0);

CREATE INDEX IF NOT EXISTS idx_product_images_product_id ON product_images ("product_id");

CREATE INDEX IF NOT EXISTS idx_product_images_variant_id ON product_images ("variant_id");

ALTER TABLE suppliers ADD CONSTRAINT chk_suppliers_status CHECK (status IN ('active', 'paused', 'inactive'));

ALTER TABLE suppliers ADD CONSTRAINT chk_suppliers_lead_time CHECK (lead_time_days >= 0);

CREATE INDEX IF NOT EXISTS idx_product_tags_product_id ON product_tags ("product_id");

CREATE INDEX IF NOT EXISTS idx_product_tags_tag_id ON product_tags ("tag_id");

CREATE UNIQUE INDEX IF NOT EXISTS uniq_product_tags_product_id_tag_id ON product_tags ("product_id", "tag_id");

ALTER TABLE users ADD CONSTRAINT chk_users_customer_tier CHECK (customer_tier IN ('standard', 'silver', 'gold', 'vip'));

ALTER TABLE users ADD CONSTRAINT chk_users_loyalty_points_nonneg CHECK (loyalty_points >= 0);

CREATE INDEX IF NOT EXISTS idx_addresses_user_type ON addresses ("user_id", "address_type");

CREATE INDEX IF NOT EXISTS idx_addresses_user_id ON addresses ("user_id");

ALTER TABLE addresses ADD CONSTRAINT chk_addresses_type CHECK (address_type IN ('shipping', 'billing'));

CREATE INDEX IF NOT EXISTS idx_back_in_stock_alerts_user_id ON back_in_stock_alerts ("user_id");

CREATE INDEX IF NOT EXISTS idx_back_in_stock_alerts_variant_id ON back_in_stock_alerts ("variant_id");

CREATE UNIQUE INDEX IF NOT EXISTS uniq_back_in_stock_alerts_email_variant_id ON back_in_stock_alerts ("email", "variant_id");

ALTER TABLE back_in_stock_alerts ADD CONSTRAINT chk_back_in_stock_status CHECK (status IN ('subscribed', 'notified', 'cancelled'));

CREATE INDEX IF NOT EXISTS idx_carts_user_id ON carts ("user_id");

CREATE INDEX IF NOT EXISTS idx_carts_coupon_id ON carts ("coupon_id");

ALTER TABLE carts ADD CONSTRAINT chk_carts_status CHECK (status IN ('active', 'converted', 'abandoned'));

CREATE INDEX IF NOT EXISTS idx_cart_items_cart_id ON cart_items ("cart_id");

CREATE INDEX IF NOT EXISTS idx_cart_items_variant_id ON cart_items ("variant_id");

CREATE UNIQUE INDEX IF NOT EXISTS uniq_cart_items_cart_id_variant_id ON cart_items ("cart_id", "variant_id");

ALTER TABLE cart_items ADD CONSTRAINT chk_cart_items_qty_range CHECK (quantity > 0 AND quantity <= 999);

ALTER TABLE cart_items ADD CONSTRAINT chk_cart_items_price_nonneg CHECK (unit_price_snapshot_cents >= 0);

CREATE INDEX IF NOT EXISTS idx_company_members_company_id ON company_members ("company_id");

CREATE INDEX IF NOT EXISTS idx_company_members_user_id ON company_members ("user_id");

CREATE UNIQUE INDEX IF NOT EXISTS uniq_company_members_company_id_user_id ON company_members ("company_id", "user_id");

ALTER TABLE company_members ADD CONSTRAINT chk_company_members_role CHECK (role IN ('buyer', 'approver', 'admin'));

CREATE INDEX IF NOT EXISTS idx_gift_cards_issued_to_user_id ON gift_cards ("issued_to_user_id");

ALTER TABLE gift_cards ADD CONSTRAINT chk_gift_cards_status CHECK (status IN ('active', 'depleted', 'disabled', 'expired'));

ALTER TABLE gift_cards ADD CONSTRAINT chk_gift_cards_balance CHECK (initial_balance_cents > 0 AND balance_cents >= 0 AND balance_cents <= initial_balance_cents);

CREATE INDEX IF NOT EXISTS idx_orders_user_placed ON orders ("user_id", "placed_at");

CREATE INDEX IF NOT EXISTS idx_orders_status_placed ON orders ("status", "placed_at");

CREATE INDEX IF NOT EXISTS idx_orders_user_id ON orders ("user_id");

ALTER TABLE orders ADD CONSTRAINT chk_orders_status CHECK (status IN ('pending_payment', 'paid', 'processing', 'partially_shipped', 'shipped', 'delivered', 'completed', 'cancelled', 'refunded'));

ALTER TABLE orders ADD CONSTRAINT chk_orders_payment_status CHECK (payment_status IN ('unpaid', 'authorized', 'paid', 'partially_refunded', 'refunded', 'voided'));

ALTER TABLE orders ADD CONSTRAINT chk_orders_fulfillment_status CHECK (fulfillment_status IN ('unfulfilled', 'partially_fulfilled', 'fulfilled', 'returned'));

ALTER TABLE orders ADD CONSTRAINT chk_orders_totals_nonneg CHECK (subtotal_cents >= 0 AND discount_cents >= 0 AND shipping_cents >= 0 AND tax_cents >= 0 AND total_cents >= 0);

CREATE INDEX IF NOT EXISTS idx_coupon_redemptions_coupon_user ON coupon_redemptions ("coupon_id", "user_id");

CREATE INDEX IF NOT EXISTS idx_coupon_redemptions_coupon_id ON coupon_redemptions ("coupon_id");

CREATE INDEX IF NOT EXISTS idx_coupon_redemptions_user_id ON coupon_redemptions ("user_id");

CREATE INDEX IF NOT EXISTS idx_coupon_redemptions_order_id ON coupon_redemptions ("order_id");

CREATE UNIQUE INDEX IF NOT EXISTS uniq_coupon_redemptions_coupon_id_order_id ON coupon_redemptions ("coupon_id", "order_id");

ALTER TABLE coupon_redemptions ADD CONSTRAINT chk_coupon_redemptions_nonneg CHECK (discount_applied_cents >= 0);

CREATE INDEX IF NOT EXISTS idx_gift_card_transactions_gift_card_id ON gift_card_transactions ("gift_card_id");

CREATE INDEX IF NOT EXISTS idx_gift_card_transactions_order_id ON gift_card_transactions ("order_id");

ALTER TABLE gift_card_transactions ADD CONSTRAINT chk_gift_card_tx_type CHECK (tx_type IN ('issue', 'redeem', 'refund', 'adjust', 'expire'));

ALTER TABLE gift_card_transactions ADD CONSTRAINT chk_gift_card_tx_delta_nonzero CHECK (amount_delta_cents <> 0 AND balance_after_cents >= 0);

CREATE INDEX IF NOT EXISTS idx_loyalty_transactions_user_id ON loyalty_transactions ("user_id");

CREATE INDEX IF NOT EXISTS idx_loyalty_transactions_order_id ON loyalty_transactions ("order_id");

ALTER TABLE loyalty_transactions ADD CONSTRAINT chk_loyalty_tx_type CHECK (tx_type IN ('earn', 'redeem', 'expire', 'adjust', 'tier_bonus'));

ALTER TABLE loyalty_transactions ADD CONSTRAINT chk_loyalty_tx_delta_nonzero CHECK (points_delta <> 0 AND balance_after >= 0);

CREATE INDEX IF NOT EXISTS idx_order_items_order_id ON order_items ("order_id");

CREATE INDEX IF NOT EXISTS idx_order_items_variant_id ON order_items ("variant_id");

ALTER TABLE order_items ADD CONSTRAINT chk_order_items_qty_pos CHECK (quantity > 0);

ALTER TABLE order_items ADD CONSTRAINT chk_order_items_fulfilled_bounds CHECK (fulfilled_quantity >= 0 AND fulfilled_quantity <= quantity);

ALTER TABLE order_items ADD CONSTRAINT chk_order_items_refunded_bounds CHECK (refunded_quantity >= 0 AND refunded_quantity <= quantity);

ALTER TABLE order_items ADD CONSTRAINT chk_order_items_money_nonneg CHECK (unit_price_cents >= 0 AND discount_cents >= 0 AND tax_cents >= 0 AND line_total_cents >= 0);

CREATE INDEX IF NOT EXISTS idx_payments_order_id ON payments ("order_id");

ALTER TABLE payments ADD CONSTRAINT chk_payments_status CHECK (status IN ('pending', 'authorized', 'captured', 'failed', 'voided', 'refunded'));

ALTER TABLE payments ADD CONSTRAINT chk_payments_amount_pos CHECK (amount_cents > 0);

CREATE INDEX IF NOT EXISTS idx_quote_requests_company_id ON quote_requests ("company_id");

CREATE INDEX IF NOT EXISTS idx_quote_requests_requested_by_id ON quote_requests ("requested_by_id");

ALTER TABLE quote_requests ADD CONSTRAINT chk_quote_requests_status CHECK (status IN ('draft', 'submitted', 'approved', 'converted', 'rejected', 'expired'));

ALTER TABLE quote_requests ADD CONSTRAINT chk_quote_requests_total CHECK (quoted_total_cents >= 0);

CREATE INDEX IF NOT EXISTS idx_refunds_payment_id ON refunds ("payment_id");

CREATE INDEX IF NOT EXISTS idx_refunds_order_id ON refunds ("order_id");

ALTER TABLE refunds ADD CONSTRAINT chk_refunds_status CHECK (status IN ('pending', 'succeeded', 'failed'));

ALTER TABLE refunds ADD CONSTRAINT chk_refunds_amount_pos CHECK (amount_cents > 0);

CREATE INDEX IF NOT EXISTS idx_reviews_product_id ON reviews ("product_id");

CREATE INDEX IF NOT EXISTS idx_reviews_user_id ON reviews ("user_id");

CREATE UNIQUE INDEX IF NOT EXISTS uniq_reviews_product_id_user_id ON reviews ("product_id", "user_id");

ALTER TABLE reviews ADD CONSTRAINT chk_reviews_rating_range CHECK (rating >= 1 AND rating <= 5);

ALTER TABLE reviews ADD CONSTRAINT chk_reviews_status CHECK (status IN ('pending', 'published', 'rejected'));

CREATE INDEX IF NOT EXISTS idx_purchase_orders_supplier_id ON purchase_orders ("supplier_id");

CREATE INDEX IF NOT EXISTS idx_purchase_orders_destination_warehouse_id ON purchase_orders ("destination_warehouse_id");

ALTER TABLE purchase_orders ADD CONSTRAINT chk_purchase_orders_status CHECK (status IN ('draft', 'submitted', 'partially_received', 'received', 'cancelled'));

ALTER TABLE purchase_orders ADD CONSTRAINT chk_purchase_orders_total CHECK (total_cost_cents >= 0);

CREATE INDEX IF NOT EXISTS idx_purchase_order_items_purchase_order_id ON purchase_order_items ("purchase_order_id");

CREATE INDEX IF NOT EXISTS idx_purchase_order_items_variant_id ON purchase_order_items ("variant_id");

CREATE UNIQUE INDEX IF NOT EXISTS uniq_purchase_order_items_purchase_order_id_variant_id ON purchase_order_items ("purchase_order_id", "variant_id");

ALTER TABLE purchase_order_items ADD CONSTRAINT chk_po_items_qty_bounds CHECK (quantity_ordered > 0 AND quantity_received >= 0 AND quantity_received <= quantity_ordered);

ALTER TABLE purchase_order_items ADD CONSTRAINT chk_po_items_cost_nonneg CHECK (unit_cost_cents >= 0);

CREATE INDEX IF NOT EXISTS idx_return_requests_order_id ON return_requests ("order_id");

CREATE INDEX IF NOT EXISTS idx_return_requests_user_id ON return_requests ("user_id");

ALTER TABLE return_requests ADD CONSTRAINT chk_return_requests_status CHECK (status IN ('requested', 'approved', 'received', 'refunded', 'rejected'));

CREATE INDEX IF NOT EXISTS idx_return_items_return_request_id ON return_items ("return_request_id");

CREATE INDEX IF NOT EXISTS idx_return_items_order_item_id ON return_items ("order_item_id");

CREATE UNIQUE INDEX IF NOT EXISTS uniq_return_items_return_request_id_order_item_id ON return_items ("return_request_id", "order_item_id");

ALTER TABLE return_items ADD CONSTRAINT chk_return_items_qty_pos CHECK (quantity > 0);

ALTER TABLE return_items ADD CONSTRAINT chk_return_items_condition CHECK (condition IN ('unopened', 'opened', 'damaged'));

CREATE INDEX IF NOT EXISTS idx_shipments_order_status ON shipments ("order_id", "status");

CREATE INDEX IF NOT EXISTS idx_shipments_order_id ON shipments ("order_id");

CREATE INDEX IF NOT EXISTS idx_shipments_warehouse_id ON shipments ("warehouse_id");

CREATE INDEX IF NOT EXISTS idx_shipments_tracking_number ON shipments ("tracking_number");

ALTER TABLE shipments ADD CONSTRAINT chk_shipments_status CHECK (status IN ('pending', 'packed', 'shipped', 'in_transit', 'delivered', 'failed'));

CREATE INDEX IF NOT EXISTS idx_shipment_items_shipment_id ON shipment_items ("shipment_id");

CREATE INDEX IF NOT EXISTS idx_shipment_items_order_item_id ON shipment_items ("order_item_id");

CREATE UNIQUE INDEX IF NOT EXISTS uniq_shipment_items_shipment_id_order_item_id ON shipment_items ("shipment_id", "order_item_id");

ALTER TABLE shipment_items ADD CONSTRAINT chk_shipment_items_qty_pos CHECK (quantity > 0);

CREATE INDEX IF NOT EXISTS idx_stock_items_warehouse_id ON stock_items ("warehouse_id");

CREATE INDEX IF NOT EXISTS idx_stock_items_variant_id ON stock_items ("variant_id");

CREATE UNIQUE INDEX IF NOT EXISTS uniq_stock_items_warehouse_id_variant_id ON stock_items ("warehouse_id", "variant_id");

ALTER TABLE stock_items ADD CONSTRAINT chk_stock_items_on_hand_nonneg CHECK (on_hand >= 0);

ALTER TABLE stock_items ADD CONSTRAINT chk_stock_items_reserved_nonneg CHECK (reserved >= 0);

ALTER TABLE stock_items ADD CONSTRAINT chk_stock_items_reserved_lte_on_hand CHECK (reserved <= on_hand);

ALTER TABLE stock_items ADD CONSTRAINT chk_stock_items_safety_nonneg CHECK (safety_stock >= 0);

CREATE INDEX IF NOT EXISTS idx_stock_movements_item_created ON stock_movements ("stock_item_id", "created_at");

CREATE INDEX IF NOT EXISTS idx_stock_movements_stock_item_id ON stock_movements ("stock_item_id");

ALTER TABLE stock_movements ADD CONSTRAINT chk_stock_mov_delta_nonzero CHECK (quantity_delta <> 0);

ALTER TABLE stock_movements ADD CONSTRAINT chk_stock_mov_type CHECK (movement_type IN ('receive', 'reserve', 'release', 'commit', 'adjust', 'return_restock', 'transfer_in', 'transfer_out'));

CREATE INDEX IF NOT EXISTS idx_stock_reservations_stock_item_id ON stock_reservations ("stock_item_id");

CREATE INDEX IF NOT EXISTS idx_stock_reservations_order_id ON stock_reservations ("order_id");

CREATE INDEX IF NOT EXISTS idx_stock_reservations_cart_id ON stock_reservations ("cart_id");

ALTER TABLE stock_reservations ADD CONSTRAINT chk_stock_res_qty_pos CHECK (quantity > 0);

ALTER TABLE stock_reservations ADD CONSTRAINT chk_stock_res_status CHECK (status IN ('active', 'committed', 'released', 'expired'));

CREATE INDEX IF NOT EXISTS idx_stock_transfers_from_warehouse_id ON stock_transfers ("from_warehouse_id");

CREATE INDEX IF NOT EXISTS idx_stock_transfers_to_warehouse_id ON stock_transfers ("to_warehouse_id");

CREATE INDEX IF NOT EXISTS idx_stock_transfers_variant_id ON stock_transfers ("variant_id");

ALTER TABLE stock_transfers ADD CONSTRAINT chk_stock_transfers_diff_wh CHECK (from_warehouse_id <> to_warehouse_id);

ALTER TABLE stock_transfers ADD CONSTRAINT chk_stock_transfers_qty_pos CHECK (quantity > 0);

ALTER TABLE stock_transfers ADD CONSTRAINT chk_stock_transfers_status CHECK (status IN ('draft', 'in_transit', 'completed', 'cancelled'));

ALTER TABLE webhook_endpoints ADD CONSTRAINT chk_webhook_endpoints_failures CHECK (failure_count >= 0);

CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_endpoint_id ON webhook_deliveries ("endpoint_id");

CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_event_type ON webhook_deliveries ("event_type");

ALTER TABLE webhook_deliveries ADD CONSTRAINT chk_webhook_deliveries_status CHECK (status IN ('pending', 'delivered', 'failed'));

CREATE INDEX IF NOT EXISTS idx_wishlist_items_user_id ON wishlist_items ("user_id");

CREATE INDEX IF NOT EXISTS idx_wishlist_items_variant_id ON wishlist_items ("variant_id");

CREATE UNIQUE INDEX IF NOT EXISTS uniq_wishlist_items_user_id_variant_id ON wishlist_items ("user_id", "variant_id");


-- gosaz:down
DROP INDEX IF EXISTS uniq_wishlist_items_user_id_variant_id;

DROP INDEX IF EXISTS idx_wishlist_items_variant_id;

DROP INDEX IF EXISTS idx_wishlist_items_user_id;

ALTER TABLE webhook_deliveries DROP CONSTRAINT IF EXISTS chk_webhook_deliveries_status;

DROP INDEX IF EXISTS idx_webhook_deliveries_event_type;

DROP INDEX IF EXISTS idx_webhook_deliveries_endpoint_id;

ALTER TABLE webhook_endpoints DROP CONSTRAINT IF EXISTS chk_webhook_endpoints_failures;

ALTER TABLE stock_transfers DROP CONSTRAINT IF EXISTS chk_stock_transfers_status;

ALTER TABLE stock_transfers DROP CONSTRAINT IF EXISTS chk_stock_transfers_qty_pos;

ALTER TABLE stock_transfers DROP CONSTRAINT IF EXISTS chk_stock_transfers_diff_wh;

DROP INDEX IF EXISTS idx_stock_transfers_variant_id;

DROP INDEX IF EXISTS idx_stock_transfers_to_warehouse_id;

DROP INDEX IF EXISTS idx_stock_transfers_from_warehouse_id;

ALTER TABLE stock_reservations DROP CONSTRAINT IF EXISTS chk_stock_res_status;

ALTER TABLE stock_reservations DROP CONSTRAINT IF EXISTS chk_stock_res_qty_pos;

DROP INDEX IF EXISTS idx_stock_reservations_cart_id;

DROP INDEX IF EXISTS idx_stock_reservations_order_id;

DROP INDEX IF EXISTS idx_stock_reservations_stock_item_id;

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS chk_stock_mov_type;

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS chk_stock_mov_delta_nonzero;

DROP INDEX IF EXISTS idx_stock_movements_stock_item_id;

DROP INDEX IF EXISTS idx_stock_movements_item_created;

ALTER TABLE stock_items DROP CONSTRAINT IF EXISTS chk_stock_items_safety_nonneg;

ALTER TABLE stock_items DROP CONSTRAINT IF EXISTS chk_stock_items_reserved_lte_on_hand;

ALTER TABLE stock_items DROP CONSTRAINT IF EXISTS chk_stock_items_reserved_nonneg;

ALTER TABLE stock_items DROP CONSTRAINT IF EXISTS chk_stock_items_on_hand_nonneg;

DROP INDEX IF EXISTS uniq_stock_items_warehouse_id_variant_id;

DROP INDEX IF EXISTS idx_stock_items_variant_id;

DROP INDEX IF EXISTS idx_stock_items_warehouse_id;

ALTER TABLE shipment_items DROP CONSTRAINT IF EXISTS chk_shipment_items_qty_pos;

DROP INDEX IF EXISTS uniq_shipment_items_shipment_id_order_item_id;

DROP INDEX IF EXISTS idx_shipment_items_order_item_id;

DROP INDEX IF EXISTS idx_shipment_items_shipment_id;

ALTER TABLE shipments DROP CONSTRAINT IF EXISTS chk_shipments_status;

DROP INDEX IF EXISTS idx_shipments_tracking_number;

DROP INDEX IF EXISTS idx_shipments_warehouse_id;

DROP INDEX IF EXISTS idx_shipments_order_id;

DROP INDEX IF EXISTS idx_shipments_order_status;

ALTER TABLE return_items DROP CONSTRAINT IF EXISTS chk_return_items_condition;

ALTER TABLE return_items DROP CONSTRAINT IF EXISTS chk_return_items_qty_pos;

DROP INDEX IF EXISTS uniq_return_items_return_request_id_order_item_id;

DROP INDEX IF EXISTS idx_return_items_order_item_id;

DROP INDEX IF EXISTS idx_return_items_return_request_id;

ALTER TABLE return_requests DROP CONSTRAINT IF EXISTS chk_return_requests_status;

DROP INDEX IF EXISTS idx_return_requests_user_id;

DROP INDEX IF EXISTS idx_return_requests_order_id;

ALTER TABLE purchase_order_items DROP CONSTRAINT IF EXISTS chk_po_items_cost_nonneg;

ALTER TABLE purchase_order_items DROP CONSTRAINT IF EXISTS chk_po_items_qty_bounds;

DROP INDEX IF EXISTS uniq_purchase_order_items_purchase_order_id_variant_id;

DROP INDEX IF EXISTS idx_purchase_order_items_variant_id;

DROP INDEX IF EXISTS idx_purchase_order_items_purchase_order_id;

ALTER TABLE purchase_orders DROP CONSTRAINT IF EXISTS chk_purchase_orders_total;

ALTER TABLE purchase_orders DROP CONSTRAINT IF EXISTS chk_purchase_orders_status;

DROP INDEX IF EXISTS idx_purchase_orders_destination_warehouse_id;

DROP INDEX IF EXISTS idx_purchase_orders_supplier_id;

ALTER TABLE reviews DROP CONSTRAINT IF EXISTS chk_reviews_status;

ALTER TABLE reviews DROP CONSTRAINT IF EXISTS chk_reviews_rating_range;

DROP INDEX IF EXISTS uniq_reviews_product_id_user_id;

DROP INDEX IF EXISTS idx_reviews_user_id;

DROP INDEX IF EXISTS idx_reviews_product_id;

ALTER TABLE refunds DROP CONSTRAINT IF EXISTS chk_refunds_amount_pos;

ALTER TABLE refunds DROP CONSTRAINT IF EXISTS chk_refunds_status;

DROP INDEX IF EXISTS idx_refunds_order_id;

DROP INDEX IF EXISTS idx_refunds_payment_id;

ALTER TABLE quote_requests DROP CONSTRAINT IF EXISTS chk_quote_requests_total;

ALTER TABLE quote_requests DROP CONSTRAINT IF EXISTS chk_quote_requests_status;

DROP INDEX IF EXISTS idx_quote_requests_requested_by_id;

DROP INDEX IF EXISTS idx_quote_requests_company_id;

ALTER TABLE payments DROP CONSTRAINT IF EXISTS chk_payments_amount_pos;

ALTER TABLE payments DROP CONSTRAINT IF EXISTS chk_payments_status;

DROP INDEX IF EXISTS idx_payments_order_id;

ALTER TABLE order_items DROP CONSTRAINT IF EXISTS chk_order_items_money_nonneg;

ALTER TABLE order_items DROP CONSTRAINT IF EXISTS chk_order_items_refunded_bounds;

ALTER TABLE order_items DROP CONSTRAINT IF EXISTS chk_order_items_fulfilled_bounds;

ALTER TABLE order_items DROP CONSTRAINT IF EXISTS chk_order_items_qty_pos;

DROP INDEX IF EXISTS idx_order_items_variant_id;

DROP INDEX IF EXISTS idx_order_items_order_id;

ALTER TABLE loyalty_transactions DROP CONSTRAINT IF EXISTS chk_loyalty_tx_delta_nonzero;

ALTER TABLE loyalty_transactions DROP CONSTRAINT IF EXISTS chk_loyalty_tx_type;

DROP INDEX IF EXISTS idx_loyalty_transactions_order_id;

DROP INDEX IF EXISTS idx_loyalty_transactions_user_id;

ALTER TABLE gift_card_transactions DROP CONSTRAINT IF EXISTS chk_gift_card_tx_delta_nonzero;

ALTER TABLE gift_card_transactions DROP CONSTRAINT IF EXISTS chk_gift_card_tx_type;

DROP INDEX IF EXISTS idx_gift_card_transactions_order_id;

DROP INDEX IF EXISTS idx_gift_card_transactions_gift_card_id;

ALTER TABLE coupon_redemptions DROP CONSTRAINT IF EXISTS chk_coupon_redemptions_nonneg;

DROP INDEX IF EXISTS uniq_coupon_redemptions_coupon_id_order_id;

DROP INDEX IF EXISTS idx_coupon_redemptions_order_id;

DROP INDEX IF EXISTS idx_coupon_redemptions_user_id;

DROP INDEX IF EXISTS idx_coupon_redemptions_coupon_id;

DROP INDEX IF EXISTS idx_coupon_redemptions_coupon_user;

ALTER TABLE orders DROP CONSTRAINT IF EXISTS chk_orders_totals_nonneg;

ALTER TABLE orders DROP CONSTRAINT IF EXISTS chk_orders_fulfillment_status;

ALTER TABLE orders DROP CONSTRAINT IF EXISTS chk_orders_payment_status;

ALTER TABLE orders DROP CONSTRAINT IF EXISTS chk_orders_status;

DROP INDEX IF EXISTS idx_orders_user_id;

DROP INDEX IF EXISTS idx_orders_status_placed;

DROP INDEX IF EXISTS idx_orders_user_placed;

ALTER TABLE gift_cards DROP CONSTRAINT IF EXISTS chk_gift_cards_balance;

ALTER TABLE gift_cards DROP CONSTRAINT IF EXISTS chk_gift_cards_status;

DROP INDEX IF EXISTS idx_gift_cards_issued_to_user_id;

ALTER TABLE company_members DROP CONSTRAINT IF EXISTS chk_company_members_role;

DROP INDEX IF EXISTS uniq_company_members_company_id_user_id;

DROP INDEX IF EXISTS idx_company_members_user_id;

DROP INDEX IF EXISTS idx_company_members_company_id;

ALTER TABLE cart_items DROP CONSTRAINT IF EXISTS chk_cart_items_price_nonneg;

ALTER TABLE cart_items DROP CONSTRAINT IF EXISTS chk_cart_items_qty_range;

DROP INDEX IF EXISTS uniq_cart_items_cart_id_variant_id;

DROP INDEX IF EXISTS idx_cart_items_variant_id;

DROP INDEX IF EXISTS idx_cart_items_cart_id;

ALTER TABLE carts DROP CONSTRAINT IF EXISTS chk_carts_status;

DROP INDEX IF EXISTS idx_carts_coupon_id;

DROP INDEX IF EXISTS idx_carts_user_id;

ALTER TABLE back_in_stock_alerts DROP CONSTRAINT IF EXISTS chk_back_in_stock_status;

DROP INDEX IF EXISTS uniq_back_in_stock_alerts_email_variant_id;

DROP INDEX IF EXISTS idx_back_in_stock_alerts_variant_id;

DROP INDEX IF EXISTS idx_back_in_stock_alerts_user_id;

ALTER TABLE addresses DROP CONSTRAINT IF EXISTS chk_addresses_type;

DROP INDEX IF EXISTS idx_addresses_user_id;

DROP INDEX IF EXISTS idx_addresses_user_type;

ALTER TABLE users DROP CONSTRAINT IF EXISTS chk_users_loyalty_points_nonneg;

ALTER TABLE users DROP CONSTRAINT IF EXISTS chk_users_customer_tier;

DROP INDEX IF EXISTS uniq_product_tags_product_id_tag_id;

DROP INDEX IF EXISTS idx_product_tags_tag_id;

DROP INDEX IF EXISTS idx_product_tags_product_id;

ALTER TABLE suppliers DROP CONSTRAINT IF EXISTS chk_suppliers_lead_time;

ALTER TABLE suppliers DROP CONSTRAINT IF EXISTS chk_suppliers_status;

DROP INDEX IF EXISTS idx_product_images_variant_id;

DROP INDEX IF EXISTS idx_product_images_product_id;

ALTER TABLE price_list_entries DROP CONSTRAINT IF EXISTS chk_price_list_entries_bounds;

DROP INDEX IF EXISTS uniq_price_list_entries_price_list_id_variant_id_min_quantity;

DROP INDEX IF EXISTS idx_price_list_entries_variant_id;

DROP INDEX IF EXISTS idx_price_list_entries_price_list_id;

ALTER TABLE product_variants DROP CONSTRAINT IF EXISTS chk_variants_weight_nonneg;

ALTER TABLE product_variants DROP CONSTRAINT IF EXISTS chk_variants_cost_nonneg;

ALTER TABLE product_variants DROP CONSTRAINT IF EXISTS chk_variants_compare_at_gte_price;

ALTER TABLE product_variants DROP CONSTRAINT IF EXISTS chk_variants_price_nonneg;

DROP INDEX IF EXISTS idx_product_variants_product_id;

DROP INDEX IF EXISTS idx_variants_product_active;

DROP INDEX IF EXISTS uniq_collection_products_collection_id_product_id;

DROP INDEX IF EXISTS idx_collection_products_product_id;

DROP INDEX IF EXISTS idx_collection_products_collection_id;

ALTER TABLE products DROP CONSTRAINT IF EXISTS chk_products_status;

DROP INDEX IF EXISTS idx_products_category_id;

DROP INDEX IF EXISTS idx_products_brand_id;

DROP INDEX IF EXISTS idx_products_status_category;

DROP INDEX IF EXISTS idx_price_lists_company_id;

ALTER TABLE loyalty_rules DROP CONSTRAINT IF EXISTS chk_loyalty_rules_rates;

ALTER TABLE loyalty_rules DROP CONSTRAINT IF EXISTS chk_loyalty_rules_tier;

ALTER TABLE coupons DROP CONSTRAINT IF EXISTS chk_coupons_per_user_pos;

ALTER TABLE coupons DROP CONSTRAINT IF EXISTS chk_coupons_usage_bounds;

ALTER TABLE coupons DROP CONSTRAINT IF EXISTS chk_coupons_min_order_nonneg;

ALTER TABLE coupons DROP CONSTRAINT IF EXISTS chk_coupons_discount_value_pos;

ALTER TABLE coupons DROP CONSTRAINT IF EXISTS chk_coupons_discount_type;

ALTER TABLE company_accounts DROP CONSTRAINT IF EXISTS chk_company_accounts_credit;

ALTER TABLE company_accounts DROP CONSTRAINT IF EXISTS chk_company_accounts_terms;

ALTER TABLE company_accounts DROP CONSTRAINT IF EXISTS chk_company_accounts_status;

ALTER TABLE categories DROP CONSTRAINT IF EXISTS chk_categories_not_self_parent;

DROP INDEX IF EXISTS idx_categories_parent_id;

ALTER TABLE wishlist_items DROP CONSTRAINT IF EXISTS fk_wishlist_items_variant_id;

ALTER TABLE wishlist_items DROP CONSTRAINT IF EXISTS fk_wishlist_items_user_id;

ALTER TABLE webhook_deliveries DROP CONSTRAINT IF EXISTS fk_webhook_deliveries_endpoint_id;

ALTER TABLE stock_transfers DROP CONSTRAINT IF EXISTS fk_stock_transfers_variant_id;

ALTER TABLE stock_transfers DROP CONSTRAINT IF EXISTS fk_stock_transfers_to_warehouse_id;

ALTER TABLE stock_transfers DROP CONSTRAINT IF EXISTS fk_stock_transfers_from_warehouse_id;

ALTER TABLE stock_transfers DROP CONSTRAINT IF EXISTS fk_stock_transfers_created_by_id;

ALTER TABLE stock_reservations DROP CONSTRAINT IF EXISTS fk_stock_reservations_stock_item_id;

ALTER TABLE stock_reservations DROP CONSTRAINT IF EXISTS fk_stock_reservations_order_id;

ALTER TABLE stock_reservations DROP CONSTRAINT IF EXISTS fk_stock_reservations_cart_id;

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS fk_stock_movements_stock_item_id;

ALTER TABLE stock_items DROP CONSTRAINT IF EXISTS fk_stock_items_warehouse_id;

ALTER TABLE stock_items DROP CONSTRAINT IF EXISTS fk_stock_items_variant_id;

ALTER TABLE shipment_items DROP CONSTRAINT IF EXISTS fk_shipment_items_shipment_id;

ALTER TABLE shipment_items DROP CONSTRAINT IF EXISTS fk_shipment_items_order_item_id;

ALTER TABLE shipments DROP CONSTRAINT IF EXISTS fk_shipments_warehouse_id;

ALTER TABLE shipments DROP CONSTRAINT IF EXISTS fk_shipments_order_id;

ALTER TABLE return_items DROP CONSTRAINT IF EXISTS fk_return_items_return_request_id;

ALTER TABLE return_items DROP CONSTRAINT IF EXISTS fk_return_items_order_item_id;

ALTER TABLE return_requests DROP CONSTRAINT IF EXISTS fk_return_requests_user_id;

ALTER TABLE return_requests DROP CONSTRAINT IF EXISTS fk_return_requests_restock_warehouse_id;

ALTER TABLE return_requests DROP CONSTRAINT IF EXISTS fk_return_requests_refund_id;

ALTER TABLE return_requests DROP CONSTRAINT IF EXISTS fk_return_requests_order_id;

ALTER TABLE purchase_order_items DROP CONSTRAINT IF EXISTS fk_purchase_order_items_variant_id;

ALTER TABLE purchase_order_items DROP CONSTRAINT IF EXISTS fk_purchase_order_items_purchase_order_id;

ALTER TABLE purchase_orders DROP CONSTRAINT IF EXISTS fk_purchase_orders_supplier_id;

ALTER TABLE purchase_orders DROP CONSTRAINT IF EXISTS fk_purchase_orders_destination_warehouse_id;

ALTER TABLE purchase_orders DROP CONSTRAINT IF EXISTS fk_purchase_orders_created_by_id;

ALTER TABLE reviews DROP CONSTRAINT IF EXISTS fk_reviews_user_id;

ALTER TABLE reviews DROP CONSTRAINT IF EXISTS fk_reviews_product_id;

ALTER TABLE reviews DROP CONSTRAINT IF EXISTS fk_reviews_order_item_id;

ALTER TABLE refunds DROP CONSTRAINT IF EXISTS fk_refunds_payment_id;

ALTER TABLE refunds DROP CONSTRAINT IF EXISTS fk_refunds_order_id;

ALTER TABLE refunds DROP CONSTRAINT IF EXISTS fk_refunds_created_by_id;

ALTER TABLE quote_requests DROP CONSTRAINT IF EXISTS fk_quote_requests_requested_by_id;

ALTER TABLE quote_requests DROP CONSTRAINT IF EXISTS fk_quote_requests_converted_order_id;

ALTER TABLE quote_requests DROP CONSTRAINT IF EXISTS fk_quote_requests_company_id;

ALTER TABLE payments DROP CONSTRAINT IF EXISTS fk_payments_order_id;

ALTER TABLE order_items DROP CONSTRAINT IF EXISTS fk_order_items_variant_id;

ALTER TABLE order_items DROP CONSTRAINT IF EXISTS fk_order_items_order_id;

ALTER TABLE loyalty_transactions DROP CONSTRAINT IF EXISTS fk_loyalty_transactions_user_id;

ALTER TABLE loyalty_transactions DROP CONSTRAINT IF EXISTS fk_loyalty_transactions_order_id;

ALTER TABLE gift_card_transactions DROP CONSTRAINT IF EXISTS fk_gift_card_transactions_order_id;

ALTER TABLE gift_card_transactions DROP CONSTRAINT IF EXISTS fk_gift_card_transactions_gift_card_id;

ALTER TABLE coupon_redemptions DROP CONSTRAINT IF EXISTS fk_coupon_redemptions_user_id;

ALTER TABLE coupon_redemptions DROP CONSTRAINT IF EXISTS fk_coupon_redemptions_order_id;

ALTER TABLE coupon_redemptions DROP CONSTRAINT IF EXISTS fk_coupon_redemptions_coupon_id;

ALTER TABLE orders DROP CONSTRAINT IF EXISTS fk_orders_user_id;

ALTER TABLE gift_cards DROP CONSTRAINT IF EXISTS fk_gift_cards_issued_to_user_id;

ALTER TABLE company_members DROP CONSTRAINT IF EXISTS fk_company_members_user_id;

ALTER TABLE company_members DROP CONSTRAINT IF EXISTS fk_company_members_company_id;

ALTER TABLE cart_items DROP CONSTRAINT IF EXISTS fk_cart_items_variant_id;

ALTER TABLE cart_items DROP CONSTRAINT IF EXISTS fk_cart_items_cart_id;

ALTER TABLE carts DROP CONSTRAINT IF EXISTS fk_carts_user_id;

ALTER TABLE carts DROP CONSTRAINT IF EXISTS fk_carts_coupon_id;

ALTER TABLE back_in_stock_alerts DROP CONSTRAINT IF EXISTS fk_back_in_stock_alerts_variant_id;

ALTER TABLE back_in_stock_alerts DROP CONSTRAINT IF EXISTS fk_back_in_stock_alerts_user_id;

ALTER TABLE addresses DROP CONSTRAINT IF EXISTS fk_addresses_user_id;

ALTER TABLE product_tags DROP CONSTRAINT IF EXISTS fk_product_tags_tag_id;

ALTER TABLE product_tags DROP CONSTRAINT IF EXISTS fk_product_tags_product_id;

ALTER TABLE product_images DROP CONSTRAINT IF EXISTS fk_product_images_variant_id;

ALTER TABLE product_images DROP CONSTRAINT IF EXISTS fk_product_images_product_id;

ALTER TABLE price_list_entries DROP CONSTRAINT IF EXISTS fk_price_list_entries_variant_id;

ALTER TABLE price_list_entries DROP CONSTRAINT IF EXISTS fk_price_list_entries_price_list_id;

ALTER TABLE product_variants DROP CONSTRAINT IF EXISTS fk_product_variants_product_id;

ALTER TABLE collection_products DROP CONSTRAINT IF EXISTS fk_collection_products_product_id;

ALTER TABLE collection_products DROP CONSTRAINT IF EXISTS fk_collection_products_collection_id;

ALTER TABLE products DROP CONSTRAINT IF EXISTS fk_products_category_id;

ALTER TABLE products DROP CONSTRAINT IF EXISTS fk_products_brand_id;

ALTER TABLE price_lists DROP CONSTRAINT IF EXISTS fk_price_lists_company_id;

ALTER TABLE categories DROP CONSTRAINT IF EXISTS fk_categories_parent_id;

COMMENT ON TABLE "wishlist_items" IS NULL;

COMMENT ON COLUMN "webhook_deliveries"."payload" IS NULL;

COMMENT ON TABLE "webhook_deliveries" IS NULL;

COMMENT ON COLUMN "webhook_endpoints"."subscribed_events" IS NULL;

COMMENT ON COLUMN "webhook_endpoints"."secret" IS NULL;

COMMENT ON TABLE "webhook_endpoints" IS NULL;

COMMENT ON TABLE "stock_transfers" IS NULL;

COMMENT ON COLUMN "stock_reservations"."status" IS NULL;

COMMENT ON TABLE "stock_reservations" IS NULL;

COMMENT ON COLUMN "stock_movements"."movement_type" IS NULL;

COMMENT ON TABLE "stock_movements" IS NULL;

COMMENT ON COLUMN "stock_items"."version" IS NULL;

COMMENT ON COLUMN "stock_items"."safety_stock" IS NULL;

COMMENT ON COLUMN "stock_items"."reserved" IS NULL;

COMMENT ON COLUMN "stock_items"."on_hand" IS NULL;

COMMENT ON TABLE "stock_items" IS NULL;

COMMENT ON TABLE "shipment_items" IS NULL;

COMMENT ON TABLE "shipments" IS NULL;

COMMENT ON TABLE "return_items" IS NULL;

COMMENT ON TABLE "return_requests" IS NULL;

COMMENT ON TABLE "purchase_order_items" IS NULL;

COMMENT ON TABLE "purchase_orders" IS NULL;

COMMENT ON COLUMN "warehouses"."priority" IS NULL;

COMMENT ON TABLE "warehouses" IS NULL;

COMMENT ON COLUMN "reviews"."order_item_id" IS NULL;

COMMENT ON TABLE "reviews" IS NULL;

COMMENT ON TABLE "refunds" IS NULL;

COMMENT ON COLUMN "quote_requests"."requested_items" IS NULL;

COMMENT ON TABLE "quote_requests" IS NULL;

COMMENT ON TABLE "payments" IS NULL;

COMMENT ON TABLE "order_items" IS NULL;

COMMENT ON TABLE "loyalty_transactions" IS NULL;

COMMENT ON TABLE "gift_card_transactions" IS NULL;

COMMENT ON TABLE "coupon_redemptions" IS NULL;

COMMENT ON COLUMN "orders"."billing_address" IS NULL;

COMMENT ON COLUMN "orders"."shipping_address" IS NULL;

COMMENT ON TABLE "orders" IS NULL;

COMMENT ON COLUMN "gift_cards"."metadata" IS NULL;

COMMENT ON COLUMN "gift_cards"."balance_cents" IS NULL;

COMMENT ON COLUMN "gift_cards"."code" IS NULL;

COMMENT ON TABLE "gift_cards" IS NULL;

COMMENT ON COLUMN "company_members"."spending_limit_cents" IS NULL;

COMMENT ON TABLE "company_members" IS NULL;

COMMENT ON TABLE "cart_items" IS NULL;

COMMENT ON COLUMN "carts"."status" IS NULL;

COMMENT ON TABLE "carts" IS NULL;

COMMENT ON TABLE "back_in_stock_alerts" IS NULL;

COMMENT ON COLUMN "addresses"."country_code" IS NULL;

COMMENT ON COLUMN "addresses"."address_type" IS NULL;

COMMENT ON TABLE "addresses" IS NULL;

COMMENT ON COLUMN "users"."default_currency" IS NULL;

COMMENT ON COLUMN "users"."marketing_opt_in" IS NULL;

COMMENT ON COLUMN "users"."loyalty_points" IS NULL;

COMMENT ON COLUMN "users"."customer_tier" IS NULL;

COMMENT ON COLUMN "users"."phone" IS NULL;

COMMENT ON COLUMN "users"."display_name" IS NULL;

COMMENT ON TABLE "product_tags" IS NULL;

COMMENT ON TABLE "tags" IS NULL;

COMMENT ON COLUMN "suppliers"."metadata" IS NULL;

COMMENT ON TABLE "suppliers" IS NULL;

COMMENT ON TABLE "product_images" IS NULL;

COMMENT ON TABLE "price_list_entries" IS NULL;

COMMENT ON COLUMN "product_variants"."options" IS NULL;

COMMENT ON COLUMN "product_variants"."cost_cents" IS NULL;

COMMENT ON COLUMN "product_variants"."compare_at_cents" IS NULL;

COMMENT ON COLUMN "product_variants"."price_cents" IS NULL;

COMMENT ON TABLE "product_variants" IS NULL;

COMMENT ON TABLE "collection_products" IS NULL;

COMMENT ON COLUMN "products"."attributes" IS NULL;

COMMENT ON COLUMN "products"."status" IS NULL;

COMMENT ON TABLE "products" IS NULL;

COMMENT ON COLUMN "price_lists"."priority" IS NULL;

COMMENT ON TABLE "price_lists" IS NULL;

COMMENT ON COLUMN "loyalty_rules"."bonus_percent" IS NULL;

COMMENT ON TABLE "loyalty_rules" IS NULL;

COMMENT ON COLUMN "coupons"."discount_value" IS NULL;

COMMENT ON COLUMN "coupons"."discount_type" IS NULL;

COMMENT ON COLUMN "coupons"."code" IS NULL;

COMMENT ON TABLE "coupons" IS NULL;

COMMENT ON COLUMN "company_accounts"."metadata" IS NULL;

COMMENT ON COLUMN "company_accounts"."credit_used_cents" IS NULL;

COMMENT ON COLUMN "company_accounts"."credit_limit_cents" IS NULL;

COMMENT ON TABLE "company_accounts" IS NULL;

COMMENT ON TABLE "collections" IS NULL;

COMMENT ON TABLE "categories" IS NULL;

COMMENT ON TABLE "brands" IS NULL;

ALTER TABLE users DROP COLUMN IF EXISTS default_currency;

ALTER TABLE users DROP COLUMN IF EXISTS marketing_opt_in;

ALTER TABLE users DROP COLUMN IF EXISTS loyalty_points;

ALTER TABLE users DROP COLUMN IF EXISTS customer_tier;

ALTER TABLE users DROP COLUMN IF EXISTS phone;

ALTER TABLE users DROP COLUMN IF EXISTS display_name;

DROP TABLE IF EXISTS wishlist_items CASCADE;

DROP TABLE IF EXISTS webhook_deliveries CASCADE;

DROP TABLE IF EXISTS webhook_endpoints CASCADE;

DROP TABLE IF EXISTS stock_transfers CASCADE;

DROP TABLE IF EXISTS stock_reservations CASCADE;

DROP TABLE IF EXISTS stock_movements CASCADE;

DROP TABLE IF EXISTS stock_items CASCADE;

DROP TABLE IF EXISTS shipment_items CASCADE;

DROP TABLE IF EXISTS shipments CASCADE;

DROP TABLE IF EXISTS return_items CASCADE;

DROP TABLE IF EXISTS return_requests CASCADE;

DROP TABLE IF EXISTS purchase_order_items CASCADE;

DROP TABLE IF EXISTS purchase_orders CASCADE;

DROP TABLE IF EXISTS warehouses CASCADE;

DROP TABLE IF EXISTS reviews CASCADE;

DROP TABLE IF EXISTS refunds CASCADE;

DROP TABLE IF EXISTS quote_requests CASCADE;

DROP TABLE IF EXISTS payments CASCADE;

DROP TABLE IF EXISTS order_items CASCADE;

DROP TABLE IF EXISTS loyalty_transactions CASCADE;

DROP TABLE IF EXISTS gift_card_transactions CASCADE;

DROP TABLE IF EXISTS coupon_redemptions CASCADE;

DROP TABLE IF EXISTS orders CASCADE;

DROP TABLE IF EXISTS gift_cards CASCADE;

DROP TABLE IF EXISTS company_members CASCADE;

DROP TABLE IF EXISTS cart_items CASCADE;

DROP TABLE IF EXISTS carts CASCADE;

DROP TABLE IF EXISTS back_in_stock_alerts CASCADE;

DROP TABLE IF EXISTS addresses CASCADE;

DROP TABLE IF EXISTS product_tags CASCADE;

DROP TABLE IF EXISTS tags CASCADE;

DROP TABLE IF EXISTS suppliers CASCADE;

DROP TABLE IF EXISTS product_images CASCADE;

DROP TABLE IF EXISTS price_list_entries CASCADE;

DROP TABLE IF EXISTS product_variants CASCADE;

DROP TABLE IF EXISTS collection_products CASCADE;

DROP TABLE IF EXISTS products CASCADE;

DROP TABLE IF EXISTS price_lists CASCADE;

DROP TABLE IF EXISTS loyalty_rules CASCADE;

DROP TABLE IF EXISTS coupons CASCADE;

DROP TABLE IF EXISTS company_accounts CASCADE;

DROP TABLE IF EXISTS collections CASCADE;

DROP TABLE IF EXISTS categories CASCADE;

DROP TABLE IF EXISTS brands CASCADE;
