package main

import (
	"context"
	"fmt"
	stdlog "log"
	"net/http"
	"os"

	"github.com/forgego/ecommerce-example/app/commerce"
	"github.com/forgego/ecommerce-example/app/dashboard"
	"github.com/forgego/ecommerce-example/app/dbsetup"
	"github.com/forgego/ecommerce-example/app/seeder"
	"github.com/forgego/ecommerce-example/templates"
	"github.com/forgego/forge/admin"
	"github.com/forgego/forge/config"
	"github.com/forgego/forge/db"
	"github.com/forgego/forge/identity"
	forgelog "github.com/forgego/forge/log"
	"github.com/forgego/forge/server"
)

//go:generate forge generate --api --models ./app/accounts --output ./app/accounts
//go:generate forge generate --api --models ./app/catalog --output ./app/catalog
//go:generate forge generate --api --models ./app/cart --output ./app/cart
//go:generate forge generate --api --models ./app/orders --output ./app/orders
//go:generate forge generate --api --models ./app/inventory --output ./app/inventory

func main() {
	cfg := config.NewConfig()
	settings := config.LoadSettings(cfg)

	logger, err := forgelog.NewLoggerFromSettings(settings.Logging)
	if err != nil {
		stdlog.Fatal(err)
	}
	defer logger.Sync()

	database, err := openDatabase(cfg)
	if err != nil {
		stdlog.Fatal(err)
	}
	defer database.Close()

	srv, err := buildServer(context.Background(), cfg, settings, logger, database, "migrations")
	if err != nil {
		stdlog.Fatal(err)
	}

	fmt.Printf("Forge Commerce running on http://%s:%s (admin: http://%s:%s%s)\n",
		settings.Server.Host, settings.Server.Port,
		settings.Server.Host, settings.Server.Port, settings.Admin.Path,
	)
	if err := srv.StartWithGracefulShutdown(); err != nil {
		stdlog.Fatal(err)
	}
}

func openDatabase(cfg *config.Config) (*db.DB, error) {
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

func buildServer(
	ctx context.Context,
	cfg *config.Config,
	settings *config.Settings,
	logger *forgelog.Logger,
	database *db.DB,
	migrationsDir string,
) (*server.Server, error) {
	if err := dbsetup.EnsureSchema(ctx, database, migrationsDir); err != nil {
		return nil, fmt.Errorf("ensure schema: %w", err)
	}

	idSys, err := identity.SetupIdentitySystem(database, nil)
	if err != nil {
		return nil, fmt.Errorf("setup identity: %w", err)
	}

	adminSite := admin.DefaultSite
	uiConfig := adminSite.GetUIConfig()
	uiConfig.Prefix = settings.Admin.Path
	adminSite.WithUIConfig(uiConfig)
	adminSite.SetDB(database)

	srv, err := server.NewServer(cfg, settings, logger, server.WithDatabase(database))
	if err != nil {
		return nil, fmt.Errorf("new server: %w", err)
	}

	if err := adminSite.UseDatabaseStores(ctx); err != nil {
		return nil, fmt.Errorf("admin database stores: %w", err)
	}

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
			panic(err)
		}

		if settings.Admin.Enabled {
			router.Mount(settings.Admin.Path, adminSite.Handler())
		}
	})

	if err := seeder.SeedIfEmpty(ctx, database, idSys); err != nil {
		return nil, fmt.Errorf("seed database: %w", err)
	}
	dashboard.Refresh(ctx)

	return srv, nil
}
