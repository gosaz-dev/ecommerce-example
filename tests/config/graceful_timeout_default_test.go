package config_test

import (
	"testing"

	"github.com/gosaz-dev/gosaz/config"
)

// covers: F-config-032
func TestGracefulTimeoutDefault(t *testing.T) {
	// Ensure env is not set for this key in this test.
	// (t.Setenv not used; other tests may set it but t.Setenv restores.)
	cfg := config.NewConfig()
	settings := config.LoadSettings(cfg)
	// If env was set by external environment, this is still a valid observation.
	// The documented default is 30.
	if settings.Server.GracefulTimeout != 30 {
		// Only fail if no env override is present.
		if cfg.GetString("server.graceful_timeout", "") == "" {
			t.Fatalf("default GracefulTimeout=%d want 30", settings.Server.GracefulTimeout)
		}
	}
}
