ALTER TABLE customer_profiles ADD COLUMN "avatar_thumbnail" BLOB;

ALTER TABLE customer_profiles ADD COLUMN "birth_date" DATE;

ALTER TABLE customer_profiles ADD COLUMN "preferred_contact_time" TIMESTAMP;

ALTER TABLE orders ADD COLUMN "public_id" CHAR(36);

ALTER TABLE products ADD COLUMN "cost_price" NUMERIC(10,2);

ALTER TABLE products ADD COLUMN "released_on" DATE;

ALTER TABLE products ADD COLUMN "view_count" INTEGER NOT NULL DEFAULT 0;

ALTER TABLE products ADD COLUMN "weight_grams" REAL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_orders_public_id ON orders ("public_id");

CREATE INDEX IF NOT EXISTS idx_orders_status_created_at ON orders ("status", "created_at");
