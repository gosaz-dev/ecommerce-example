package bootstrap

import (
	"context"
	"fmt"
	stdlog "log"
	"net/http"
	"os"

	"github.com/forgego/ecommerce-example/app/accounts"
	"github.com/forgego/ecommerce-example/app/cart"
	"github.com/forgego/ecommerce-example/app/catalog"
	"github.com/forgego/ecommerce-example/app/commerce"
	"github.com/forgego/ecommerce-example/app/dashboard"
	"github.com/forgego/ecommerce-example/app/dbsetup"
	"github.com/forgego/ecommerce-example/app/inventory"
	"github.com/forgego/ecommerce-example/app/orders"
	"github.com/forgego/ecommerce-example/app/seeder"
	"github.com/forgego/ecommerce-example/templates"
	"github.com/forgego/forge/admin"
	"github.com/forgego/forge/config"
	"github.com/forgego/forge/db"
	"github.com/forgego/forge/identity"
	forgelog "github.com/forgego/forge/log"
	"github.com/forgego/forge/server"
)

// OpenDatabase connects to the configured database, falling back to local SQLite
// when PostgreSQL is unavailable unless FORGE_REQUIRE_POSTGRES=1 is set.
func OpenDatabase(cfg *config.Config) (*db.DB, error) {
	database, err := db.NewDBFromConfig(cfg)
	if err == nil {
		if pingErr := database.PingContext(context.Background()); pingErr == nil {
			return database, nil
		}
		_ = database.Close()
	}

	// Fallback to local SQLite for zero-config evaluation when PostgreSQL is not running.
	if os.Getenv("FORGE_REQUIRE_POSTGRES") == "1" {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	stdlog.Printf("PostgreSQL unavailable (%v); falling back to local SQLite (./ecommerce.sqlite)", err)
	cfg.Set("database.driver", "sqlite3")
	cfg.Set("database.name", "./ecommerce.sqlite")
	return db.NewDBFromConfig(cfg)
}

// BuildServer wires schema setup, identity, admin, routes, seeding, and dashboard
// refresh into a ready-to-serve Forge server.
func BuildServer(
	ctx context.Context,
	cfg *config.Config,
	settings *config.Settings,
	logger *forgelog.Logger,
	database *db.DB,
	migrationsRoot string,
) (*server.Server, error) {
	if err := dbsetup.EnsureSchema(ctx, database, migrationsRoot); err != nil {
		return nil, fmt.Errorf("ensure schema: %w", err)
	}

	idSys, err := identity.SetupIdentitySystem(database, nil)
	if err != nil {
		return nil, fmt.Errorf("setup identity: %w", err)
	}

	adminSite := admin.NewSite("admin")
	uiConfig := adminSite.GetUIConfig()
	uiConfig.Prefix = settings.Admin.Path
	adminSite.WithUIConfig(uiConfig)
	adminSite.SetDB(database)

	if err := adminSite.UseDatabaseStores(ctx); err != nil {
		return nil, fmt.Errorf("admin database stores: %w", err)
	}

	if err := accounts.RegisterAdmin(adminSite); err != nil {
		return nil, fmt.Errorf("register accounts admin: %w", err)
	}
	if err := catalog.RegisterAdmin(adminSite); err != nil {
		return nil, fmt.Errorf("register catalog admin: %w", err)
	}
	if err := cart.RegisterAdmin(adminSite); err != nil {
		return nil, fmt.Errorf("register cart admin: %w", err)
	}
	if err := orders.RegisterAdmin(adminSite); err != nil {
		return nil, fmt.Errorf("register orders admin: %w", err)
	}
	if err := inventory.RegisterAdmin(adminSite); err != nil {
		return nil, fmt.Errorf("register inventory admin: %w", err)
	}

	srv, err := server.NewServer(cfg, settings, logger, server.WithDatabase(database))
	if err != nil {
		return nil, fmt.Errorf("new server: %w", err)
	}

	var registerErr error
	srv.RegisterRoutes(func(router *server.Router) {
		router.Get("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(templates.StorefrontHTML))
		})
		router.Get("/health", func(w http.ResponseWriter, r *http.Request) {
			if err := database.PingContext(r.Context()); err != nil {
				http.Error(w, `{"status":"unhealthy"}`, http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		})

		idSys.RegisterRoutes(router)

		if err := commerce.RegisterAll(router, database, idSys, adminSite); err != nil {
			registerErr = err
			return
		}

		if settings.Admin.Enabled {
			router.Mount(settings.Admin.Path, adminSite.Handler())
		}
	})
	if registerErr != nil {
		return nil, fmt.Errorf("register commerce routes: %w", registerErr)
	}

	if err := seeder.SeedIfEmpty(ctx, database, idSys); err != nil {
		return nil, fmt.Errorf("seed database: %w", err)
	}
	dashboard.RefreshWithDB(ctx, database)

	return srv, nil
}
