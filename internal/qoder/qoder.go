// Package qoder discovers Qoder's settings file and writes this shim in as a
// custom OpenAI-compatible provider.
//
// Qoder keeps custom providers in the global settings file, plain JSON and in
// the clear, under the "providers" key:
//
//	~/.qoder-cn/settings.json   Qoder CN
//	~/.qoder/settings.json      Qoder (international)
//
// The directory can be overridden with QODERCN_CONFIG_DIR / QODER_CONFIG_DIR,
// matching the runtime. Provider entries are validated by Qoder on load; the
// shape written here mirrors what its own UI produces.
package qoder

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DefaultProviderID is used when no existing provider already points at this
// shim. The id must satisfy Qoder's /^[A-Za-z0-9][A-Za-z0-9._-]*$/ rule.
const DefaultProviderID = "qoder-custom-opencode-go"

// qoderEfforts is the only effort vocabulary Qoder accepts for a custom model.
var qoderEfforts = []string{"low", "medium", "high", "xhigh", "max"}

// Target is one Qoder installation found on this machine.
type Target struct {
	Flavor        string `json:"flavor"`
	Dir           string `json:"dir"`
	SettingsPath  string `json:"settingsPath"`
	Exists        bool   `json:"exists"`
	LastModified  int64  `json:"lastModified"`
	ProviderCount int    `json:"providerCount"`
	// ShimProviderID names an existing provider entry that already points at
	// this shim, so a re-apply updates it instead of adding a duplicate.
	ShimProviderID string `json:"shimProviderId,omitempty"`
}

// ModelSpec is one model to expose to Qoder, already translated from the
// gateway catalog by the caller.
type ModelSpec struct {
	ID              string
	Name            string
	ContextWindow   int
	MaxOutputTokens int
	Vision          bool
	Reasoning       bool
	Efforts         []string
}

// ApplyResult reports what was written.
type ApplyResult struct {
	SettingsPath string `json:"settingsPath"`
	ProviderID   string `json:"providerId"`
	Models       int    `json:"models"`
	BackupPath   string `json:"backupPath,omitempty"`
	Created      bool   `json:"created"`
	Updated      bool   `json:"updated"`
}

// Discover lists Qoder installations that exist on this machine. An entry is
// returned for every directory present, even before it has a settings file.
func Discover(shimPort int) []Target {
	type candidate struct{ flavor, dir string }
	candidates := []candidate{
		{flavor: "Qoder CN", dir: configDir("QODERCN_CONFIG_DIR", ".qoder-cn")},
		{flavor: "Qoder", dir: configDir("QODER_CONFIG_DIR", ".qoder")},
	}

	var targets []Target
	seen := map[string]bool{}
	for _, c := range candidates {
		dir := filepath.Clean(c.dir)
		if dir == "" || seen[dir] {
			continue
		}
		seen[dir] = true
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		t := Target{
			Flavor:       c.flavor,
			Dir:          dir,
			SettingsPath: filepath.Join(dir, "settings.json"),
		}
		if st, err := os.Stat(t.SettingsPath); err == nil {
			t.Exists = true
			t.LastModified = st.ModTime().UnixMilli()
		}
		t.ProviderCount, t.ShimProviderID = inspect(t.SettingsPath, shimPort)
		targets = append(targets, t)
	}

	// Prefer the installation that already holds this shim, then the most
	// recently touched settings file.
	sort.SliceStable(targets, func(i, j int) bool {
		if (targets[i].ShimProviderID != "") != (targets[j].ShimProviderID != "") {
			return targets[i].ShimProviderID != ""
		}
		if targets[i].Exists != targets[j].Exists {
			return targets[i].Exists
		}
		if targets[i].LastModified != targets[j].LastModified {
			return targets[i].LastModified > targets[j].LastModified
		}
		return targets[i].Flavor < targets[j].Flavor
	})
	return targets
}

func configDir(env, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(env)); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, fallback)
}

func inspect(path string, shimPort int) (count int, shimID string) {
	doc, _, err := readSettings(path)
	if err != nil || doc == nil {
		return 0, ""
	}
	providers, err := decodeProviders(doc)
	if err != nil {
		return 0, ""
	}
	ids := make([]string, 0, len(providers))
	for id := range providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if matchesShim(providers[id], shimPort) {
			shimID = id
			break
		}
	}
	return len(providers), shimID
}

