package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/gosaz-dev/gosaz/db/migrate/core"
	"github.com/gosaz-dev/gosaz/db/migrate/generate"
)

func main() {
	driverFlag := flag.String("driver", "", "database driver (postgres|sqlite)")
	outDir := flag.String("out", "", "output directory for generated migrations")
	modelsDir := flag.String("models", "app", "directory containing Gosaz model definitions")
	name := flag.String("name", "initial", "migration name suffix")
	flag.Parse()

	driver, err := parseDriver(*driverFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "makemigrations: %v\n", err)
		os.Exit(2)
	}
	if strings.TrimSpace(*outDir) == "" {
		fmt.Fprintln(os.Stderr, "makemigrations: -out is required")
		os.Exit(2)
	}

	generator, err := generate.NewMigrationGeneratorForDriver(*modelsDir, *outDir, driver)
	if err != nil {
		fmt.Fprintf(os.Stderr, "makemigrations: init generator: %v\n", err)
		os.Exit(1)
	}
	if err := generator.GenerateMigrations(*name); err != nil {
		fmt.Fprintf(os.Stderr, "makemigrations: generate migrations: %v\n", err)
		os.Exit(1)
	}
}

func parseDriver(raw string) (core.Driver, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "postgres", "postgresql":
		return core.DriverPostgreSQL, nil
	case "sqlite", "sqlite3":
		return core.DriverSQLite, nil
	default:
		return "", fmt.Errorf("unsupported -driver %q (want postgres or sqlite)", raw)
	}
}
