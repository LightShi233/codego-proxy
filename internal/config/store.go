package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Settings is the user-editable configuration, persisted to disk and edited
// from the dashboard. Environment variables only seed first-run defaults.
type Settings struct {
	Host            string `json:"host"`
	Port            int    `json:"port"`
	UpstreamBase    string `json:"upstreamBase"`
	APIKey          string `json:"apiKey"`
	ProxyKey        string `json:"proxyKey"`
	Egress          string `json:"egress"`
	UpstreamTimeout string `json:"upstreamTimeout"`
}

// Defaults returns the initial settings used on first run.
func Defaults() Settings {
	return Settings{
		Host:            DefaultHost,
		Port:            DefaultPort,
		UpstreamBase:    "https://opencode.ai/inference/go",
		UpstreamTimeout: "30m",
	}
}

// Timeout parses UpstreamTimeout, falling back to 30 minutes.
func (s Settings) Timeout() time.Duration {
	if d, err := time.ParseDuration(strings.TrimSpace(s.UpstreamTimeout)); err == nil && d > 0 {
		return d
	}
	return 30 * time.Minute
}

// Store holds the live settings and persists them atomically.
type Store struct {
	path string
	mu   sync.RWMutex
	cur  Settings
}

// LoadStore reads settings from path, or creates them from the environment
// plus defaults when the file is absent.
func LoadStore(path string) (*Store, error) {
	st := &Store{path: path}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		var s Settings
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		st.cur = normalize(s)
	case os.IsNotExist(err):
		st.cur = normalize(seedFromEnv(Defaults()))
		if err := st.persistLocked(st.cur); err != nil {
			return nil, err
		}
	default:
		return nil, err
	}
	return st, nil
}

// Get returns a copy of the current settings.
func (st *Store) Get() Settings {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.cur
}

// Update replaces the settings and persists them.
func (st *Store) Update(next Settings) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.cur = normalize(next)
	return st.persistLocked(st.cur)
}

func (st *Store) persistLocked(s Settings) error {
	if err := os.MkdirAll(filepath.Dir(st.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, st.path)
}

// DefaultPath resolves the settings file location next to the binary.
func DefaultPath() string {
	if custom := strings.TrimSpace(os.Getenv("QGP_CONFIG")); custom != "" {
		return custom
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "qgp-config.json")
	}
	return "qgp-config.json"
}

func seedFromEnv(s Settings) Settings {
	if v := strings.TrimSpace(os.Getenv("OPENCODE_API_KEY")); v != "" {
		s.APIKey = v
	}
	if v := strings.TrimSpace(os.Getenv("QGP_UPSTREAM_BASE")); v != "" {
		s.UpstreamBase = v
	}
	if v := strings.TrimSpace(os.Getenv("QGP_PROXY_KEY")); v != "" {
		s.ProxyKey = v
	}
	if v := strings.TrimSpace(os.Getenv("QGP_EGRESS")); v != "" {
		s.Egress = v
	}
	if v := strings.TrimSpace(os.Getenv("QGP_HOST")); v != "" {
		s.Host = v
	}
	if v := strings.TrimSpace(os.Getenv("QGP_PORT")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 65535 {
			s.Port = n
		}
	}
	return s
}

func normalize(s Settings) Settings {
	if strings.TrimSpace(s.Host) == "" {
		s.Host = DefaultHost
	}
	if s.Port <= 0 || s.Port > 65535 {
		s.Port = DefaultPort
	}
	if strings.TrimSpace(s.UpstreamBase) == "" {
		s.UpstreamBase = "https://opencode.ai/inference/go"
	}
	s.UpstreamBase = strings.TrimRight(strings.TrimSpace(s.UpstreamBase), "/")
	if strings.TrimSpace(s.UpstreamTimeout) == "" {
		s.UpstreamTimeout = "30m"
	}
	s.APIKey = strings.TrimSpace(s.APIKey)
	s.ProxyKey = strings.TrimSpace(s.ProxyKey)
	s.Egress = strings.TrimSpace(s.Egress)
	return s
}

// Addr formats host:port.
func (s Settings) Addr() string {
	return s.Host + ":" + strconv.Itoa(s.Port)
}
