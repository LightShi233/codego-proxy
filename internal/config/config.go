package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the proxy's runtime configuration, read once from the environment.
type Config struct {
	Host         string
	Port         int
	UpstreamBase string
	APIKey       string
	// ProxyKey gates the local /v1 endpoints. Empty disables local auth.
	ProxyKey string
	// Egress is an optional http/https/socks5/socks5h exit for upstream calls.
	Egress          string
	UpstreamTimeout time.Duration
}

const (
	DefaultHost    = "127.0.0.1"
	DefaultPort    = 32126
	defaultTimeout = 30 * time.Minute
)

// Load reads configuration from the environment with local-first defaults.
func Load() Config {
	cfg := Config{
		Host:            firstNonEmpty(os.Getenv("QGP_HOST"), DefaultHost),
		UpstreamBase:    firstNonEmpty(os.Getenv("QGP_UPSTREAM_BASE"), "https://opencode.ai/inference/go"),
		APIKey:          strings.TrimSpace(os.Getenv("OPENCODE_API_KEY")),
		ProxyKey:        strings.TrimSpace(os.Getenv("QGP_PROXY_KEY")),
		Egress:          strings.TrimSpace(os.Getenv("QGP_EGRESS")),
		UpstreamTimeout: defaultTimeout,
	}
	if port := strings.TrimSpace(os.Getenv("QGP_PORT")); port != "" {
		if n, err := strconv.Atoi(port); err == nil && n > 0 && n <= 65535 {
			cfg.Port = n
		}
	}
	if cfg.Port == 0 {
		cfg.Port = DefaultPort
	}
	return cfg
}

// Addr is the listen address.
func (c Config) Addr() string {
	return c.Host + ":" + strconv.Itoa(c.Port)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
