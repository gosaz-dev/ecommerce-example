package bootstrap

import (
	"context"
	"fmt"
	stdlog "log"
	"net/http"
	"os"
	"strings"

	"github.com/gosaz-dev/ecommerce-example/app/accounts"
	"github.com/gosaz-dev/ecommerce-example/app/cart"
	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/app/commerce"
	"github.com/gosaz-dev/ecommerce-example/app/dashboard"
	dashboardext "github.com/gosaz-dev/ecommerce-example/app/dashboard/extension"
	"github.com/gosaz-dev/ecommerce-example/app/dbsetup"
	"github.com/gosaz-dev/ecommerce-example/app/inventory"
	"github.com/gosaz-dev/ecommerce-example/app/orders"
	"github.com/gosaz-dev/ecommerce-example/app/seeder"
	"github.com/gosaz-dev/ecommerce-example/templates"
	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/identity"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/server"
)

// OpenDatabase connects to the configured database, falling back to local SQLite
// when PostgreSQL is unavailable unless GOSAZ_REQUIRE_POSTGRES=1 is set.
func OpenDatabase(cfg *config.Config) (*db.DB, error) {
	database, err := db.NewDBFromConfig(cfg)
	if err == nil {
		if pingErr := database.PingContext(context.Background()); pingErr == nil {
			return database, nil
		} else {
			err = pingErr
		}
		_ = database.Close()
	}

	// Fallback to local SQLite for zero-config evaluation when PostgreSQL is not running.
	if os.Getenv("GOSAZ_REQUIRE_POSTGRES") == "1" {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	stdlog.Printf("PostgreSQL unavailable (%v); falling back to local SQLite (./ecommerce.sqlite)", err)
	cfg.Set("database.driver", "sqlite3")
	cfg.Set("database.name", "./ecommerce.sqlite")
	return db.NewDBFromConfig(cfg)
}

// BuildServer wires schema setup, identity, admin, routes, seeding, and dashboard
// refresh into a ready-to-serve Gosaz server.
func BuildServer(
	ctx context.Context,
	cfg *config.Config,
	settings *config.Settings,
	logger *gosazlog.Logger,
	database *db.DB,
	migrationsRoot string,
) (*server.Server, error) {
	if err := dbsetup.EnsureSchema(ctx, database); err != nil {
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

	ext, err := dashboardext.Extension()
	if err != nil {
		return nil, fmt.Errorf("build shop-dashboard extension: %w", err)
	}
	if err := adminSite.RegisterExtension(ext); err != nil {
		return nil, fmt.Errorf("register shop-dashboard extension: %w", err)
	}
	if err := adminSite.RegisterPlugin(ctx, &dashboard.ReportsPlugin{}); err != nil {
		return nil, fmt.Errorf("register reports plugin: %w", err)
	}

	// Ensure the configured admin API path is exempt from browser CSRF checks
	// even when GOSAZ_ADMIN_PATH mounts the admin under a custom prefix.
	adminAPIPath := strings.TrimRight(settings.Admin.Path, "/") + "/api"
	hasAdminAPIExempt := false
	for _, p := range settings.Security.CSRFExemptPaths {
		if p == adminAPIPath {
			hasAdminAPIExempt = true
			break
		}
	}
	if !hasAdminAPIExempt {
		settings.Security.CSRFExemptPaths = append(settings.Security.CSRFExemptPaths, adminAPIPath)
	}

	srv, err := server.NewServer(cfg, settings, logger, server.WithDatabase(database))
	if err != nil {
		return nil, fmt.Errorf("new server: %w", err)
	}

	// Register database health check so /health and /health/ready report DB status
	srv.Health().RegisterFunc("database", func(ctx context.Context) error {
		return database.PingContext(ctx)
	})

	var registerErr error
	srv.RegisterRoutes(func(router *server.Router) {
		// Create a sub-router with CORS and security headers middleware.
		// chi requires middleware to be added before routes on the same mux;
		// using a sub-router avoids conflicts with health/metrics routes
		// already registered by server.NewServer.
		appRouter := router.With(
			server.CORS(&server.CORSOptions{
				AllowedOrigins:   []string{"https://store.example.com"},
				AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
				AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
				AllowCredentials: true,
				MaxAge:           300,
			}),
			server.SecureHeaders(server.DefaultSecureHeadersOptions()),
		)

		appRouter.Get("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(templates.StorefrontHTML))
		})

		idSys.RegisterRoutes(appRouter)

		if err := commerce.RegisterAll(appRouter, cfg, database, idSys, adminSite); err != nil {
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
