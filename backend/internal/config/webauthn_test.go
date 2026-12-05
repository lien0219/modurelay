package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestValidateWebAuthnConfig(t *testing.T) {
	tests := []struct {
		name      string
		configure func(*Config)
		wantError string
	}{
		{
			name: "valid production origin",
			configure: func(cfg *Config) {
				cfg.WebAuthn = WebAuthnConfig{
					Enabled:       true,
					RPDisplayName: "Sub2API",
					RPID:          "sub2api.example.com",
					RPOrigins:     []string{"https://sub2api.example.com"},
				}
			},
		},
		{
			name: "valid localhost development origin",
			configure: func(cfg *Config) {
				cfg.WebAuthn = WebAuthnConfig{
					Enabled:       true,
					RPDisplayName: "Sub2API Dev",
					RPID:          "localhost",
					RPOrigins:     []string{"http://localhost:5173"},
				}
			},
		},
		{
			name: "missing relying party id",
			configure: func(cfg *Config) {
				cfg.WebAuthn = WebAuthnConfig{
					Enabled:       true,
					RPDisplayName: "Sub2API",
					RPOrigins:     []string{"https://sub2api.example.com"},
				}
			},
			wantError: "webauthn.rp_id",
		},
		{
			name: "relying party id contains scheme",
			configure: func(cfg *Config) {
				cfg.WebAuthn = WebAuthnConfig{
					Enabled:       true,
					RPDisplayName: "Sub2API",
					RPID:          "https://sub2api.example.com",
					RPOrigins:     []string{"https://sub2api.example.com"},
				}
			},
			wantError: "domain without scheme",
		},
		{
			name: "non-local insecure origin",
			configure: func(cfg *Config) {
				cfg.WebAuthn = WebAuthnConfig{
					Enabled:       true,
					RPDisplayName: "Sub2API",
					RPID:          "sub2api.example.com",
					RPOrigins:     []string{"http://sub2api.example.com"},
				}
			},
			wantError: "must use HTTPS",
		},
		{
			name: "origin outside relying party id",
			configure: func(cfg *Config) {
				cfg.WebAuthn = WebAuthnConfig{
					Enabled:       true,
					RPDisplayName: "Sub2API",
					RPID:          "example.com",
					RPOrigins:     []string{"https://example.net"},
				}
			},
			wantError: "not within relying party ID",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			viper.Reset()
			t.Setenv("JWT_SECRET", strings.Repeat("x", 32))
			cfg, err := Load()
			require.NoError(t, err)
			tt.configure(cfg)

			err = cfg.Validate()
			if tt.wantError == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tt.wantError)
			}
		})
	}
}

func TestLoadWebAuthnRelatedOrigins(t *testing.T) {
	tests := []struct {
		name      string
		origin    string
		want      string
		wantError bool
	}{
		{name: "explicit HTTPS origin", origin: "HTTPS://Signin.Example.NET:443", want: "https://signin.example.net"},
		{name: "HTTPS origin with non-default port", origin: "https://signin.example.net:8443", want: "https://signin.example.net:8443"},
		{name: "international domain", origin: "https://b\u00fccher.example.net", want: "https://xn--bcher-kva.example.net"},
		{name: "HTTP rejected even on localhost", origin: "http://localhost", wantError: true},
		{name: "wildcard rejected", origin: "https://*.example.net", wantError: true},
		{name: "URL without scheme rejected", origin: "signin.example.net", wantError: true},
		{name: "URL without hostname rejected", origin: "https://:443", wantError: true},
		{name: "path rejected", origin: "https://signin.example.net/", wantError: true},
		{name: "userinfo rejected", origin: "https://user@signin.example.net", wantError: true},
		{name: "query rejected", origin: "https://signin.example.net?", wantError: true},
		{name: "fragment rejected", origin: "https://signin.example.net#", wantError: true},
		{name: "empty port rejected", origin: "https://signin.example.net:", wantError: true},
		{name: "out of range port rejected", origin: "https://signin.example.net:65536", wantError: true},
		{name: "invalid domain rejected", origin: "https://sign..example.net", wantError: true},
		{name: "bare public suffix rejected", origin: "https://co.uk", wantError: true},
		{name: "IP rejected", origin: "https://192.0.2.1", wantError: true},
		{name: "empty entry rejected", origin: " ", wantError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetViperWithJWTSecret(t)
			path := filepath.Join(t.TempDir(), "webauthn.yaml")
			yaml := fmt.Sprintf(`webauthn:
  enabled: true
  rp_id: "auth.example.com"
  rp_origins: ["https://auth.example.com"]
  related_origins: [%q]
`, tt.origin)
			require.NoError(t, os.WriteFile(path, []byte(yaml), 0o600))
			t.Setenv("CONFIG_FILE", path)
			cfg, err := Load()
			if tt.wantError {
				require.ErrorContains(t, err, "webauthn.related_origins")
				return
			}
			require.NoError(t, err)
			require.Equal(t, "auth.example.com", cfg.WebAuthn.RPID)
			require.Equal(t, []string{"https://auth.example.com"}, cfg.WebAuthn.RPOrigins)
			require.Equal(t, []string{tt.want}, cfg.WebAuthn.RelatedOrigins)
		})
	}
}
