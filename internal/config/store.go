package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/LightShi233/codego-proxy/internal/secret"
)

// Settings is the live configuration edited from the dashboard. Secrets are
// held decrypted in memory only and sealed with the PIN-derived key on disk.
type Settings struct {
	Host            string `json:"host"`
	Port            int    `json:"port"`
	UpstreamBase    string `json:"upstreamBase"`
	APIKey          string `json:"-"`
	ProxyKey        string `json:"-"`
	Egress          string `json:"egress"`
	UpstreamTimeout string `json:"upstreamTimeout"`
}

// diskSettings is the on-disk shape. Secrets are encrypted blobs sealed by the
// PIN; the PIN itself is never stored.
type diskSettings struct {
	Host            string       `json:"host"`
	Port            int          `json:"port"`
	UpstreamBase    string       `json:"upstreamBase"`
	Egress          string       `json:"egress"`
	UpstreamTimeout string       `json:"upstreamTimeout"`
	APIKeyEnc       *secret.Blob `json:"apiKeyEnc,omitempty"`
	ProxyKeyEnc     *secret.Blob `json:"proxyKeyEnc,omitempty"`
	// Legacy plaintext fields, read once to migrate an old file (no PIN yet).
	LegacyAPIKey   string `json:"apiKey,omitempty"`
	LegacyProxyKey string `json:"proxyKey,omitempty"`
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
	pin  string
	// hasSecrets reports whether the on-disk file already holds encrypted
	// secrets that require a PIN to reveal.
	hasSecrets bool
}

// LoadStore reads the config file. If it contains encrypted secrets the store
// is locked until Unlock is called with the correct PIN.
func LoadStore(path string) (*Store, error) {
	st := &Store{path: path}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		var ds diskSettings
		if err := json.Unmarshal(raw, &ds); err != nil {
			return nil, err
		}
		st.cur = normalize(Settings{
			Host: ds.Host, Port: ds.Port, UpstreamBase: ds.UpstreamBase,
			Egress: ds.Egress, UpstreamTimeout: ds.UpstreamTimeout,
		})
		st.hasSecrets = ds.APIKeyEnc != nil || ds.ProxyKeyEnc != nil
	case errors.Is(err, os.ErrNotExist):
		st.cur = normalize(seedFromEnv(Defaults()))
	default:
		return nil, err
	}
	return st, nil
}

// NeedsUnlock reports whether a PIN is required before requests can be served.
func (st *Store) NeedsUnlock() bool {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.hasSecrets && st.pin == ""
}

// Unlock derives the key from pin, decrypts stored secrets into memory, and
// caches the PIN so later writes re-seal with the same key.
func (st *Store) Unlock(pin string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	raw, err := os.ReadFile(st.path)
	if errors.Is(err, os.ErrNotExist) {
		st.pin = pin
		return st.persistLocked(st.cur)
	}
	if err != nil {
		return err
	}
	var ds diskSettings
	if err := json.Unmarshal(raw, &ds); err != nil {
		return err
	}
	if ds.APIKeyEnc != nil {
		v, err := secret.Decrypt(pin, ds.APIKeyEnc)
		if err != nil {
			return err
		}
		st.cur.APIKey = v
	}
	if ds.ProxyKeyEnc != nil {
		v, err := secret.Decrypt(pin, ds.ProxyKeyEnc)
		if err != nil {
			return err
		}
		st.cur.ProxyKey = v
	}
	// Legacy plaintext migration: absorb it under the new PIN and rewrite.
	migrated := false
	if ds.LegacyAPIKey != "" {
		st.cur.APIKey = strings.TrimSpace(ds.LegacyAPIKey)
		migrated = true
	}
	if ds.LegacyProxyKey != "" {
		st.cur.ProxyKey = strings.TrimSpace(ds.LegacyProxyKey)
		migrated = true
	}
	st.pin = pin
	st.hasSecrets = st.cur.APIKey != "" || st.cur.ProxyKey != ""
	if migrated {
		return st.persistLocked(st.cur)
	}
	return nil
}

// SetPIN re-seals current secrets under a new PIN (e.g. first setup or change).
func (st *Store) SetPIN(pin string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if strings.TrimSpace(pin) == "" {
		return errors.New("PIN must not be empty")
	}
	st.pin = pin
	st.hasSecrets = st.cur.APIKey != "" || st.cur.ProxyKey != ""
	return st.persistLocked(st.cur)
}

// Get returns a copy of the current settings. Secrets are present only when the
// store is unlocked; while locked APIKey/ProxyKey are empty.
func (st *Store) Get() Settings {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.cur
}

// View is a masked snapshot safe to send to the dashboard: it never carries the
// decrypted secrets, only whether a key is set and whether the store is locked.
type View struct {
	Host            string `json:"host"`
	Port            int    `json:"port"`
	UpstreamBase    string `json:"upstreamBase"`
	ProxyKey        string `json:"-"`
	Egress          string `json:"egress"`
	UpstreamTimeout string `json:"upstreamTimeout"`
	APIKey          string `json:"-"`
	APIKeySet       bool   `json:"apiKeySet"`
	ProxyKeySet     bool   `json:"proxyKeySet"`
	Locked          bool   `json:"locked"`
}

// View returns the masked snapshot for the dashboard.
func (st *Store) View() View {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return View{
		Host:            st.cur.Host,
		Port:            st.cur.Port,
		UpstreamBase:    st.cur.UpstreamBase,
		Egress:          st.cur.Egress,
		UpstreamTimeout: st.cur.UpstreamTimeout,
		APIKeySet:       st.cur.APIKey != "",
		ProxyKeySet:     st.cur.ProxyKey != "",
		Locked:          st.hasSecrets && st.pin == "",
	}
}

// Update replaces the settings and persists them. Secrets are sealed with the
// current PIN; a store without a PIN cannot persist secrets.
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
	ds := diskSettings{
		Host: s.Host, Port: s.Port, UpstreamBase: s.UpstreamBase,
		Egress: s.Egress, UpstreamTimeout: s.UpstreamTimeout,
	}
	var err error
	if ds.APIKeyEnc, err = sealSecret(st.pin, s.APIKey); err != nil {
		return err
	}
	if ds.ProxyKeyEnc, err = sealSecret(st.pin, s.ProxyKey); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(ds, "", "  ")
	if err != nil {
		return err
	}
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	_ = os.Chmod(tmp, 0o600)
	return os.Rename(tmp, st.path)
}

func sealSecret(pin, plain string) (*secret.Blob, error) {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return nil, nil
	}
	if pin == "" {
		return nil, errors.New("cannot store a secret without a PIN")
	}
	return secret.Encrypt(pin, plain)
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
