package main

import (
	"context"
	"fmt"
	stdlog "log"
	"os"
	"strings"

	"github.com/gosaz-dev/ecommerce-example/app/bootstrap"
	"github.com/gosaz-dev/ecommerce-example/app/seeder"
	"github.com/gosaz-dev/ecommerce-example/migrations"
	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/db/migrate/appcli"
	"github.com/gosaz-dev/gosaz/identity"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/server"
)

//go:generate saz generate

func main() {
	cfg := config.NewConfig()
	if handled, err := appcli.Handle(cfg, migrations.Source(), os.Args[1:]); err != nil {
		stdlog.Fatal(err)
	} else if handled {
		return
	}
	settings := config.LoadSettings(cfg)

	logger, err := gosazlog.NewLoggerFromSettings(settings.Logging)
	if err != nil {
		stdlog.Fatal(err)
	}
	defer logger.Close()

	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		stdlog.Fatal(err)
	}
	defer database.Close()

	adminSite := admin.DefaultSite
	adminSite.Title = settings.Admin.Title
	uiConfig := adminSite.GetUIConfig()
	uiConfig.Prefix = settings.Admin.Path
	if settings.Admin.UIDevURL != "" {
		if settings.App.Debug {
			uiConfig.Source = admin.UISourceExternal
			uiConfig.ExternalURL = settings.Admin.UIDevURL
		} else {
			stdlog.Printf("admin.ui_dev_url is ignored because app.debug is off")
		}
	}
	adminSite.WithUIConfig(uiConfig)

	srv, err := server.NewServer(cfg, settings, logger, server.WithDatabase(database))
	if err != nil {
		stdlog.Fatal(err)
	}
	srv.Health().RegisterFunc("catalog", func(ctx context.Context) error {
		var count int
		return database.QueryRowContext(ctx, `SELECT count(*) FROM products`).Scan(&count)
	})

	ctx := context.Background()
	if err := adminSite.UseDatabaseStores(ctx); err != nil {
		stdlog.Fatal(err)
	}

	if strings.EqualFold(os.Getenv("GOSAZ_SEED_DEMO"), "true") {
		if err := seeder.SeedDemo(ctx, database); err != nil {
			stdlog.Fatalf("seed demo data: %v", err)
		}
	}

	rt, err := bootstrap.Setup(ctx, database, adminSite)
	if err != nil {
		stdlog.Fatal(err)
	}
	if err := identity.CheckUserModel(settings.Auth.UserModel); err != nil {
		stdlog.Fatal(err)
	}

	srv.RegisterRoutes(func(router *server.Router) {
		rt.Mount(router, settings.Admin.Enabled, settings.Admin.Path)
	})

	fmt.Printf("Starting Gosaz Shop on %s:%s\n", settings.Server.Host, settings.Server.Port)
	if err := srv.StartWithGracefulShutdown(); err != nil {
		stdlog.Fatal(err)
	}
}
