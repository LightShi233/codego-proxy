package dsh

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func specs() []ModelSpec {
	return []ModelSpec{
		{
			ID: "deepseek-v4.1-flash", Name: "DeepSeek V4.1 Flash",
			ContextWindow: 1_000_000, MaxOutputTokens: 384_000,
			Vision: true, Reasoning: true,
			Efforts: []string{"max", "low", "bogus", "high"},
		},
		{ID: "plain-model", ContextWindow: 0, MaxOutputTokens: 0},
	}
}

func TestApplyCreatesHomePatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cordis.patch.yml")

	res, err := Apply(path, "http://127.0.0.1:32130/v1", "qgp_test", "OpenCode Go", specs())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Created || res.Models != 2 || res.BackupPath != "" {
		t.Fatalf("unexpected result: %+v", res)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{
		"- id: llm-pi-ai-qgp",
		"name: '@deepseek-ai/dsh-llm-pi-ai/provider'",
		"provider: qgp",
		"baseURL: \"http://127.0.0.1:32130/v1\"",
		"Authorization: \"Bearer qgp_test\"",
		"maxTokens: 384000",
		"input: [text, image]",
		"off: none",
		"max: max",
		"low: low",
		"high: high",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "bogus") {
		t.Fatalf("unsupported effort leaked:\n%s", text)
	}
	if strings.Contains(text, "reasoningEfforts") && strings.Count(text, "reasoningEfforts") != 1 {
		t.Fatalf("non-reasoning model must omit reasoningEfforts:\n%s", text)
	}
	if strings.Contains(text, "plain-model") && strings.Contains(text, "off: none\n          plain-model") {
		t.Fatalf("unexpected ordering")
	}
}

func TestApplyUpdatesInPlaceAndKeepsOtherRows(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cordis.patch.yml")
	original := `# machine-local preferences
- id: agent-default-model
  name: "@deepseek-ai/dsh-agent-default-model"
  config:
    provider: deepseek-account
    model: deepseek-flash
- id: llm-pi-ai-qgp
  name: '@deepseek-ai/dsh-llm-pi-ai/provider'
  config:
    provider: qgp
    baseURL: "http://127.0.0.1:9999/v1"
    models:
      - id: old-model
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Apply(path, "http://127.0.0.1:32130/v1", "qgp_new", "", specs())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Updated || res.Created || res.BackupPath == "" {
		t.Fatalf("unexpected result: %+v", res)
	}
	raw, _ := os.ReadFile(path)
	text := string(raw)
	if strings.Count(text, "- id: llm-pi-ai-qgp") != 1 {
		t.Fatalf("entry duplicated:\n%s", text)
	}
	if !strings.Contains(text, "- id: agent-default-model") || !strings.Contains(text, "# machine-local preferences") {
		t.Fatalf("other rows or comments lost:\n%s", text)
	}
	if strings.Contains(text, "old-model") || strings.Contains(text, "9999") {
		t.Fatalf("old managed block survived:\n%s", text)
	}
	backup, err := os.ReadFile(res.BackupPath)
	if err != nil || string(backup) != original {
		t.Fatalf("backup mismatch: %v", err)
	}
}

func TestApplyRefusesNonArrayPatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cordis.patch.yml")
	if err := os.WriteFile(path, []byte("plugins:\n  something: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(path, "http://127.0.0.1:32130/v1", "qgp_test", "", specs()); err == nil {
		t.Fatal("expected an error for a mapping-style patch")
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != "plugins:\n  something: true\n" {
		t.Fatalf("file was modified: %q", raw)
	}
}

func TestDiscoverFindsHomeAndProfiles(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "profiles", "desktop"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "profiles", "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "cordis.patch.yml")
	if err := os.WriteFile(path, []byte("- id: llm-pi-ai-qgp\n  name: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_HOME", home)

	targets := Discover()
	if len(targets) != 1 {
		t.Fatalf("targets = %d", len(targets))
	}
	target := targets[0]
	if target.Home != home || target.PatchPath != path || !target.Exists || !target.Managed {
		t.Fatalf("target = %+v", target)
	}
	if len(target.Profiles) != 2 || target.Profiles[0] != "desktop" || target.Profiles[1] != "web" {
		t.Fatalf("profiles = %v", target.Profiles)
	}
}
