package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// covers: F-migrations-001, F-migrations-002, F-migrations-003
func TestMigrationSQLEmitsOnDeleteActionsAndDBEnforcesThem(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(moduleRoot, "migrations", "sqlite", "000001_initial.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(b)
	for _, want := range []string{
		"ON DELETE CASCADE",
		"ON DELETE SET NULL",
		"ON DELETE RESTRICT",
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("migration SQL missing %q", want)
		}
	}

	dbPath := tempDBPath(t)
	mustRunServer(t, dbPath, "migrate", "up")
	db := openDB(t, dbPath)
	defer db.Close()
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatalf("enable foreign_keys: %v", err)
	}

	// CASCADE: deleting a cart deletes its cart_items.
	if _, err := db.Exec(`INSERT INTO carts (id, session_token, subtotal, discount_amount, tax_amount, shipping_amount, total, status) VALUES (100,'s',0,0,0,0,0,'active')`); err != nil {
		t.Fatalf("insert cart: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO cart_items (cart_id, product_id, quantity, unit_price, line_total) VALUES (100, 1, 1, 9.99, 9.99)`); err != nil {
		t.Fatalf("insert cart_item: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM carts WHERE id=100`); err != nil {
		t.Fatalf("delete cart: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM cart_items WHERE cart_id=100`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("CASCADE delete left %d cart_items rows, want 0", n)
	}

	// SET NULL: deleting a coupon nulls carts.coupon_id.
	if _, err := db.Exec(`INSERT INTO coupons (id, code, name, discount_type, discount_value, valid_from, valid_until) VALUES (200,'ZZZ','z','fixed',1,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`); err != nil {
		t.Fatalf("insert coupon: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO carts (id, session_token, coupon_id, subtotal, discount_amount, tax_amount, shipping_amount, total, status) VALUES (101,'s2',200,0,0,0,0,0,'active')`); err != nil {
		t.Fatalf("insert cart with coupon: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM coupons WHERE id=200`); err != nil {
		t.Fatalf("delete coupon: %v", err)
	}
	var couponID *int64
	if err := db.QueryRow(`SELECT coupon_id FROM carts WHERE id=101`).Scan(&couponID); err != nil {
		t.Fatal(err)
	}
	if couponID != nil {
		t.Errorf("SET NULL expected coupon_id NULL, got %d", *couponID)
	}

	// RESTRICT: deleting a referenced category should fail when products reference it.
	if _, err := db.Exec(`INSERT INTO categories (name, slug, sort_order, level, is_active) VALUES ('RestrictTest','restrict-test',0,0,1)`); err != nil {
		t.Fatalf("insert category: %v", err)
	}
	var catID int64
	if err := db.QueryRow(`SELECT id FROM categories WHERE slug='restrict-test'`).Scan(&catID); err != nil {
		t.Fatalf("lookup category: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO products (category_id, name, slug, sku, price, stock_quantity, is_active, is_featured, rating_average, rating_count) VALUES (?, 'R','r-prod','SKU-R',1.00,1,1,0,0,0)`, catID); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM categories WHERE id=?`, catID); err == nil {
		t.Fatal("RESTRICT delete of referenced category unexpectedly succeeded")
	}
}
