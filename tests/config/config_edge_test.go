package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gosaz-dev/gosaz/config"
)

// covers: F-config-018
func TestUnknownKeysAreTolerated(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	clearGOSAZEnv(t)
	writeFile(t, filepath.Join(root, "config.yaml"), `
app:
  name: myapp
  typoed_extra: "value"
unknown_section:
  mystery: true
custom_future_key: 123
`)
	cfg := config.NewConfig()
	s := config.LoadSettings(cfg)
	if s.App.Name != "myapp" {
		t.Fatalf("unknown keys broke known config: app.name=%q", s.App.Name)
	}
	// Unknown key is still readable via viper if present (no crash).
	_ = cfg.GetString("unknown_section.mystery", "")
}

// covers: F-config-018
func TestMalformedYAMLDoesNotPanic(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	clearGOSAZEnv(t)
	writeFile(t, filepath.Join(root, "config.yaml"), "app: [unclosed\n")
	// NewConfig currently ignores ReadInConfig error; it must not panic.
	cfg := config.NewConfig()
	if cfg == nil {
		t.Fatalf("NewConfig returned nil on malformed yaml")
	}
	// Defaults still apply.
	if cfg.GetString("app.name", "") == "" {
		t.Fatalf("expected default app.name to remain available")
	}
	_ = os.DevNull
}
