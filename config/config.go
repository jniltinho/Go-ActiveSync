// Package config defines the configuration schema for the Go-ActiveSync server.
// Configuration is loaded from a TOML file, environment variables, and CLI flags,
// in that order of increasing precedence (flags > env > file > defaults).
package config

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// Config is the root configuration structure.
type Config struct {
	Server  ServerConfig  `mapstructure:"server"`
	Backend BackendConfig `mapstructure:"backend"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	Addr                string `mapstructure:"addr"`
	TLSCert             string `mapstructure:"tls_cert"`
	TLSKey              string `mapstructure:"tls_key"`
	LogLevel            string `mapstructure:"log_level"`
	EnforceProvisioning bool   `mapstructure:"enforce_provisioning"`
}

// BackendConfig selects and configures the backend driver.
type BackendConfig struct {
	// Type selects the backend driver.
	// Valid values: imap, maildir, carddav, combined, zimbra, kopano, zarafa, openxchange
	Type string `mapstructure:"type"`

	IMAP        IMAPConfig        `mapstructure:"imap"`
	Maildir     MaildirConfig     `mapstructure:"maildir"`
	CardDAV     CardDAVConfig     `mapstructure:"carddav"`
	CalDAV      CalDAVConfig      `mapstructure:"caldav"`
	Combined    CombinedConfig    `mapstructure:"combined"`
	Zimbra      ZimbraConfig      `mapstructure:"zimbra"`
	Kopano      KopanoConfig      `mapstructure:"kopano"`
	OpenXchange OpenXchangeConfig `mapstructure:"openxchange"`
}

// IMAPConfig configures the IMAP backend for email synchronization.
type IMAPConfig struct {
	// Host is the IMAP server hostname or IP.
	Host string `mapstructure:"host"`
	// Port is the IMAP port. Defaults to 993 (TLS) or 143 (STARTTLS/plain).
	Port int `mapstructure:"port"`
	// TLS enables implicit TLS (recommended; use port 993).
	TLS bool `mapstructure:"tls"`
	// StartTLS enables STARTTLS upgrade on a plain connection.
	StartTLS bool `mapstructure:"starttls"`
	// TLSSkipVerify disables TLS certificate verification (development only).
	TLSSkipVerify bool `mapstructure:"tls_skip_verify"`
	// Auth mechanism: "plain", "login", "crammd5", "oauth2".
	Auth string `mapstructure:"auth"`
	// OAuth2TokenURL is required when Auth = "oauth2".
	OAuth2TokenURL string `mapstructure:"oauth2_token_url"`
}

// MaildirConfig configures the Maildir backend for filesystem-based email.
type MaildirConfig struct {
	// RootPath is the base directory containing per-user maildir trees.
	// Example: /var/mail  →  /var/mail/<username>/
	RootPath string `mapstructure:"root_path"`
	// UserPathTemplate is a Go template for the per-user maildir path.
	// Variables: .Username
	// Default: "{{ .Username }}"
	UserPathTemplate string `mapstructure:"user_path_template"`
}

// CardDAVConfig configures a CardDAV server for contact synchronization.
type CardDAVConfig struct {
	// URL is the CardDAV principal or addressbook URL.
	// Example: https://dav.example.com/carddav/
	URL string `mapstructure:"url"`
	// TLSSkipVerify disables TLS certificate verification.
	TLSSkipVerify bool `mapstructure:"tls_skip_verify"`
}

// CalDAVConfig configures a CalDAV server for calendar synchronization.
type CalDAVConfig struct {
	// URL is the CalDAV principal or calendar collection URL.
	// Example: https://dav.example.com/caldav/
	URL string `mapstructure:"url"`
	// TLSSkipVerify disables TLS certificate verification.
	TLSSkipVerify bool `mapstructure:"tls_skip_verify"`
}

// CombinedConfig wires multiple backends: IMAP for email, CardDAV for
// contacts, and CalDAV for calendar events and tasks.
type CombinedConfig struct {
	IMAP    IMAPConfig    `mapstructure:"imap"`
	CardDAV CardDAVConfig `mapstructure:"carddav"`
	CalDAV  CalDAVConfig  `mapstructure:"caldav"`
}

// ZimbraConfig configures the Zimbra SOAP backend.
type ZimbraConfig struct {
	// URL is the Zimbra server base URL.
	// Example: https://zimbra.example.com
	URL string `mapstructure:"url"`
	// AdminUser is an optional admin account for impersonation.
	// Leave empty to use per-user authentication.
	AdminUser     string `mapstructure:"admin_user"`
	AdminPassword string `mapstructure:"admin_password"`
	// TLSSkipVerify disables TLS certificate verification.
	TLSSkipVerify bool `mapstructure:"tls_skip_verify"`
}

// KopanoConfig configures the Kopano (formerly Zarafa) REST backend.
// Zarafa and Kopano share the same driver; set Type = "kopano" or "zarafa".
type KopanoConfig struct {
	// URL is the Kopano Webapp / konnect base URL.
	// Example: https://kopano.example.com
	URL string `mapstructure:"url"`
	// GrapiURL is the Kopano grapi REST API endpoint.
	// Example: https://kopano.example.com/api/gc/v1
	GrapiURL string `mapstructure:"grapi_url"`
	// SocketPath is an alternative to URL for local Unix socket connections.
	// Example: /var/run/kopano/server.sock
	SocketPath    string `mapstructure:"socket_path"`
	TLSSkipVerify bool   `mapstructure:"tls_skip_verify"`
}

// OpenXchangeConfig configures the Open-Xchange HTTP API backend.
type OpenXchangeConfig struct {
	// URL is the Open-Xchange server base URL.
	// Example: https://ox.example.com
	URL string `mapstructure:"url"`
	// APIVersion selects the OX API version ("v1" or "v2"). Default: "v1".
	APIVersion    string `mapstructure:"api_version"`
	TLSSkipVerify bool   `mapstructure:"tls_skip_verify"`
}

// Load reads configuration from a TOML file via Viper, applying defaults.
// cfgFile may be empty — if so, Viper searches for "config.toml" in the
// current directory, $HOME/.go-activesync/, and /etc/go-activesync/.
func Load(cfgFile string) (*Config, error) {
	v := viper.New()

	// Defaults
	v.SetDefault("server.addr", ":8080")
	v.SetDefault("server.log_level", "info")
	v.SetDefault("server.enforce_provisioning", false)
	v.SetDefault("backend.type", "imap")
	v.SetDefault("backend.imap.port", 993)
	v.SetDefault("backend.imap.tls", true)
	v.SetDefault("backend.imap.auth", "plain")
	v.SetDefault("backend.maildir.user_path_template", "{{ .Username }}")
	v.SetDefault("backend.openxchange.api_version", "v1")

	// Config file
	v.SetConfigType("toml")
	if cfgFile != "" {
		v.SetConfigFile(cfgFile)
	} else {
		v.SetConfigName("config")
		v.AddConfigPath(".")
		v.AddConfigPath("$HOME/.go-activesync")
		v.AddConfigPath("/etc/go-activesync")
	}

	// Environment variables: GO_ACTIVESYNC_SERVER_ADDR, etc.
	v.SetEnvPrefix("GO_ACTIVESYNC")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		if _, notFound := err.(viper.ConfigFileNotFoundError); !notFound {
			return nil, fmt.Errorf("config: read %q: %w", v.ConfigFileUsed(), err)
		}
		// No config file found — use defaults and env only (acceptable for dev)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("config: unmarshal: %w", err)
	}

	return &cfg, nil
}

// Validate returns an error if the configuration is invalid.
func (c *Config) Validate() error {
	validTypes := map[string]bool{
		"imap": true, "maildir": true, "carddav": true, "caldav": true,
		"combined": true, "zimbra": true, "kopano": true, "zarafa": true,
		"openxchange": true,
	}
	if !validTypes[c.Backend.Type] {
		return fmt.Errorf("config: backend.type %q is not valid; choose from: %s",
			c.Backend.Type, "imap, maildir, carddav, caldav, combined, zimbra, kopano, zarafa, openxchange")
	}
	if c.Server.TLSCert != "" && c.Server.TLSKey == "" {
		return fmt.Errorf("config: server.tls_cert set but server.tls_key is missing")
	}
	if c.Server.TLSKey != "" && c.Server.TLSCert == "" {
		return fmt.Errorf("config: server.tls_key set but server.tls_cert is missing")
	}
	return nil
}
