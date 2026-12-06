package logging_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/config"
	gosazlog "github.com/gosaz-dev/gosaz/log"
)

// covers: F-logging-007
func TestNewLoggerFromSettingsBuildsAndValidates(t *testing.T) {
	settings := config.LoggingSettings{Level: "info", Format: "json"}
	logger, err := gosazlog.NewLoggerFromSettings(settings)
	if err != nil {
		t.Fatalf("NewLoggerFromSettings valid: %v", err)
	}
	if logger == nil {
		t.Fatalf("logger is nil")
	}

	// Invalid level.
	_, err = gosazlog.NewLoggerFromSettings(config.LoggingSettings{Level: "nope", Format: "json"})
	if err == nil {
		t.Fatalf("expected error for invalid level")
	}

	// Invalid format.
	_, err = gosazlog.NewLoggerFromSettings(config.LoggingSettings{Level: "info", Format: "xml"})
	if err == nil {
		t.Fatalf("expected error for invalid format")
	}

	// Invalid output type.
	_, err = gosazlog.NewLoggerFromSettings(config.LoggingSettings{
		Level:   "info",
		Format:  "json",
		Outputs: []config.LoggingOutputConfig{{Type: "bogus", Enabled: true}},
	})
	if err == nil {
		t.Fatalf("expected error for invalid output type")
	}
}

// covers: F-logging-005
func TestRemoteLogOutputNotImplemented(t *testing.T) {
	_, err := gosazlog.NewLoggerFromSettings(config.LoggingSettings{
		Level:   "info",
		Format:  "json",
		Outputs: []config.LoggingOutputConfig{{Type: "remote", Enabled: true}},
	})
	if err == nil {
		t.Fatalf("expected NotImplemented error for remote output")
	}
	msg := strings.ToLower(err.Error())
	if !strings.Contains(msg, "not implemented") && !strings.Contains(msg, "remote") {
		t.Fatalf("error = %v, want NotImplemented/remote", err)
	}
}

func countNonEmptyLines(b []byte) int {
	n := 0
	for _, line := range bytes.Split(bytes.TrimSpace(b), []byte("\n")) {
		if len(bytes.TrimSpace(line)) > 0 {
			n++
		}
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return 0
	}
	return n
}

// covers: F-logging-006
func TestBuilderSampling(t *testing.T) {
	writeN := func(t *testing.T, sampling bool) int {
		t.Helper()
		dir := t.TempDir()
		path := filepath.Join(dir, "sample.log")
		cfg := &gosazlog.LoggingConfig{
			Level:  gosazlog.LevelInfo,
			Format: gosazlog.FormatJSON,
			Outputs: []gosazlog.OutputConfig{
				{
					Type:    gosazlog.OutputFile,
					Enabled: true,
					Level:   gosazlog.LevelInfo,
					Format:  gosazlog.FormatJSON,
					File: gosazlog.FileOutputConfig{
						Path:     path,
						Rotation: gosazlog.RotationConfig{MaxSize: 100, MaxAge: 1, MaxBackups: 1},
					},
				},
			},
		}
		if sampling {
			cfg.Production = gosazlog.ProductionConfig{
				Sampling: gosazlog.SamplingConfig{Enabled: true, Initial: 10, Thereafter: 100},
			}
		}
		logger, err := gosazlog.NewLoggerFromConfig(cfg)
		if err != nil {
			t.Fatalf("NewLoggerFromConfig: %v", err)
		}
		for i := 0; i < 1000; i++ {
			logger.Info("sampled")
		}
		_ = logger.Sync()
		_ = logger.Close()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read log: %v", err)
		}
		return countNonEmptyLines(data)
	}

	sampled := writeN(t, true)
	if sampled < 10 {
		t.Fatalf("sampled logger wrote %d lines, want at least 10", sampled)
	}
	if sampled >= 1000 {
		t.Fatalf("sampled logger wrote %d lines, want far fewer than 1000", sampled)
	}

	unsampled := writeN(t, false)
	if unsampled != 1000 {
		t.Fatalf("unsampled logger wrote %d lines, want 1000", unsampled)
	}
}

// covers: F-logging-008
func TestMalformedLoggingOutputsFallbackWarning(t *testing.T) {
	cfg := config.NewConfig()
	cfg.Set("logging.level", "info")
	cfg.Set("logging.format", "console")
	// Malformed outputs: a string instead of a list of objects.
	cfg.Set("logging.outputs", "not-a-list")

	warnings := cfg.SettingsWarnings()
	found := false
	for _, w := range warnings {
		lw := strings.ToLower(w)
		if strings.Contains(lw, "logging.outputs") || strings.Contains(lw, "output") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected SettingsWarnings to mention malformed logging.outputs, got: %v", warnings)
	}

	// ConfigFromSettings still falls back to console output.
	settings := config.LoadSettings(cfg)
	logCfg := gosazlog.ConfigFromSettings(settings.Logging)
	if logCfg == nil {
		t.Fatalf("ConfigFromSettings returned nil")
	}
	if len(logCfg.Outputs) == 0 {
		t.Fatalf("expected fallback console output, got none")
	}
	if logCfg.Outputs[0].Type != gosazlog.OutputConsole {
		t.Fatalf("fallback output type = %q, want console", logCfg.Outputs[0].Type)
	}
}
