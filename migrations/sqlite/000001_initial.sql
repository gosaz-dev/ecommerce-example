-- Create table: addresses
CREATE TABLE IF NOT EXISTS addresses (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "customer_id" INTEGER NOT NULL,
    "label" VARCHAR(40) NOT NULL DEFAULT 'Home',
    "recipient_name" VARCHAR(150) NOT NULL,
    "phone" VARCHAR(32),
    "line1" VARCHAR(255) NOT NULL,
    "line2" VARCHAR(255),
    "city" VARCHAR(120) NOT NULL,
    "state" VARCHAR(120),
    "postal_code" VARCHAR(32) NOT NULL,
    "country_code" VARCHAR(2) NOT NULL DEFAULT 'US',
    "is_default_shipping" INTEGER NOT NULL DEFAULT 0,
    "is_default_billing" INTEGER NOT NULL DEFAULT 0,
    "created_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL,
    "updated_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (customer_id) REFERENCES customer_profiles (id) ON DELETE CASCADE ON UPDATE NO ACTION
);

-- Create table: api_keys
CREATE TABLE IF NOT EXISTS api_keys (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "user_id" INTEGER NOT NULL,
    "name" VARCHAR(100) DEFAULT '',
    "key_hash" VARCHAR(64) NOT NULL UNIQUE,
    "created_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL,
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE ON UPDATE NO ACTION
);

-- Create table: cart_items
CREATE TABLE IF NOT EXISTS cart_items (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "cart_id" INTEGER NOT NULL,
    "product_id" INTEGER NOT NULL,
    "variant_id" INTEGER,
    "quantity" INTEGER NOT NULL DEFAULT 1,
    "unit_price" NUMERIC(10,2) NOT NULL,
    "line_total" NUMERIC(10,2) NOT NULL,
    FOREIGN KEY (cart_id) REFERENCES carts (id) ON DELETE CASCADE ON UPDATE NO ACTION,
    CONSTRAINT uq_cart_product_variant UNIQUE ("cart_id", "product_id", "variant_id")
);

-- Create table: carts
CREATE TABLE IF NOT EXISTS carts (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "customer_id" INTEGER,
    "session_token" VARCHAR(128),
    "coupon_id" INTEGER,
    "subtotal" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "discount_amount" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "tax_amount" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "shipping_amount" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "total" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "status" VARCHAR(24) NOT NULL DEFAULT 'active',
    "expires_at" TIMESTAMP,
    "created_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL,
    "updated_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (coupon_id) REFERENCES coupons (id) ON DELETE SET NULL ON UPDATE NO ACTION
);

-- Create table: categories
CREATE TABLE IF NOT EXISTS categories (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "parent_id" INTEGER,
    "name" VARCHAR(120) NOT NULL,
    "slug" VARCHAR(140) NOT NULL UNIQUE,
    "description" TEXT,
    "image_url" VARCHAR(500),
    "sort_order" INTEGER NOT NULL DEFAULT 0,
    "level" INTEGER NOT NULL DEFAULT 0,
    "is_active" INTEGER NOT NULL DEFAULT 1,
    "created_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL,
    "updated_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (parent_id) REFERENCES categories (id) ON DELETE SET NULL ON UPDATE NO ACTION
);

-- Create table: coupons
CREATE TABLE IF NOT EXISTS coupons (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "code" VARCHAR(40) NOT NULL UNIQUE,
    "name" VARCHAR(120) NOT NULL,
    "discount_type" VARCHAR(24) NOT NULL DEFAULT 'percentage',
    "discount_value" NUMERIC(10,2) NOT NULL,
    "min_order_amount" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "max_discount_amount" NUMERIC(10,2),
    "usage_limit" INTEGER NOT NULL DEFAULT 1000,
    "usage_count" INTEGER NOT NULL DEFAULT 0,
    "valid_from" TIMESTAMP NOT NULL,
    "valid_until" TIMESTAMP NOT NULL,
    "is_active" INTEGER NOT NULL DEFAULT 1
);

