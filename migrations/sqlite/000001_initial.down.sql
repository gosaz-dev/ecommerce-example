DROP INDEX IF EXISTS idx_products_active_featured;

DROP INDEX IF EXISTS idx_products_category;

DROP INDEX IF EXISTS idx_product_variants_product;

DROP INDEX IF EXISTS idx_reviews_product_status;

DROP INDEX IF EXISTS idx_payments_order;

DROP INDEX IF EXISTS idx_orders_status;

DROP INDEX IF EXISTS idx_orders_customer;

DROP INDEX IF EXISTS idx_order_items_order;

DROP INDEX IF EXISTS idx_inventory_logs_product;

DROP INDEX IF EXISTS idx_customer_profiles_tier;

DROP INDEX IF EXISTS idx_categories_parent;

DROP INDEX IF EXISTS idx_carts_session;

DROP INDEX IF EXISTS idx_carts_customer_status;

DROP INDEX IF EXISTS idx_cart_items_cart;

DROP INDEX IF EXISTS idx_addresses_customer;

DROP TABLE IF EXISTS tags;

DROP TABLE IF EXISTS products;

DROP TABLE IF EXISTS product_variants;

DROP TABLE IF EXISTS product_tags;

DROP TABLE IF EXISTS product_reviews;

DROP TABLE IF EXISTS payments;

DROP TABLE IF EXISTS orders;

DROP TABLE IF EXISTS order_items;

DROP TABLE IF EXISTS inventory_logs;

DROP TABLE IF EXISTS customer_profiles;

DROP TABLE IF EXISTS coupons;

DROP TABLE IF EXISTS categories;

DROP TABLE IF EXISTS carts;

DROP TABLE IF EXISTS cart_items;

DROP TABLE IF EXISTS addresses;
