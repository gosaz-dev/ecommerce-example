package security_test

import (
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/gosaz/api"
)

type secretQueryset struct {
	DSN string
}

// covers: F-security-006
func TestViewSetConfigErrorOmitsSecretValues(t *testing.T) {
	secret := "postgres://admin:s3cr3tP@ss@db.internal:5432/prod?sslmode=disable"
	qs := &secretQueryset{DSN: secret}
	vs := api.NewBaseViewSet(catalog.NewProductSerializer, qs, &catalog.Product{})
	// Not read-only: CheckConfiguration will require Create/Update/Delete on the queryset.
	vs.ReadOnly = false

	err := vs.CheckConfiguration()
	if err == nil {
		t.Fatal("expected configuration error for queryset missing methods")
	}
	msg := err.Error()
	if strings.Contains(msg, secret) {
		t.Fatalf("config error leaked secret value: %s", msg)
	}
	if strings.Contains(msg, "s3cr3tP@ss") {
		t.Fatalf("config error leaked secret password: %s", msg)
	}
	// Must still be informative (resource/type/operation names).
	if !strings.Contains(msg, "secretQueryset") {
		t.Fatalf("config error should include queryset type name, got: %s", msg)
	}
	if !strings.Contains(strings.ToLower(msg), "create") || !strings.Contains(strings.ToLower(msg), "update") || !strings.Contains(strings.ToLower(msg), "delete") {
		t.Fatalf("config error should include operation names, got: %s", msg)
	}
}
