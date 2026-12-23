package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// clearEnv isolates a test from ambient ANIRAKU_* / PORT values.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"PORT", "ANIRAKU_SERVER_PORT", "ANIRAKU_SERVER_HOST", "ANIRAKU_SERVER_DEBUG",
		"ANIRAKU_SUPABASE_URL", "ANIRAKU_SUPABASE_ANON_KEY", "ANIRAKU_SUPABASE_JWKS_URL",
	} {
		t.Setenv(k, "")
	}
}

func TestValidateDefaultsAreValid(t *testing.T) {
	clearEnv(t)
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("defaults must validate: %v", err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate on loaded defaults: %v", err)
	}
}

func TestValidateRejectsBadValues(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"port out of range", func(c *Config) { c.Server.Port = 70000 }, "server.port"},
		{"empty host", func(c *Config) { c.Server.Host = " " }, "server.host"},
		{"bad log level", func(c *Config) { c.Logging.Level = "verbose" }, "logging.level"},
		{"bad log format", func(c *Config) { c.Logging.Format = "text" }, "logging.format"},
		{"url without anon key", func(c *Config) { c.Supabase.URL = "https://p.supabase.co" }, "supabase.anon_key"},
		{"anon key without url", func(c *Config) { c.Supabase.AnonKey = "k" }, "supabase.url"},
		{"relative supabase url", func(c *Config) {
			c.Supabase.URL = "p.supabase.co"
			c.Supabase.AnonKey = "k"
		}, "supabase.url"},
		{"non-http jwks", func(c *Config) { c.Supabase.JWKSURL = "ftp://example.com/jwks" }, "supabase.jwks_url"},
		{"half-wired mal sync", func(c *Config) { c.Sync.MALClientID = "id" }, "sync.mal"},
		{"missing state secret", func(c *Config) {
			c.Sync.MALClientID = "id"
			c.Sync.MALClientSecret = "secret"
			c.Sync.RedirectURL = "https://example.com/sync/callback"
		}, "oauth_state_secret"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			cfg, err := Load("")
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			tc.mutate(cfg)
			err = cfg.Validate()
			if err == nil {
				t.Fatal("expected a validation error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not name %q", err, tc.want)
			}
		})
	}
}

// TestLoadErrorNeverEchoesSecrets pins the redaction rule: config errors end
// up in logs and crash reports, so they may name the key but never show it.
func TestLoadErrorNeverEchoesSecrets(t *testing.T) {
	clearEnv(t)
	const secret = "sb_secret_value_do_not_log"
	t.Setenv("ANIRAKU_SUPABASE_ANON_KEY", secret)

	_, err := Load("")
	if err == nil {
		t.Fatal("expected an error for anon key without url")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaked the secret: %v", err)
	}
}

func TestLoadPrecedenceFileThenEnv(t *testing.T) {
	clearEnv(t)

	path := filepath.Join(t.TempDir(), "config.yaml")
	yaml := `
server:
  host: 10.0.0.1
  port: 1111
supabase:
  url: https://from-file.supabase.co
  anon_key: file-anon-key
logging:
  level: warn
`
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ANIRAKU_SERVER_HOST", "10.0.0.2")
	t.Setenv("ANIRAKU_SERVER_PORT", "2222")
	t.Setenv("ANIRAKU_SUPABASE_URL", "https://from-env.supabase.co")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.Host != "10.0.0.2" {
		t.Errorf("host = %q, env must win over the file", cfg.Server.Host)
	}
	if cfg.Server.Port != 2222 {
		t.Errorf("port = %d, ANIRAKU_SERVER_PORT must win over the file", cfg.Server.Port)
	}
	if cfg.Supabase.URL != "https://from-env.supabase.co" {
		t.Errorf("supabase.url = %q, env must win", cfg.Supabase.URL)
	}
	// Untouched keys still come from the file.
	if cfg.Supabase.AnonKey != "file-anon-key" {
		t.Errorf("supabase.anon_key = %q, want the file value", cfg.Supabase.AnonKey)
	}
	if cfg.Logging.Level != "warn" {
		t.Errorf("logging.level = %q, want warn from the file", cfg.Logging.Level)
	}
}

// TestLoadDoesNotInheritPreviousLoad guards the viper singleton leak: a
// second Load in the same process must start from defaults plus its own env.
func TestLoadDoesNotInheritPreviousLoad(t *testing.T) {
	clearEnv(t)
	t.Setenv("ANIRAKU_SERVER_PORT", "3333")
	if _, err := Load(""); err != nil {
		t.Fatalf("first Load: %v", err)
	}

	clearEnv(t)
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("second Load: %v", err)
	}
	if cfg.Server.Port != 43211 {
		t.Fatalf("port = %d, want the default 43211", cfg.Server.Port)
	}
}
