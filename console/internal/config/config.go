package config

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ListenAddress      string        `json:"listen_address"`
	PublicOrigin       string        `json:"public_origin"`
	CookieSecure       bool          `json:"cookie_secure"`
	AGOrigin           string        `json:"ag_origin"`
	AROrigin           string        `json:"ar_origin"`
	ARBearerTokenFile  string        `json:"ar_bearer_token_file"`
	ARRuntimeSpecID    string        `json:"ar_runtime_spec_id"`
	ARRuntimeProfileID string        `json:"ar_runtime_profile_id"`
	ARSourceKind       string        `json:"ar_source_kind"`
	ARSourceReference  string        `json:"ar_source_reference"`
	ARSourceDigest     string        `json:"ar_source_digest"`
	TGOrigin           string        `json:"tg_origin"`
	TGBearerTokenFile  string        `json:"tg_bearer_token_file"`
	LLMGWOrigin        string        `json:"llmgw_origin"`
	LLMGWTokenFile     string        `json:"llmgw_token_file"`
	OIDCIssuer         string        `json:"oidc_issuer"`
	OIDCAudience       string        `json:"oidc_audience"`
	OIDCCAFile         string        `json:"oidc_ca_file"`
	DefaultAgentID     string        `json:"default_agent_id"`
	UpstreamTimeoutSec int           `json:"upstream_timeout_seconds"`
	UpstreamTimeout    time.Duration `json:"-"`
}

func Load() (Config, error) {
	cfg := Config{
		ListenAddress:      ":8080",
		ARSourceKind:       "empty",
		OIDCAudience:       "thinkpixelag",
		UpstreamTimeoutSec: 30,
	}
	if path := strings.TrimSpace(os.Getenv("THINKPIXEL_CONSOLE_CONFIG_FILE")); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return Config{}, err
		}
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cfg); err != nil {
			return Config{}, err
		}
	}
	envStr := func(key string, dst *string) {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			*dst = v
		}
	}
	envStr("THINKPIXEL_CONSOLE_LISTEN_ADDRESS", &cfg.ListenAddress)
	envStr("THINKPIXEL_CONSOLE_PUBLIC_ORIGIN", &cfg.PublicOrigin)
	envStr("THINKPIXEL_CONSOLE_AG_ORIGIN", &cfg.AGOrigin)
	envStr("THINKPIXEL_CONSOLE_AR_ORIGIN", &cfg.AROrigin)
	envStr("THINKPIXEL_CONSOLE_AR_BEARER_TOKEN_FILE", &cfg.ARBearerTokenFile)
	envStr("THINKPIXEL_CONSOLE_AR_RUNTIME_SPEC_ID", &cfg.ARRuntimeSpecID)
	envStr("THINKPIXEL_CONSOLE_AR_RUNTIME_PROFILE_ID", &cfg.ARRuntimeProfileID)
	envStr("THINKPIXEL_CONSOLE_AR_SOURCE_KIND", &cfg.ARSourceKind)
	envStr("THINKPIXEL_CONSOLE_AR_SOURCE_REFERENCE", &cfg.ARSourceReference)
	envStr("THINKPIXEL_CONSOLE_AR_SOURCE_DIGEST", &cfg.ARSourceDigest)
	envStr("THINKPIXEL_CONSOLE_TG_ORIGIN", &cfg.TGOrigin)
	envStr("THINKPIXEL_CONSOLE_TG_BEARER_TOKEN_FILE", &cfg.TGBearerTokenFile)
	envStr("THINKPIXEL_CONSOLE_LLMGW_ORIGIN", &cfg.LLMGWOrigin)
	envStr("THINKPIXEL_CONSOLE_LLMGW_TOKEN_FILE", &cfg.LLMGWTokenFile)
	envStr("THINKPIXEL_CONSOLE_OIDC_ISSUER", &cfg.OIDCIssuer)
	envStr("THINKPIXEL_CONSOLE_OIDC_AUDIENCE", &cfg.OIDCAudience)
	envStr("THINKPIXEL_CONSOLE_OIDC_CA_FILE", &cfg.OIDCCAFile)
	envStr("THINKPIXEL_CONSOLE_DEFAULT_AGENT_ID", &cfg.DefaultAgentID)
	if v := strings.TrimSpace(os.Getenv("THINKPIXEL_CONSOLE_COOKIE_SECURE")); v != "" {
		if parsed, err := strconv.ParseBool(v); err == nil {
			cfg.CookieSecure = parsed
		}
	}
	if v := strings.TrimSpace(os.Getenv("THINKPIXEL_CONSOLE_UPSTREAM_TIMEOUT_SECONDS")); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			cfg.UpstreamTimeoutSec = parsed
		}
	}

	cfg.AGOrigin = strings.TrimSuffix(cfg.AGOrigin, "/")
	cfg.AROrigin = strings.TrimSuffix(cfg.AROrigin, "/")
	cfg.TGOrigin = strings.TrimSuffix(cfg.TGOrigin, "/")
	cfg.LLMGWOrigin = strings.TrimSuffix(cfg.LLMGWOrigin, "/")
	cfg.OIDCIssuer = strings.TrimSuffix(cfg.OIDCIssuer, "/")
	if cfg.UpstreamTimeoutSec <= 0 {
		cfg.UpstreamTimeoutSec = 30
	}
	cfg.UpstreamTimeout = time.Duration(cfg.UpstreamTimeoutSec) * time.Second

	if cfg.AGOrigin == "" || cfg.AROrigin == "" || cfg.OIDCIssuer == "" {
		return Config{}, errors.New("ag_origin, ar_origin, and oidc_issuer are required")
	}
	return cfg, nil
}