func readSettings(path string) (map[string]json.RawMessage, []byte, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]json.RawMessage{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	trimmed := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &doc); err != nil {
		return nil, nil, fmt.Errorf("%s is not a JSON object: %w", path, err)
	}
	if doc == nil {
		doc = map[string]json.RawMessage{}
	}
	return doc, raw, nil
}

func decodeProviders(doc map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	raw, ok := doc["providers"]
	if !ok || len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		return map[string]json.RawMessage{}, nil
	}
	var providers map[string]json.RawMessage
	if err := json.Unmarshal(raw, &providers); err != nil {
		return nil, fmt.Errorf("settings providers is not an object: %w", err)
	}
	if providers == nil {
		providers = map[string]json.RawMessage{}
	}
	return providers, nil
}

type existingProvider struct {
	BaseURL string `json:"baseUrl"`
	APIKey  string `json:"apiKey"`
}

func matchesShim(raw json.RawMessage, shimPort int) bool {
	var p existingProvider
	if json.Unmarshal(raw, &p) == nil && sameEndpoint(p.BaseURL, shimPort) {
		return true
	}
	return false
}

// sameEndpoint reports whether a provider base URL addresses this shim's local
// /v1 endpoint. Loopback spellings are treated as equivalent so an entry typed
// as localhost is reused rather than duplicated.
func sameEndpoint(base string, shimPort int) bool {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || u.Host == "" {
		return false
	}
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	if port != strconv.Itoa(shimPort) {
		return false
	}
	host := strings.ToLower(strings.Trim(u.Hostname(), "[]"))
	switch host {
	case "localhost", "0.0.0.0", "::", "::1", "127.0.0.1":
	default:
		return false
	}
	return strings.Trim(u.Path, "/") == "v1"
}

type modelEntry struct {
	Model           string       `json:"model"`
	DisplayName     string       `json:"displayName"`
	ContextWindow   int          `json:"contextWindow"`
	MaxOutputTokens int          `json:"maxOutputTokens"`
	Capabilities    capabilities `json:"capabilities"`
}

type capabilities struct {
	Vision   bool      `json:"vision"`
	Thinking *thinking `json:"thinking,omitempty"`
}

type thinking struct {
	Modes []string `json:"modes"`
	// RequiresBudgetForEnabled false is what makes Qoder expose the "none"
	// effort. The gateway honours reasoning_effort:"none" (and ignores
	// enable_thinking:false), so this is the working way to turn thinking off.
	RequiresBudgetForEnabled *bool    `json:"requiresBudgetForEnabled,omitempty"`
	SupportsEffort           bool     `json:"supportsEffort"`
	SupportedEffortLevels    []string `json:"supportedEffortLevels,omitempty"`
}

type providerEntry struct {
	BaseURL     string       `json:"baseUrl"`
	APIKey      string       `json:"apiKey"`
	Type        string       `json:"type"`
	Protocol    string       `json:"protocol"`
	AuthType    string       `json:"authType"`
	Model       string       `json:"model"`
	Models      []modelEntry `json:"models"`
	DisplayName string       `json:"displayName"`
}