-- Create table: customer_profiles
CREATE TABLE IF NOT EXISTS customer_profiles (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "user_id" INTEGER NOT NULL UNIQUE,
    "full_name" VARCHAR(150) NOT NULL,
    "phone" VARCHAR(32),
    "loyalty_tier" VARCHAR(32) NOT NULL DEFAULT 'standard',
    "default_currency" VARCHAR(8) NOT NULL DEFAULT 'USD',
    "total_orders" INTEGER NOT NULL DEFAULT 0,
    "total_spent" REAL NOT NULL DEFAULT 0.000000,
    "accepts_marketing" INTEGER NOT NULL DEFAULT 0,
    "created_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL,
    "updated_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE ON UPDATE NO ACTION
);

-- Create table: inventory_logs
CREATE TABLE IF NOT EXISTS inventory_logs (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "product_id" INTEGER NOT NULL,
    "variant_id" INTEGER,
    "change_type" VARCHAR(32) NOT NULL,
    "delta" INTEGER NOT NULL,
    "quantity_before" INTEGER NOT NULL,
    "quantity_after" INTEGER NOT NULL,
    "reference_type" VARCHAR(32),
    "reference_id" INTEGER,
    "actor_user_id" INTEGER,
    "note" VARCHAR(255),
    "created_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL
);

-- Create table: order_items
CREATE TABLE IF NOT EXISTS order_items (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "order_id" INTEGER NOT NULL,
    "product_id" INTEGER NOT NULL,
    "variant_id" INTEGER,
    "product_name" VARCHAR(200) NOT NULL,
    "sku" VARCHAR(64) NOT NULL,
    "variant_name" VARCHAR(150),
    "quantity" INTEGER NOT NULL,
    "unit_price" NUMERIC(10,2) NOT NULL,
    "line_total" NUMERIC(10,2) NOT NULL,
    FOREIGN KEY (order_id) REFERENCES orders (id) ON DELETE CASCADE ON UPDATE NO ACTION
);

