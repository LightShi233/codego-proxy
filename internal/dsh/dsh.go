// Package dsh writes this shim into DeepSeek Harness's user patch layer.
//
// dsh composes its runtime from $DSH_HOME/profiles/<name>/cordis.patch.yml and
// then the machine-local $DSH_HOME/cordis.patch.yml. Both are top-level YAML
// arrays of loader entries. Adding an entry for the dedicated
// @deepseek-ai/dsh-llm-pi-ai/provider row declares one provider route without
// restating the whole llm-pi-ai config dict.
//
// Unlike Qoder, dsh has no encrypted secret store for provider credentials in
// this path: the local shim key travels as a plain Authorization header in the
// YAML file. The upstream OpenCode key still lives encrypted in this shim.
package dsh

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ProviderRoute is the route key shown by dsh; EntryID identifies the patch row
// so a re-apply updates it instead of stacking duplicates.
const (
	ProviderRoute = "qgp"
	EntryID       = "llm-pi-ai-qgp"
)

var entryHeader = regexp.MustCompile(`^- id:\s*["']?` + regexp.QuoteMeta(EntryID) + `["']?\s*(#.*)?$`)

// Target is the dsh home found on this machine.
type Target struct {
	Home      string   `json:"home"`
	PatchPath string   `json:"patchPath"`
	Exists    bool     `json:"exists"`
	Profiles  []string `json:"profiles"`
	Managed   bool     `json:"managed"`
}

// ModelSpec is one model already translated from the gateway catalog.
type ModelSpec struct {
	ID              string
	Name            string
	ContextWindow   int
	MaxOutputTokens int
	Vision          bool
	Reasoning       bool
	Efforts         []string
}

// Result reports what was written.
type Result struct {
	PatchPath  string `json:"patchPath"`
	BackupPath string `json:"backupPath,omitempty"`
	Models     int    `json:"models"`
	Created    bool   `json:"created"`
	Updated    bool   `json:"updated"`
}

// dshThinkingLevels are the effort levels this gateway can carry, in dsh's
// canonical order. "off" is emitted as the wire value "none", which the
// gateway honours (enable_thinking:false is ignored).
var dshThinkingLevels = []string{"low", "medium", "high", "xhigh", "max"}

func dshHome() string {
	if v := strings.TrimSpace(os.Getenv("DSH_HOME")); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".dsh")
}

// Discover returns the dsh home when it exists, with the profile names dsh
// would compose under it.
func Discover() []Target {
	home := dshHome()
	if home == "" {
		return nil
	}
	info, err := os.Stat(home)
	if err != nil || !info.IsDir() {
		return nil
	}
	t := Target{Home: home, PatchPath: filepath.Join(home, "cordis.patch.yml")}
	if st, err := os.Stat(t.PatchPath); err == nil {
		t.Exists = st.Mode().IsRegular()
	}
	profilesDir := filepath.Join(home, "profiles")
	if entries, err := os.ReadDir(profilesDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				t.Profiles = append(t.Profiles, entry.Name())
			}
		}
		sort.Strings(t.Profiles)
	}
	if raw, err := os.ReadFile(t.PatchPath); err == nil {
		t.Managed = managedBlock(string(raw)) != ""
	}
	return []Target{t}
}

// Apply merges one provider row into the home patch layer.
func Apply(patchPath, baseURL, apiKey, displayName string, specs []ModelSpec) (Result, error) {
	var result Result
	if strings.TrimSpace(patchPath) == "" {
		return result, errors.New("patch path is empty")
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

	original, err := os.ReadFile(patchPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return result, err
	}
	content := string(original)
	if strings.TrimSpace(content) != "" && !looksLikeArray(content) {
		return result, fmt.Errorf("%s 不是 patch 数组格式（应以 \"- id:\" 或 \"- name:\" 开头），请手动添加 provider", patchPath)
	}
	if strings.TrimSpace(content) == "[]" {
		content = ""
	}

	stripped, removed := stripManagedBlock(content)
	block := renderEntry(baseURL, apiKey, displayName, specs)
	var out string
	if strings.TrimSpace(stripped) == "" {
		out = block
	} else {
		out = strings.TrimRight(stripped, "\n") + "\n\n" + block
	}

	if len(original) > 0 {
		result.BackupPath = patchPath + ".bak-qgp-" + time.Now().Format("20060102T150405")
		if err := os.WriteFile(result.BackupPath, original, 0o600); err != nil {
			return result, fmt.Errorf("write backup: %w", err)
		}
	} else {
		result.Created = true
	}
	if err := os.MkdirAll(filepath.Dir(patchPath), 0o755); err != nil {
		return result, err
	}
	tmp := patchPath + ".qgp.tmp"
	if err := os.WriteFile(tmp, []byte(out), 0o600); err != nil {
		return result, err
	}
	if err := os.Rename(tmp, patchPath); err != nil {
		_ = os.Remove(tmp)
		return result, fmt.Errorf("replace %s: %w", patchPath, err)
	}

	result.PatchPath = patchPath
	result.Models = countSpecs(specs)
	result.Updated = removed
	return result, nil
}

func looksLikeArray(content string) bool {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || trimmed == "---" {
			continue
		}
		return strings.HasPrefix(trimmed, "-")
	}
	return true
}