// Apply merges one provider entry into Qoder's settings file, preserving every
// other key. It backs the previous file up before writing.
func Apply(settingsPath, baseURL, apiKey, displayName, defaultModel string, specs []ModelSpec) (ApplyResult, error) {
	var result ApplyResult
	if strings.TrimSpace(settingsPath) == "" {
		return result, errors.New("settings path is empty")
	}
	if strings.TrimSpace(baseURL) == "" || strings.TrimSpace(apiKey) == "" {
		return result, errors.New("base URL and local access key are required")
	}
	if len(specs) == 0 {
		return result, errors.New("select at least one model")
	}
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		displayName = "OpenCode Go"
	}

	doc, original, err := readSettings(settingsPath)
	if err != nil {
		return result, err
	}
	providers, err := decodeProviders(doc)
	if err != nil {
		return result, err
	}

	providerID := DefaultProviderID
	existingIDs := make([]string, 0, len(providers))
	for id := range providers {
		existingIDs = append(existingIDs, id)
	}
	sort.Strings(existingIDs)
	for _, id := range existingIDs {
		if matchesShim(providers[id], portOf(baseURL)) {
			providerID = id
			result.Updated = true
			break
		}
	}

	models := make([]modelEntry, 0, len(specs))
	seen := map[string]bool{}
	for _, spec := range specs {
		id := strings.TrimSpace(spec.ID)
		if id == "" || seen[strings.ToLower(id)] {
			continue
		}
		seen[strings.ToLower(id)] = true
		models = append(models, modelEntry{
			Model:           id,
			DisplayName:     displayNameOf(spec),
			ContextWindow:   positive(spec.ContextWindow, 128_000),
			MaxOutputTokens: positive(spec.MaxOutputTokens, 32_000),
			Capabilities: capabilities{
				Vision:   spec.Vision,
				Thinking: thinkingOf(spec),
			},
		})
	}
	if len(models) == 0 {
		return result, errors.New("no usable model ids")
	}

	defaultModel = strings.TrimSpace(defaultModel)
	if defaultModel == "" || !seen[strings.ToLower(defaultModel)] {
		defaultModel = models[0].Model
	}

	entry := providerEntry{
		BaseURL:     strings.TrimRight(baseURL, "/"),
		APIKey:      apiKey,
		Type:        "openai-compatible",
		Protocol:    "openai",
		AuthType:    "bearer",
		Model:       defaultModel,
		Models:      models,
		DisplayName: displayName,
	}
	rawEntry, err := json.Marshal(entry)
	if err != nil {
		return result, err
	}
	providers[providerID] = rawEntry

	rawProviders, err := json.Marshal(providers)
	if err != nil {
		return result, err
	}
	doc["providers"] = rawProviders

	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return result, err
	}
	out = append(out, '\n')

	if len(original) > 0 {
		result.BackupPath = settingsPath + ".bak-qgp-" + time.Now().Format("20060102T150405")
		if err := os.WriteFile(result.BackupPath, original, 0o600); err != nil {
			return result, fmt.Errorf("write backup: %w", err)
		}
	} else {
		result.Created = true
	}

	tmp := settingsPath + ".qgp.tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return result, err
	}
	if err := os.Rename(tmp, settingsPath); err != nil {
		_ = os.Remove(tmp)
		return result, fmt.Errorf("replace %s (quit Qoder and retry): %w", settingsPath, err)
	}

	result.SettingsPath = settingsPath
	result.ProviderID = providerID
	result.Models = len(models)
	return result, nil
}

// thinkingOf emits the capability shape Qoder's own UI writes for a reasoning
// model, and nothing at all for a non-reasoning one (Qoder then defaults to
// thinking disabled).
func thinkingOf(spec ModelSpec) *thinking {
	if !spec.Reasoning {
		return nil
	}
	levels := normalizeEfforts(spec.Efforts)
	no := false
	t := &thinking{Modes: []string{"enabled"}, RequiresBudgetForEnabled: &no}
	if len(levels) > 0 {
		t.SupportsEffort = true
		t.SupportedEffortLevels = levels
	}
	return t
}

func normalizeEfforts(efforts []string) []string {
	allowed := map[string]int{}
	for i, name := range qoderEfforts {
		allowed[name] = i
	}
	seen := map[string]bool{}
	var out []string
	for _, e := range efforts {
		e = strings.ToLower(strings.TrimSpace(e))
		if _, ok := allowed[e]; ok && !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return allowed[out[i]] < allowed[out[j]] })
	return out
}

func displayNameOf(spec ModelSpec) string {
	if name := strings.TrimSpace(spec.Name); name != "" {
		return name
	}
	return spec.ID
}

func positive(v, fallback int) int {
	if v > 0 {
		return v
	}
	return fallback
}

func portOf(baseURL string) int {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return 0
	}
	port, _ := strconv.Atoi(u.Port())
	if port == 0 {
		if u.Scheme == "https" {
			port = 443
		} else {
			port = 80
		}
	}
	return port
}
