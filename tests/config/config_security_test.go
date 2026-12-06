package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/gosaz/config"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/server"
)

// covers: F-config-001, F-config-019
func TestSecretWarningsAndExplicitSecrets(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	clearGOSAZEnv(t)

	// No secrets configured: NewConfig generates ephemeral values and reports warnings.
	cfg := config.NewConfig()
	warnings := cfg.SecretWarnings()
	if len(warnings) != 2 {
		t.Fatalf("expected 2 secret warnings, got %d: %v", len(warnings), warnings)
	}
	joined := strings.Join(warnings, "\n")
	if !strings.Contains(joined, "security.secret_key") || !strings.Contains(joined, "security.session_secret") {
		t.Fatalf("warnings missing secret keys: %v", warnings)
	}
	if !strings.Contains(joined, "generated ephemeral value") {
		t.Fatalf("warnings should mention ephemeral generated value: %v", warnings)
	}
	generated := strings.Join(cfg.GeneratedSecrets(), ",")
	if !strings.Contains(generated, "security.secret_key") || !strings.Contains(generated, "security.session_secret") {
		t.Fatalf("GeneratedSecrets missing keys: %v", cfg.GeneratedSecrets())
	}

	// Explicitly configured secrets (env) produce no warnings and are not "generated".
	clearGOSAZEnv(t)
	setEnv(t, "GOSAZ_SECURITY_SECRET_KEY", "this-is-a-very-long-secret-key-32b!")
	setEnv(t, "GOSAZ_SECURITY_SESSION_SECRET", "this-is-a-very-long-session-key-32!")
	cfg2 := config.NewConfig()
	if len(cfg2.SecretWarnings()) != 0 {
		t.Fatalf("explicit secrets should produce no warnings: %v", cfg2.SecretWarnings())
	}
	if len(cfg2.GeneratedSecrets()) != 0 {
		t.Fatalf("explicit secrets should not be marked generated: %v", cfg2.GeneratedSecrets())
	}
	s := config.LoadSettings(cfg2)
	if s.Security.SecretKey != "this-is-a-very-long-secret-key-32b!" {
		t.Fatalf("secret_key not mapped: %q", s.Security.SecretKey)
	}
	if s.Security.SessionSecret != "this-is-a-very-long-session-key-32!" {
		t.Fatalf("session_secret not mapped: %q", s.Security.SessionSecret)
	}
	_ = os.Stderr
}

// covers: F-config-001
func TestSecretWarningsNotPrintedOnLoad(t *testing.T) {
	// The contract: NewConfig() does not print secret values; it returns them
	// as structured warnings for the server to log on startup. We assert the
	// API surface and that the secret values themselves are not exposed by the
	// warning text (only key names).
	root := t.TempDir()
	t.Chdir(root)
	clearGOSAZEnv(t)
	cfg := config.NewConfig()
	warnings := cfg.SecretWarnings()
	if len(warnings) == 0 {
		t.Fatalf("expected secret warnings for missing secrets")
	}
	for _, w := range warnings {
		// warning names the key, not the generated secret value
		if strings.Contains(w, cfg.GetString("security.secret_key", "")) && cfg.GetString("security.secret_key", "") != "" {
			t.Fatalf("warning leaked secret value: %q", w)
		}
		if strings.Contains(w, cfg.GetString("security.session_secret", "")) && cfg.GetString("security.session_secret", "") != "" {
			t.Fatalf("warning leaked session secret value: %q", w)
		}
	}
}