// stripManagedBlock removes this shim's own top-level entry. Nested list items
// are indented, so a line starting with "- " at column zero starts the next
// top-level entry.
func stripManagedBlock(content string) (string, bool) {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	removed := false
	for i := 0; i < len(lines); i++ {
		if entryHeader.MatchString(lines[i]) {
			removed = true
			i++
			for i < len(lines) && !strings.HasPrefix(lines[i], "-") {
				i++
			}
			i--
			continue
		}
		out = append(out, lines[i])
	}
	return strings.Join(out, "\n"), removed
}

func managedBlock(content string) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if !entryHeader.MatchString(line) {
			continue
		}
		end := i + 1
		for end < len(lines) && !strings.HasPrefix(lines[end], "-") {
			end++
		}
		return strings.Join(lines[i:end], "\n")
	}
	return ""
}

func renderEntry(baseURL, apiKey, displayName string, specs []ModelSpec) string {
	var b strings.Builder
	b.WriteString("- id: " + EntryID + "\n")
	b.WriteString("  name: '@deepseek-ai/dsh-llm-pi-ai/provider'\n")
	b.WriteString("  config:\n")
	b.WriteString("    provider: " + ProviderRoute + "\n")
	b.WriteString("    displayName: " + quote(displayName) + "\n")
	b.WriteString("    api: openai-completions\n")
	b.WriteString("    baseURL: " + quote(strings.TrimRight(baseURL, "/")) + "\n")
	b.WriteString("    headers:\n")
	b.WriteString("      Authorization: " + quote("Bearer "+apiKey) + "\n")
	b.WriteString("    models:\n")
	for _, spec := range specs {
		id := strings.TrimSpace(spec.ID)
		if id == "" {
			continue
		}
		name := strings.TrimSpace(spec.Name)
		if name == "" {
			name = id
		}
		b.WriteString("      - id: " + quote(id) + "\n")
		b.WriteString("        name: " + quote(name) + "\n")
		b.WriteString("        contextWindow: " + strconv.Itoa(positive(spec.ContextWindow, 128_000)) + "\n")
		b.WriteString("        maxTokens: " + strconv.Itoa(positive(spec.MaxOutputTokens, 32_000)) + "\n")
		b.WriteString("        input: " + renderInput(spec.Vision) + "\n")
		if levels := normalizeEfforts(spec.Efforts); spec.Reasoning && len(levels) > 0 {
			b.WriteString("        reasoningEfforts:\n")
			b.WriteString("          off: none\n")
			for _, level := range levels {
				b.WriteString("          " + level + ": " + level + "\n")
			}
		}
	}
	return b.String()
}

func renderInput(vision bool) string {
	if vision {
		return "[text, image]"
	}
	return "[text]"
}

func normalizeEfforts(efforts []string) []string {
	allowed := map[string]int{}
	for i, name := range dshThinkingLevels {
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

func positive(v, fallback int) int {
	if v > 0 {
		return v
	}
	return fallback
}

func quote(s string) string { return strconv.Quote(s) }

func countSpecs(specs []ModelSpec) int {
	seen := map[string]bool{}
	n := 0
	for _, spec := range specs {
		id := strings.ToLower(strings.TrimSpace(spec.ID))
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		n++
	}
	return n
}
