DROP INDEX IF EXISTS idx_products_active_featured;

DROP INDEX IF EXISTS idx_products_category;

DROP INDEX IF EXISTS idx_product_variants_product;

ALTER TABLE product_tags DROP CONSTRAINT IF EXISTS uq_product_tag;

ALTER TABLE product_reviews DROP CONSTRAINT IF EXISTS uq_review_product_customer;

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

ALTER TABLE cart_items DROP CONSTRAINT IF EXISTS uq_cart_product_variant;

DROP INDEX IF EXISTS idx_cart_items_cart;

DROP INDEX IF EXISTS idx_addresses_customer;

ALTER TABLE products DROP CONSTRAINT IF EXISTS fk_products_category_id;

ALTER TABLE product_variants DROP CONSTRAINT IF EXISTS fk_product_variants_product_id;

ALTER TABLE product_tags DROP CONSTRAINT IF EXISTS fk_product_tags_tag_id;

ALTER TABLE product_tags DROP CONSTRAINT IF EXISTS fk_product_tags_product_id;

ALTER TABLE product_reviews DROP CONSTRAINT IF EXISTS fk_product_reviews_product_id;

ALTER TABLE payments DROP CONSTRAINT IF EXISTS fk_payments_order_id;

ALTER TABLE order_items DROP CONSTRAINT IF EXISTS fk_order_items_order_id;

ALTER TABLE categories DROP CONSTRAINT IF EXISTS fk_categories_parent_id;

ALTER TABLE carts DROP CONSTRAINT IF EXISTS fk_carts_coupon_id;

ALTER TABLE cart_items DROP CONSTRAINT IF EXISTS fk_cart_items_cart_id;

ALTER TABLE addresses DROP CONSTRAINT IF EXISTS fk_addresses_customer_id;

DROP TABLE IF EXISTS tags CASCADE;

DROP TABLE IF EXISTS products CASCADE;

DROP TABLE IF EXISTS product_variants CASCADE;

DROP TABLE IF EXISTS product_tags CASCADE;

DROP TABLE IF EXISTS product_reviews CASCADE;

DROP TABLE IF EXISTS payments CASCADE;

DROP TABLE IF EXISTS orders CASCADE;

DROP TABLE IF EXISTS order_items CASCADE;

DROP TABLE IF EXISTS inventory_logs CASCADE;

DROP TABLE IF EXISTS customer_profiles CASCADE;

DROP TABLE IF EXISTS coupons CASCADE;

DROP TABLE IF EXISTS categories CASCADE;

DROP TABLE IF EXISTS carts CASCADE;

DROP TABLE IF EXISTS cart_items CASCADE;

DROP TABLE IF EXISTS addresses CASCADE;
