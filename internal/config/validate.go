package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Validate reports every configuration problem it can find in one pass, so
// startup fails with the full list instead of one error per restart. Messages
// name the offending key and never echo its value: several of these fields are
// secrets, and config errors land in logs and crash reports.
func (c *Config) Validate() error {
	var problems []error
	add := func(key, format string, args ...any) {
		problems = append(problems, fmt.Errorf("%s: %s", key, fmt.Sprintf(format, args...)))
	}

	if strings.TrimSpace(c.Server.Host) == "" {
		add("server.host", "must not be empty")
	}
	// 0 is allowed on purpose: it asks the kernel for an ephemeral port, which
	// is what the test harness and local smoke runs use.
	if c.Server.Port < 0 || c.Server.Port > 65535 {
		add("server.port", "must be between 0 and 65535, got %d", c.Server.Port)
	}

	switch strings.ToLower(strings.TrimSpace(c.Logging.Level)) {
	case "trace", "debug", "info", "warn", "warning", "error", "fatal":
	default:
		add("logging.level", "must be one of trace, debug, info, warn, error, fatal")
	}
	switch strings.ToLower(strings.TrimSpace(c.Logging.Format)) {
	case "json", "console":
	default:
		add("logging.format", "must be json or console")
	}

	// Supabase is the auth boundary: either the deployment has it wired (auth
	// routes work) or it deliberately runs public-only. Half-configured is the
	// one case that silently 401s every authenticated request, so it fails here.
	hasURL := strings.TrimSpace(c.Supabase.URL) != ""
	hasAnon := strings.TrimSpace(c.Supabase.AnonKey) != ""
	switch {
	case hasURL && !hasAnon:
		add("supabase.anon_key", "required when supabase.url is set")
	case hasAnon && !hasURL:
		add("supabase.url", "required when supabase.anon_key is set")
	}
	// Supabase is optional: absent means public-only (health, catalog,
	// playback). Present means auth must be fully wired.
	validateURL(add, "supabase.url", c.Supabase.URL, false)
	validateURL(add, "supabase.jwks_url", c.Supabase.JWKSURL, false)
	validateURL(add, "supabase.graphql_url", c.Supabase.GraphQLURL, false)
	validateURL(add, "tmdb.api_base", c.TMDB.APIBase, false)
	validateURL(add, "tmdb.image_base", c.TMDB.ImageBase, false)
	validateURL(add, "tmdb.anibridge_api", c.TMDB.AnibridgeAPI, false)
	validateURL(add, "scraping.animex_base", c.Scraping.AnimeXBase, false)
	validateURL(add, "scraping.animex_plyr_api", c.Scraping.AnimeXPlyrAPI, false)
	validateURL(add, "scraping.flixcloud_base", c.Scraping.FlixCloudBase, false)
	validateURL(add, "scraping.anizip_base", c.Scraping.AniZipBase, false)
	validateURL(add, "update.url", c.Update.URL, false)

	// OAuth sync is opt-in per provider, but a provider is either fully wired
	// or absent; a half-wired one produces an authorize URL that fails at the
	// provider with a generic error the user cannot act on.
	if err := c.Sync.validate(); err != nil {
		problems = append(problems, err)
	}

	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("invalid configuration:\n%w", errors.Join(problems...))
}

func (s *SyncConfig) validate() error {
	var problems []error
	check := func(name, id, secret string) {
		hasID := strings.TrimSpace(id) != ""
		hasSecret := strings.TrimSpace(secret) != ""
		if hasID != hasSecret {
			problems = append(problems, fmt.Errorf("sync.%s: client id and secret must be set together", name))
			return
		}
		if !hasID {
			return
		}
		if strings.TrimSpace(s.RedirectURL) == "" {
			problems = append(problems, fmt.Errorf("sync.%s: sync.oauth_redirect_url is required", name))
		}
		// The state secret signs the OAuth state parameter; a short one is
		// brute-forceable, which would let a third party forge a callback.
		if len(s.StateSecret) < 16 {
			problems = append(problems, fmt.Errorf("sync.%s: sync.oauth_state_secret must be at least 16 characters", name))
		}
	}
	check("mal", s.MALClientID, s.MALClientSecret)
	check("anilist", s.AniListClientID, s.AniListClientSecret)
	if len(problems) == 0 {
		return nil
	}
	return errors.Join(problems...)
}

func validateURL(add func(key, format string, args ...any), key, raw string, required bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if required {
			add(key, "must be set")
		}
		return
	}
	u, err := url.Parse(raw)
	if err != nil {
		add(key, "is not a valid URL")
		return
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		add(key, "must use http or https")
		return
	}
	if u.Host == "" {
		add(key, "must include a host")
	}
}
