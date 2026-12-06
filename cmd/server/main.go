package main

import (
	"context"
	"fmt"
	stdlog "log"
	"os"

	"github.com/gosaz-dev/ecommerce-example/app/bootstrap"
	"github.com/gosaz-dev/ecommerce-example/migrations"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db/migrate/appcli"
	gosazlog "github.com/gosaz-dev/gosaz/log"
)

//go:generate saz generate --api --models ./app/accounts --output ./app/accounts
//go:generate saz generate --api --models ./app/catalog --output ./app/catalog
//go:generate saz generate --api --models ./app/cart --output ./app/cart
//go:generate saz generate --api --models ./app/orders --output ./app/orders
//go:generate saz generate --api --models ./app/inventory --output ./app/inventory

func main() {
	cfg := config.NewConfig()
	src, err := migrations.Source(cfg.GetDriver())
	if err != nil {
		stdlog.Fatal(err)
	}
	if handled, err := appcli.Handle(cfg, src, os.Args[1:]); err != nil {
		stdlog.Fatal(err)
	} else if handled {
		return
	}
	settings := config.LoadSettings(cfg)

	logger, err := gosazlog.NewLoggerFromSettings(settings.Logging)
	if err != nil {
		stdlog.Fatal(err)
	}
	defer logger.Sync()

	database, err := bootstrap.OpenDatabase(cfg)
	if err != nil {
		stdlog.Fatal(err)
	}
	defer database.Close()

	srv, err := bootstrap.BuildServer(context.Background(), cfg, settings, logger, database, "migrations")
	if err != nil {
		stdlog.Fatal(err)
	}

	fmt.Printf("Gosaz Commerce running on http://%s:%s (admin: http://%s:%s%s)\n",
		settings.Server.Host, settings.Server.Port,
		settings.Server.Host, settings.Server.Port, settings.Admin.Path,
	)
	if err := srv.StartWithGracefulShutdown(); err != nil {
		stdlog.Fatal(err)
	}
}