// covers: F-config-019, F-config-022, F-config-049
func TestSecuritySettingsMapping(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	clearGOSAZEnv(t)

	// YAML provides structured lists (previous_secret_keys, csrf_exempt_paths, csrf_trusted_origins).
	writeFile(t, filepath.Join(root, "config.yaml"), `
security:
  secret_key: "yaml-secret-key-32-bytes-minimum!"
  secret_key_id: "kid-2026-01"
  session_secret: "yaml-session-secret-32-bytes-min"
  csrf_exempt_paths:
    - /api
    - /webhooks
  csrf_trusted_origins:
    - "https://store.example.com"
    - "https://admin.example.com"
  token_max_lifetime: 48h
  previous_secret_keys:
    - id: "old-1"
      key: "old-secret-key-32-bytes-minimum!!"
      verify_until: "2026-12-01T00:00:00Z"
`)
	cfg := config.NewConfig()
	s := config.LoadSettings(cfg)

	if s.Security.SecretKey != "yaml-secret-key-32-bytes-minimum!" {
		t.Fatalf("secret_key = %q", s.Security.SecretKey)
	}
	if s.Security.SecretKeyID != "kid-2026-01" {
		t.Fatalf("secret_key_id = %q", s.Security.SecretKeyID)
	}
	if s.Security.SessionSecret != "yaml-session-secret-32-bytes-min" {
		t.Fatalf("session_secret = %q", s.Security.SessionSecret)
	}
	if len(s.Security.CSRFExemptPaths) != 2 || s.Security.CSRFExemptPaths[0] != "/api" || s.Security.CSRFExemptPaths[1] != "/webhooks" {
		t.Fatalf("csrf_exempt_paths = %#v", s.Security.CSRFExemptPaths)
	}
	if len(s.Security.CSRFTrustedOrigins) != 2 || s.Security.CSRFTrustedOrigins[0] != "https://store.example.com" || s.Security.CSRFTrustedOrigins[1] != "https://admin.example.com" {
		t.Fatalf("csrf_trusted_origins = %#v", s.Security.CSRFTrustedOrigins)
	}
	if s.Security.TokenMaxLifetime != 48*time.Hour {
		t.Fatalf("token_max_lifetime = %v, want 48h", s.Security.TokenMaxLifetime)
	}
	if len(s.Security.PreviousSecretKeys) != 1 {
		t.Fatalf("previous_secret_keys len = %d, want 1", len(s.Security.PreviousSecretKeys))
	}
	psk := s.Security.PreviousSecretKeys[0]
	if psk.ID != "old-1" || psk.Key != "old-secret-key-32-bytes-minimum!!" {
		t.Fatalf("previous_secret_key = %+v", psk)
	}
	if psk.VerifyUntil.IsZero() || psk.VerifyUntil.UTC().Year() != 2026 {
		t.Fatalf("previous_secret_key.verify_until not parsed: %+v", psk)
	}

	// Env mapping for the scalar security keys (F-config-019,021,050).
	clearGOSAZEnv(t)
	root2 := t.TempDir()
	t.Chdir(root2)
	setEnv(t, "GOSAZ_SECURITY_SECRET_KEY", "env-secret-key-32-bytes-minimum!!")
	setEnv(t, "GOSAZ_SECURITY_SESSION_SECRET", "env-session-secret-32-bytes-min!!")
	setEnv(t, "GOSAZ_SECURITY_CSRF_TRUSTED_ORIGINS", "https://a.example.com,https://b.example.com")
	setEnv(t, "GOSAZ_SECURITY_SECRET_KEY_ID", "kid-env")
	setEnv(t, "GOSAZ_SECURITY_TOKEN_MAX_LIFETIME", "24h")
	cfg2 := config.NewConfig()
	s2 := config.LoadSettings(cfg2)
	if s2.Security.SecretKey != "env-secret-key-32-bytes-minimum!!" {
		t.Fatalf("env secret_key = %q", s2.Security.SecretKey)
	}
	if s2.Security.SessionSecret != "env-session-secret-32-bytes-min!!" {
		t.Fatalf("env session_secret = %q", s2.Security.SessionSecret)
	}
	if s2.Security.SecretKeyID != "kid-env" {
		t.Fatalf("env secret_key_id = %q", s2.Security.SecretKeyID)
	}
	if len(s2.Security.CSRFTrustedOrigins) != 2 || s2.Security.CSRFTrustedOrigins[0] != "https://a.example.com" || s2.Security.CSRFTrustedOrigins[1] != "https://b.example.com" {
		t.Fatalf("env csrf_trusted_origins = %#v", s2.Security.CSRFTrustedOrigins)
	}
	if s2.Security.TokenMaxLifetime != 24*time.Hour {
		t.Fatalf("env token_max_lifetime = %v", s2.Security.TokenMaxLifetime)
	}
}