-- Create table: orders
CREATE TABLE IF NOT EXISTS orders (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "order_number" VARCHAR(40) NOT NULL UNIQUE,
    "customer_id" INTEGER NOT NULL,
    "coupon_id" INTEGER,
    "customer_email" VARCHAR(255) NOT NULL,
    "shipping_snapshot" TEXT,
    "subtotal" NUMERIC(10,2) NOT NULL,
    "discount_amount" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "tax_amount" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "shipping_amount" NUMERIC(10,2) NOT NULL DEFAULT 0.00,
    "total" NUMERIC(10,2) NOT NULL,
    "status" VARCHAR(24) NOT NULL DEFAULT 'pending',
    "payment_status" VARCHAR(24) NOT NULL DEFAULT 'pending',
    "tracking_number" VARCHAR(100),
    "carrier" VARCHAR(64),
    "paid_at" TIMESTAMP,
    "shipped_at" TIMESTAMP,
    "delivered_at" TIMESTAMP,
    "cancelled_at" TIMESTAMP,
    "created_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL,
    "updated_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Create table: payments
CREATE TABLE IF NOT EXISTS payments (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "order_id" INTEGER NOT NULL,
    "provider" VARCHAR(40) NOT NULL DEFAULT 'demo_card',
    "transaction_id" VARCHAR(100) NOT NULL UNIQUE,
    "amount" NUMERIC(10,2) NOT NULL,
    "currency" VARCHAR(8) NOT NULL DEFAULT 'USD',
    "status" VARCHAR(24) NOT NULL DEFAULT 'succeeded',
    "card_last4" VARCHAR(4),
    "paid_at" TIMESTAMP,
    "created_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL,
    FOREIGN KEY (order_id) REFERENCES orders (id) ON DELETE CASCADE ON UPDATE NO ACTION
);

-- Create table: product_reviews
CREATE TABLE IF NOT EXISTS product_reviews (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "product_id" INTEGER NOT NULL,
    "customer_id" INTEGER NOT NULL,
    "order_id" INTEGER,
    "rating" INTEGER NOT NULL,
    "title" VARCHAR(160) NOT NULL,
    "body" TEXT NOT NULL,
    "is_verified_purchase" INTEGER NOT NULL DEFAULT 0,
    "status" VARCHAR(24) NOT NULL DEFAULT 'approved',
    "helpful_count" INTEGER NOT NULL DEFAULT 0,
    "created_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL,
    FOREIGN KEY (product_id) REFERENCES products (id) ON DELETE CASCADE ON UPDATE NO ACTION,
    CONSTRAINT uq_review_product_customer UNIQUE ("product_id", "customer_id")
);

-- Create table: product_tags
CREATE TABLE IF NOT EXISTS product_tags (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "product_id" INTEGER NOT NULL,
    "tag_id" INTEGER NOT NULL,
    FOREIGN KEY (product_id) REFERENCES products (id) ON DELETE CASCADE ON UPDATE NO ACTION,
    FOREIGN KEY (tag_id) REFERENCES tags (id) ON DELETE CASCADE ON UPDATE NO ACTION,
    CONSTRAINT uq_product_tag UNIQUE ("product_id", "tag_id")
);

-- Create table: product_variants
CREATE TABLE IF NOT EXISTS product_variants (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "product_id" INTEGER NOT NULL,
    "sku" VARCHAR(64) NOT NULL UNIQUE,
    "name" VARCHAR(150) NOT NULL,
    "option1_name" VARCHAR(64),
    "option1_value" VARCHAR(64),
    "option2_name" VARCHAR(64),
    "option2_value" VARCHAR(64),
    "price_override" NUMERIC(10,2),
    "stock_quantity" INTEGER NOT NULL DEFAULT 0,
    "is_default" INTEGER NOT NULL DEFAULT 0,
    "is_active" INTEGER NOT NULL DEFAULT 1,
    FOREIGN KEY (product_id) REFERENCES products (id) ON DELETE CASCADE ON UPDATE NO ACTION
);

-- Create table: products
CREATE TABLE IF NOT EXISTS products (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "category_id" INTEGER NOT NULL,
    "name" VARCHAR(200) NOT NULL,
    "slug" VARCHAR(220) NOT NULL UNIQUE,
    "sku" VARCHAR(64) NOT NULL UNIQUE,
    "short_description" VARCHAR(280),
    "description" TEXT,
    "image_url" VARCHAR(500),
    "price" NUMERIC(10,2) NOT NULL,
    "compare_at_price" NUMERIC(10,2),
    "stock_quantity" INTEGER NOT NULL DEFAULT 0,
    "is_active" INTEGER NOT NULL DEFAULT 1,
    "is_featured" INTEGER NOT NULL DEFAULT 0,
    "rating_average" REAL NOT NULL DEFAULT 0.000000,
    "rating_count" INTEGER NOT NULL DEFAULT 0,
    "created_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL,
    "updated_at" TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (category_id) REFERENCES categories (id) ON DELETE RESTRICT ON UPDATE NO ACTION
);

-- Create table: tags
CREATE TABLE IF NOT EXISTS tags (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "name" VARCHAR(64) NOT NULL,
    "slug" VARCHAR(80) NOT NULL UNIQUE,
    "color" VARCHAR(16) NOT NULL DEFAULT '#2563eb'
);

CREATE INDEX IF NOT EXISTS idx_addresses_customer ON addresses ("customer_id");

CREATE INDEX IF NOT EXISTS idx_api_keys_user_id ON api_keys ("user_id");

CREATE INDEX IF NOT EXISTS idx_cart_items_cart ON cart_items ("cart_id");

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

CREATE INDEX IF NOT EXISTS idx_product_variants_product ON product_variants ("product_id");

CREATE INDEX IF NOT EXISTS idx_products_category ON products ("category_id");

CREATE INDEX IF NOT EXISTS idx_products_active_featured ON products ("is_active", "is_featured");
