package qoder

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeSettings(t *testing.T, dir, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readDoc(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("settings is not JSON: %v\n%s", err, raw)
	}
	return doc
}

func specs() []ModelSpec {
	return []ModelSpec{
		{
			ID: "deepseek-v4.1-flash", Name: "DeepSeek V4.1 Flash",
			ContextWindow: 1_000_000, MaxOutputTokens: 384_000,
			Vision: true, Reasoning: true,
			Efforts: []string{"max", "low", "bogus", "high", "low"},
		},
		{
			ID: "plain-model", Name: "",
			ContextWindow: 0, MaxOutputTokens: 0,
			Vision: false, Reasoning: false,
		},
	}
}

func TestApplyCreatesAndMerges(t *testing.T) {
	dir := t.TempDir()
	path := writeSettings(t, dir, `{
  "enabledPlugins": {"a": true},
  "providers": {
    "keep-me": {"baseUrl": "https://example.com/v1", "apiKey": "sk-x", "type": "openai-compatible", "model": "m"}
  }
}`)

	res, err := Apply(path, "http://127.0.0.1:32130/v1", "qgp_test", "OpenCode Go", "", specs())
	if err != nil {
		t.Fatal(err)
	}
	if res.ProviderID != DefaultProviderID || res.Models != 2 || res.Created || res.Updated {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.BackupPath == "" {
		t.Fatal("expected a backup")
	}
	backup, err := os.ReadFile(res.BackupPath)
	if err != nil || len(backup) == 0 {
		t.Fatalf("backup unreadable: %v", err)
	}

	doc := readDoc(t, path)
	if _, ok := doc["enabledPlugins"]; !ok {
		t.Fatal("unrelated top-level keys must be preserved")
	}
	providers := doc["providers"].(map[string]any)
	if _, ok := providers["keep-me"]; !ok {
		t.Fatal("existing providers must be preserved")
	}
	entry := providers[DefaultProviderID].(map[string]any)
	if entry["baseUrl"] != "http://127.0.0.1:32130/v1" || entry["apiKey"] != "qgp_test" {
		t.Fatalf("endpoint fields wrong: %+v", entry)
	}
	if entry["type"] != "openai-compatible" || entry["protocol"] != "openai" || entry["authType"] != "bearer" {
		t.Fatalf("protocol fields wrong: %+v", entry)
	}
	if entry["model"] != "deepseek-v4.1-flash" {
		t.Fatalf("default model = %v", entry["model"])
	}

	models := entry["models"].([]any)
	first := models[0].(map[string]any)
	if first["contextWindow"].(float64) != 1_000_000 || first["maxOutputTokens"].(float64) != 384_000 {
		t.Fatalf("limits wrong: %+v", first)
	}
	caps := first["capabilities"].(map[string]any)
	if caps["vision"] != true {
		t.Fatalf("vision should be true: %+v", caps)
	}
	thinking := caps["thinking"].(map[string]any)
	if thinking["supportsEffort"] != true {
		t.Fatalf("effort should be supported: %+v", thinking)
	}
	if thinking["requiresBudgetForEnabled"] != false {
		t.Fatalf("thinking must be disableable: %+v", thinking)
	}
	levels := thinking["supportedEffortLevels"].([]any)
	want := []string{"low", "high", "max"}
	if len(levels) != len(want) {
		t.Fatalf("levels = %v, want %v", levels, want)
	}
	for i, level := range want {
		if levels[i] != level {
			t.Fatalf("levels = %v, want %v", levels, want)
		}
	}

	second := models[1].(map[string]any)
	if second["contextWindow"].(float64) != 128_000 || second["maxOutputTokens"].(float64) != 32_000 {
		t.Fatalf("defaults not applied: %+v", second)
	}
	secondCaps := second["capabilities"].(map[string]any)
	if _, ok := secondCaps["thinking"]; ok {
		t.Fatalf("non-reasoning model must omit thinking: %+v", secondCaps)
	}
}

func TestApplyReusesProviderPointingAtShim(t *testing.T) {
	dir := t.TempDir()
	path := writeSettings(t, dir, `{
  "providers": {
    "qoder-custom-abc": {"baseUrl": "http://localhost:32130/v1", "apiKey": "qgp_old", "model": "x"}
  }
}`)

	res, err := Apply(path, "http://127.0.0.1:32130/v1", "qgp_new", "OpenCode Go", "", specs())
	if err != nil {
		t.Fatal(err)
	}
	if res.ProviderID != "qoder-custom-abc" || !res.Updated {
		t.Fatalf("expected reuse, got %+v", res)
	}
	providers := readDoc(t, path)["providers"].(map[string]any)
	if len(providers) != 1 {
		t.Fatalf("expected one provider, got %d", len(providers))
	}
}

func TestApplyDoesNotClobberInvalidJSON(t *testing.T) {
	dir := t.TempDir()
	path := writeSettings(t, dir, `{"providers": {`)

	if _, err := Apply(path, "http://127.0.0.1:32130/v1", "qgp_test", "x", "", specs()); err == nil {
		t.Fatal("expected an error for invalid settings JSON")
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != `{"providers": {` {
		t.Fatalf("file was modified: %q %v", raw, err)
	}
}

func TestApplyCreatesMissingSettingsFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")

	res, err := Apply(path, "http://127.0.0.1:32130/v1", "qgp_test", "", "", specs())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Created || res.BackupPath != "" {
		t.Fatalf("unexpected result: %+v", res)
	}
	entry := readDoc(t, path)["providers"].(map[string]any)[DefaultProviderID].(map[string]any)
	if entry["displayName"] != "OpenCode Go" {
		t.Fatalf("display name default missing: %+v", entry)
	}
}

func TestDiscoverFindsShimProvider(t *testing.T) {
	root := t.TempDir()
	cnDir := filepath.Join(root, "cn")
	intlDir := filepath.Join(root, "intl")
	writeSettings(t, cnDir, `{"providers": {
  "qoder-custom-shim": {"baseUrl": "http://127.0.0.1:32130/v1", "apiKey": "qgp_x"},
  "other": {"baseUrl": "https://example.com/v1"}
}}`)
	writeSettings(t, intlDir, `{"providers": {}}`)
	t.Setenv("QODERCN_CONFIG_DIR", cnDir)
	t.Setenv("QODER_CONFIG_DIR", intlDir)

	targets := Discover(32130)
	if len(targets) != 2 {
		t.Fatalf("targets = %d, want 2", len(targets))
	}
	if targets[0].Flavor != "Qoder CN" || targets[0].ShimProviderID != "qoder-custom-shim" {
		t.Fatalf("shim target not first: %+v", targets)
	}
	if targets[0].ProviderCount != 2 || !targets[0].Exists {
		t.Fatalf("target inspection wrong: %+v", targets[0])
	}
	if targets[1].Flavor != "Qoder" || targets[1].ShimProviderID != "" {
		t.Fatalf("second target wrong: %+v", targets[1])
	}
}
