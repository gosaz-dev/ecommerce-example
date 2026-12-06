package admin_test

import (
	"context"
	"errors"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/admin/core"
	api "github.com/gosaz-dev/gosaz/api/core"
	"github.com/gosaz-dev/gosaz/audit"
	"github.com/gosaz-dev/gosaz/identity/principal"
	"github.com/gosaz-dev/gosaz/operation"
)

// covers: F-admin-053
func TestOperationActionDeniesAndRequiresConfirmation(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	sink := audit.NewSQLSink(app.DB)
	if err := sink.EnsureSchema(ctx); err != nil {
		t.Fatalf("ensure audit schema: %v", err)
	}
	runner := operation.NewRunner(app.DB, sink)

	called := false
	action := core.OperationAction[string, string]{
		Runner:               runner,
		RequiresConfirmation: true,
		Operation: operation.Operation[string, string]{
			Name:       "orders.approve",
			Permission: "orders.approve_order",
			Run: func(_ context.Context, _ operation.Transaction, _ operation.Actor, in string) (string, []operation.Effect, error) {
				called = true
				return "ok:" + in, nil, nil
			},
		},
	}

	// Missing confirmation -> 400
	_, err := action.Execute(context.Background(), "x", false)
	var httpErr *core.ActionHTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != 400 {
		t.Fatalf("missing confirmation: err=%v want HTTP 400", err)
	}
	if called {
		t.Fatal("operation ran without confirmation")
	}

	// Denied principal (lacks permission) -> 403, callback not executed
	called = false
	deniedCtx := api.WithPrincipal(context.Background(), principal.Principal{ID: "user-1", Kind: principal.KindUser})
	_, err = action.Execute(deniedCtx, "x", true)
	if !errors.As(err, &httpErr) || httpErr.StatusCode != 403 {
		t.Fatalf("denied: err=%v want HTTP 403", err)
	}
	if !errors.Is(err, operation.ErrDenied) {
		t.Fatalf("denied error should wrap ErrDenied: %v", err)
	}
	if called {
		t.Fatal("operation ran for denied principal")
	}

	// Allowed principal executes using request principal
	called = false
	allowedCtx := api.WithPrincipal(context.Background(), principal.Principal{ID: "user-1", Kind: principal.KindUser, PermissionNames: []string{"orders.approve_order"}})
	out, err := action.Execute(allowedCtx, "x", true)
	if err != nil {
		t.Fatalf("allowed execute: %v", err)
	}
	if out != "ok:x" {
		t.Fatalf("result=%q want ok:x", out)
	}
	if !called {
		t.Fatal("operation did not run for allowed principal")
	}
}
