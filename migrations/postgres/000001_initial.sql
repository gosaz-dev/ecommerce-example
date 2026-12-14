-- Create table: addresses
CREATE TABLE IF NOT EXISTS addresses (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "customer_id" BIGINT NOT NULL,
    "label" VARCHAR(40) NOT NULL DEFAULT 'Home',
    "recipient_name" VARCHAR(150) NOT NULL,
    "phone" VARCHAR(32),
    "line1" VARCHAR(255) NOT NULL,
    "line2" VARCHAR(255),
    "city" VARCHAR(120) NOT NULL,
    "state" VARCHAR(120),
    "postal_code" VARCHAR(32) NOT NULL,
    "country_code" VARCHAR(2) NOT NULL DEFAULT 'US',
    "is_default_shipping" BOOLEAN NOT NULL DEFAULT FALSE,
    "is_default_billing" BOOLEAN NOT NULL DEFAULT FALSE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: api_keys
CREATE TABLE IF NOT EXISTS api_keys (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "user_id" BIGINT NOT NULL,
    "name" VARCHAR(100) DEFAULT '',
    "key_hash" VARCHAR(64) NOT NULL UNIQUE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL
);

-- Create table: cart_items
CREATE TABLE IF NOT EXISTS cart_items (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "cart_id" BIGINT NOT NULL,
    "product_id" BIGINT NOT NULL,
    "variant_id" BIGINT,
    "quantity" INTEGER NOT NULL DEFAULT 1,
    "unit_price" NUMERIC(10,2) NOT NULL,
    "line_total" NUMERIC(10,2) NOT NULL
);

-- Create table: carts
CREATE TABLE IF NOT EXISTS carts (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "customer_id" BIGINT,
    "session_token" VARCHAR(128),
    "coupon_id" BIGINT,
    "subtotal" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "discount_amount" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "tax_amount" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "shipping_amount" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "total" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "status" VARCHAR(24) NOT NULL DEFAULT 'active',
    "expires_at" TIMESTAMP WITH TIME ZONE,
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
    "image_url" VARCHAR(500),
    "sort_order" INTEGER NOT NULL DEFAULT 0,
    "level" INTEGER NOT NULL DEFAULT 0,
    "is_active" BOOLEAN NOT NULL DEFAULT TRUE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: coupons
CREATE TABLE IF NOT EXISTS coupons (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "code" VARCHAR(40) NOT NULL UNIQUE,
    "name" VARCHAR(120) NOT NULL,
    "discount_type" VARCHAR(24) NOT NULL DEFAULT 'percentage',
    "discount_value" NUMERIC(10,2) NOT NULL,
    "min_order_amount" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "max_discount_amount" NUMERIC(10,2),
    "usage_limit" INTEGER NOT NULL DEFAULT 1000,
    "usage_count" INTEGER NOT NULL DEFAULT 0,
    "valid_from" TIMESTAMP WITH TIME ZONE NOT NULL,
    "valid_until" TIMESTAMP WITH TIME ZONE NOT NULL,
    "is_active" BOOLEAN NOT NULL DEFAULT TRUE
);

-- Create table: customer_profiles
CREATE TABLE IF NOT EXISTS customer_profiles (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "user_id" BIGINT NOT NULL UNIQUE,
    "full_name" VARCHAR(150) NOT NULL,
    "phone" VARCHAR(32),
    "loyalty_tier" VARCHAR(32) NOT NULL DEFAULT 'standard',
    "default_currency" VARCHAR(8) NOT NULL DEFAULT 'USD',
    "total_orders" INTEGER NOT NULL DEFAULT 0,
    "total_spent" DOUBLE PRECISION NOT NULL DEFAULT 0.000000,
    "accepts_marketing" BOOLEAN NOT NULL DEFAULT FALSE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: inventory_logs
CREATE TABLE IF NOT EXISTS inventory_logs (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "product_id" BIGINT NOT NULL,
    "variant_id" BIGINT,
    "change_type" VARCHAR(32) NOT NULL,
    "delta" INTEGER NOT NULL,
    "quantity_before" INTEGER NOT NULL,
    "quantity_after" INTEGER NOT NULL,
    "reference_type" VARCHAR(32),
    "reference_id" BIGINT,
    "actor_user_id" BIGINT,
    "note" VARCHAR(255),
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL
);

-- Create table: order_items
CREATE TABLE IF NOT EXISTS order_items (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "order_id" BIGINT NOT NULL,
    "product_id" BIGINT NOT NULL,
    "variant_id" BIGINT,
    "product_name" VARCHAR(200) NOT NULL,
    "sku" VARCHAR(64) NOT NULL,
    "variant_name" VARCHAR(150),
    "quantity" INTEGER NOT NULL,
    "unit_price" NUMERIC(10,2) NOT NULL,
    "line_total" NUMERIC(10,2) NOT NULL
);

-- Create table: orders
CREATE TABLE IF NOT EXISTS orders (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "order_number" VARCHAR(40) NOT NULL UNIQUE,
    "customer_id" BIGINT NOT NULL,
    "coupon_id" BIGINT,
    "customer_email" VARCHAR(255) NOT NULL,
    "shipping_snapshot" JSONB,
    "subtotal" NUMERIC(10,2) NOT NULL,
    "discount_amount" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "tax_amount" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "shipping_amount" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "total" NUMERIC(10,2) NOT NULL,
    "status" VARCHAR(24) NOT NULL DEFAULT 'pending',
    "payment_status" VARCHAR(24) NOT NULL DEFAULT 'pending',
    "tracking_number" VARCHAR(100),
    "carrier" VARCHAR(64),
    "paid_at" TIMESTAMP WITH TIME ZONE,
    "shipped_at" TIMESTAMP WITH TIME ZONE,
    "delivered_at" TIMESTAMP WITH TIME ZONE,
    "cancelled_at" TIMESTAMP WITH TIME ZONE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: payments
CREATE TABLE IF NOT EXISTS payments (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "order_id" BIGINT NOT NULL,
    "provider" VARCHAR(40) NOT NULL DEFAULT 'demo_card',
    "transaction_id" VARCHAR(100) NOT NULL UNIQUE,
    "amount" NUMERIC(10,2) NOT NULL,
    "currency" VARCHAR(8) NOT NULL DEFAULT 'USD',
    "status" VARCHAR(24) NOT NULL DEFAULT 'succeeded',
    "card_last4" VARCHAR(4),
    "paid_at" TIMESTAMP WITH TIME ZONE,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL
);

-- Create table: product_reviews
CREATE TABLE IF NOT EXISTS product_reviews (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "product_id" BIGINT NOT NULL,
    "customer_id" BIGINT NOT NULL,
    "order_id" BIGINT,
    "rating" INTEGER NOT NULL,
    "title" VARCHAR(160) NOT NULL,
    "body" TEXT NOT NULL,
    "is_verified_purchase" BOOLEAN NOT NULL DEFAULT FALSE,
    "status" VARCHAR(24) NOT NULL DEFAULT 'approved',
    "helpful_count" INTEGER NOT NULL DEFAULT 0,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL
);

-- Create table: product_tags
CREATE TABLE IF NOT EXISTS product_tags (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "product_id" BIGINT NOT NULL,
    "tag_id" BIGINT NOT NULL
);

-- Create table: product_variants
CREATE TABLE IF NOT EXISTS product_variants (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "product_id" BIGINT NOT NULL,
    "sku" VARCHAR(64) NOT NULL UNIQUE,
    "name" VARCHAR(150) NOT NULL,
    "option1_name" VARCHAR(64),
    "option1_value" VARCHAR(64),
    "option2_name" VARCHAR(64),
    "option2_value" VARCHAR(64),
    "price_override" NUMERIC(10,2),
    "stock_quantity" INTEGER NOT NULL DEFAULT 0,
    "is_default" BOOLEAN NOT NULL DEFAULT FALSE,
    "is_active" BOOLEAN NOT NULL DEFAULT TRUE
);

-- Create table: products
CREATE TABLE IF NOT EXISTS products (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "category_id" BIGINT NOT NULL,
    "name" VARCHAR(200) NOT NULL,
    "slug" VARCHAR(220) NOT NULL UNIQUE,
    "sku" VARCHAR(64) NOT NULL UNIQUE,
    "short_description" VARCHAR(280),
    "description" TEXT,
    "image_url" VARCHAR(500),
    "price" NUMERIC(10,2) NOT NULL,
    "compare_at_price" NUMERIC(10,2),
    "stock_quantity" INTEGER NOT NULL DEFAULT 0,
    "is_active" BOOLEAN NOT NULL DEFAULT TRUE,
    "is_featured" BOOLEAN NOT NULL DEFAULT FALSE,
    "rating_average" DOUBLE PRECISION NOT NULL DEFAULT 0.000000,
    "rating_count" INTEGER NOT NULL DEFAULT 0,
    "created_at" TIMESTAMP WITH TIME ZONE DEFAULT now() NOT NULL,
    "updated_at" TIMESTAMP WITH TIME ZONE DEFAULT now()
);

-- Create table: tags
CREATE TABLE IF NOT EXISTS tags (
    "id" BIGINT PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
    "name" VARCHAR(64) NOT NULL,
    "slug" VARCHAR(80) NOT NULL UNIQUE,
    "color" VARCHAR(16) NOT NULL DEFAULT '#2563eb'
);

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_addresses_customer_id' 
        AND conrelid = 'addresses'::regclass
    ) THEN
        ALTER TABLE addresses ADD CONSTRAINT fk_addresses_customer_id FOREIGN KEY ("customer_id") REFERENCES customer_profiles (id) ON DELETE CASCADE ON UPDATE NO ACTION;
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
        WHERE conname = 'fk_payments_order_id' 
        AND conrelid = 'payments'::regclass
    ) THEN
        ALTER TABLE payments ADD CONSTRAINT fk_payments_order_id FOREIGN KEY ("order_id") REFERENCES orders (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint 
        WHERE conname = 'fk_product_reviews_product_id' 
        AND conrelid = 'product_reviews'::regclass
    ) THEN
        ALTER TABLE product_reviews ADD CONSTRAINT fk_product_reviews_product_id FOREIGN KEY ("product_id") REFERENCES products (id) ON DELETE CASCADE ON UPDATE NO ACTION;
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
        WHERE conname = 'fk_products_category_id' 
        AND conrelid = 'products'::regclass
    ) THEN
        ALTER TABLE products ADD CONSTRAINT fk_products_category_id FOREIGN KEY ("category_id") REFERENCES categories (id) ON DELETE RESTRICT ON UPDATE NO ACTION;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_addresses_customer ON addresses ("customer_id");

CREATE INDEX IF NOT EXISTS idx_api_keys_user_id ON api_keys ("user_id");

CREATE INDEX IF NOT EXISTS idx_cart_items_cart ON cart_items ("cart_id");

ALTER TABLE cart_items ADD CONSTRAINT uq_cart_product_variant UNIQUE ("cart_id", "product_id", "variant_id");

CREATE INDEX IF NOT EXISTS idx_carts_customer_status ON carts ("customer_id", "status");

CREATE INDEX IF NOT EXISTS idx_carts_session ON carts ("session_token");

CREATE INDEX IF NOT EXISTS idx_categories_parent ON categories ("parent_id");

CREATE INDEX IF NOT EXISTS idx_customer_profiles_tier ON customer_profiles ("loyalty_tier");

CREATE INDEX IF NOT EXISTS idx_inventory_logs_product ON inventory_logs ("product_id");

CREATE INDEX IF NOT EXISTS idx_order_items_order ON order_items ("order_id");

CREATE INDEX IF NOT EXISTS idx_orders_customer ON orders ("customer_id");

CREATE INDEX IF NOT EXISTS idx_orders_status ON orders ("status");

CREATE INDEX IF NOT EXISTS idx_payments_order ON payments ("order_id");

CREATE INDEX IF NOT EXISTS idx_reviews_product_status ON product_reviews ("product_id", "status");

ALTER TABLE product_reviews ADD CONSTRAINT uq_review_product_customer UNIQUE ("product_id", "customer_id");

ALTER TABLE product_tags ADD CONSTRAINT uq_product_tag UNIQUE ("product_id", "tag_id");

CREATE INDEX IF NOT EXISTS idx_product_variants_product ON product_variants ("product_id");

CREATE INDEX IF NOT EXISTS idx_products_category ON products ("category_id");

CREATE INDEX IF NOT EXISTS idx_products_active_featured ON products ("is_active", "is_featured");

COMMENT ON COLUMN "customer_profiles"."phone" IS 'E.164 format';

COMMENT ON TABLE "orders" IS 'Customer orders';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fk_api_keys_user_id'
        AND conrelid = 'api_keys'::regclass
    ) THEN
        ALTER TABLE api_keys ADD CONSTRAINT fk_api_keys_user_id FOREIGN KEY ("user_id") REFERENCES users (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'fk_customer_profiles_user_id'
        AND conrelid = 'customer_profiles'::regclass
    ) THEN
        ALTER TABLE customer_profiles ADD CONSTRAINT fk_customer_profiles_user_id FOREIGN KEY ("user_id") REFERENCES users (id) ON DELETE CASCADE ON UPDATE NO ACTION;
    END IF;
END $$;