// Production secret validation behaviour (supports F-config-039 partially; only the missing/empty-secret rejection path is exercised here).
func TestProductionModeRejectsInsecureOrMissingSecrets(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	clearGOSAZEnv(t)

	// Missing/ephemeral secrets in production => Start() fails before listen.
	setEnv(t, "GOSAZ_APP_ENV", "production")
	cfg := config.NewConfig()
	settings := config.LoadSettings(cfg)
	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	srv, err := server.NewServer(cfg, settings, logger)
	if err != nil {
		// NewServer validates production secrets before wiring stores.
		msg := err.Error()
		if !strings.Contains(msg, "security.secret_key") || !strings.Contains(msg, "security.session_secret") {
			t.Fatalf("error should name missing secrets: %v", err)
		}
	} else {
		err = srv.Start()
		if err == nil {
			t.Fatalf("expected Start() to fail in production with missing secrets")
		}
		msg := err.Error()
		if !strings.Contains(msg, "security.secret_key") || !strings.Contains(msg, "security.session_secret") {
			t.Fatalf("error should name missing secrets: %v", err)
		}
	}

	// Case-insensitive env and debug rejection (supports F-config-039,040).
	clearGOSAZEnv(t)
	setEnv(t, "GOSAZ_APP_ENV", "PRODUCTION")
	setEnv(t, "GOSAZ_SECURITY_SECRET_KEY", "this-is-a-very-long-secret-key-32b!")
	setEnv(t, "GOSAZ_SECURITY_SESSION_SECRET", "this-is-a-very-long-session-key-32!")
	setEnv(t, "GOSAZ_APP_DEBUG", "true")
	cfg2 := config.NewConfig()
	settings2 := config.LoadSettings(cfg2)
	srv2, err := server.NewServer(cfg2, settings2, logger)
	if err != nil {
		if !strings.Contains(err.Error(), "app.debug") {
			t.Fatalf("error should mention app.debug: %v", err)
		}
	} else {
		err = srv2.Start()
		if err == nil {
			_ = srv2
			t.Fatalf("expected Start() to fail in production with debug=true")
		}
		if !strings.Contains(err.Error(), "app.debug") {
			t.Fatalf("error should mention app.debug: %v", err)
		}
	}

	// Distinct + long-enough secrets and debug=false: validation rules satisfied.
	clearGOSAZEnv(t)
	setEnv(t, "GOSAZ_APP_ENV", "Production")
	setEnv(t, "GOSAZ_SECURITY_SECRET_KEY", "this-is-a-very-long-secret-key-32b!")
	setEnv(t, "GOSAZ_SECURITY_SESSION_SECRET", "this-is-a-very-long-session-key-32!")
	setEnv(t, "GOSAZ_APP_DEBUG", "false")
	cfg3 := config.NewConfig()
	settings3 := config.LoadSettings(cfg3)
	if !strings.EqualFold(settings3.App.Env, "production") {
		t.Fatalf("app.env = %q, want production (case-insensitive)", settings3.App.Env)
	}
	if config.IsPlaceholderSecret(settings3.Security.SecretKey) || config.IsPlaceholderSecret(settings3.Security.SessionSecret) {
		t.Fatalf("secrets should not be placeholders")
	}
	if len(settings3.Security.SecretKey) < 32 || len(settings3.Security.SessionSecret) < 32 {
		t.Fatalf("secrets must be >= 32 bytes")
	}
	if settings3.Security.SecretKey == settings3.Security.SessionSecret {
		t.Fatalf("secrets must be distinct")
	}
}
