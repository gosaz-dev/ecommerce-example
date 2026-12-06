package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gosaz-dev/gosaz/config"
)

// covers: F-config-018, F-config-034
func TestConfigDiscoveryAndPrecedence(t *testing.T) {
	// Discovery: config.yaml in ./config relative to working dir.
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "config", "config.yaml"), `
app:
  name: from-yaml
  env: staging
server:
  port: "9001"
`)
	t.Chdir(root)
	clearGOSAZEnv(t)
	// ensure .env-loaded keys from this test don't leak
	t.Cleanup(func() { _ = os.Unsetenv("GOSAZ_APP_NAME") })

	cfg := config.NewConfig()
	settings := config.LoadSettings(cfg)

	if got := cfg.GetString("app.name", ""); got != "from-yaml" {
		t.Fatalf("app.name from yaml = %q, want %q", got, "from-yaml")
	}
	if settings.App.Name != "from-yaml" {
		t.Fatalf("settings.App.Name = %q, want %q", settings.App.Name, "from-yaml")
	}
	if settings.App.Env != "staging" {
		t.Fatalf("settings.App.Env = %q, want %q", settings.App.Env, "staging")
	}
	if settings.Server.Port != "9001" {
		t.Fatalf("settings.Server.Port = %q, want %q", settings.Server.Port, "9001")
	}

	// Env override takes precedence over YAML.
	setEnv(t, "GOSAZ_APP_NAME", "from-env")
	setEnv(t, "GOSAZ_SERVER_PORT", "7777")
	cfg2 := config.NewConfig()
	settings2 := config.LoadSettings(cfg2)
	if settings2.App.Name != "from-env" {
		t.Fatalf("env override app.name = %q, want %q", settings2.App.Name, "from-env")
	}
	if settings2.Server.Port != "7777" {
		t.Fatalf("env override server.port = %q, want %q", settings2.Server.Port, "7777")
	}
}

// covers: F-config-018, F-config-034
func TestConfigDiscoverySearchPaths(t *testing.T) {
	// Loader searches ., ./config, and ../config relative to working dir.
	cases := []struct {
		name string
		rel  string
	}{
		{name: "dot", rel: "config.yaml"},
		{name: "config-dir", rel: filepath.Join("config", "config.yaml")},
		{name: "parent-config", rel: filepath.Join("..", "config", "config.yaml")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			// working dir is a subdir so ../config is reachable for the third case
			work := filepath.Join(root, "work")
			if err := os.MkdirAll(work, 0o755); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(work, tc.rel)
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, target, "app:\n  name: found-"+tc.name+"\n")
			t.Chdir(work)
			clearGOSAZEnv(t)
			cfg := config.NewConfig()
			if got := cfg.GetString("app.name", ""); got != "found-"+tc.name {
				t.Fatalf("config from %s: app.name=%q, want %q", tc.rel, got, "found-"+tc.name)
			}
		})
	}
}

// covers: F-config-018
func TestDotEnvLoadedWithoutOverridingEnv(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	// .env sets two values; one will be pre-set in the real env.
	writeFile(t, filepath.Join(root, "config", ".env"), "GOSAZ_APP_NAME=from-dotenv\nGOSAZ_APP_VERSION=9.9.9\n")
	t.Chdir(root)
	clearGOSAZEnv(t)
	setEnv(t, "GOSAZ_APP_NAME", "from-real-env")
	// Ensure dotenv-loaded key is cleaned up (loadDotEnv sets it in process env).
	t.Cleanup(func() { _ = os.Unsetenv("GOSAZ_APP_VERSION") })

	cfg := config.NewConfig()
	if got := cfg.GetString("app.name", ""); got != "from-real-env" {
		t.Fatalf("real env should win over .env: got %q", got)
	}
	if got := cfg.GetString("app.version", ""); got != "9.9.9" {
		t.Fatalf(".env value should load when env not set: got %q", got)
	}
}

// covers: F-config-018, F-config-038
func TestEnvOverridePrecedenceGOSAZPrefix(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "config", "config.yaml"), `
app:
  name: yaml-name
database:
  host: yaml-host
  port: 5432
`)
	t.Chdir(root)
	clearGOSAZEnv(t)
	setEnv(t, "GOSAZ_APP_NAME", "env-name")
	setEnv(t, "GOSAZ_DATABASE_HOST", "env-host")
	setEnv(t, "GOSAZ_DATABASE_PORT", "6543")

	cfg := config.NewConfig()
	s := config.LoadSettings(cfg)
	if s.App.Name != "env-name" {
		t.Fatalf("app.name = %q, want env-name", s.App.Name)
	}
	if s.Database.Host != "env-host" {
		t.Fatalf("database.host = %q, want env-host", s.Database.Host)
	}
	if s.Database.Port != 6543 {
		t.Fatalf("database.port = %d, want 6543", s.Database.Port)
	}
}
