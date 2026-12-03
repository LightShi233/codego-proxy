package server

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtractUsageFromSSE(t *testing.T) {
	sse := "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":1200,\"completion_tokens\":50,\"prompt_tokens_details\":{\"cached_tokens\":1024},\"opencode\":{\"tokens\":{\"cache_read\":1024,\"cache_write_5m\":176}}}}\n\n" +
		"data: [DONE]\n\n"
	u, ok := extractUsageFromSSE([]byte(sse))
	if !ok {
		t.Fatal("expected usage")
	}
	if u.PromptTokens != 1200 || u.CachedTokens != 1024 || u.CompletionTokens != 50 || u.CacheWrite != 176 {
		t.Fatalf("unexpected usage: %+v", u)
	}
}

func TestRelayJSONParsesUsage(t *testing.T) {
	body := `{"choices":[],"usage":{"prompt_tokens":100,"completion_tokens":10,"prompt_tokens_details":{"cached_tokens":80}}}`
	rec := httptest.NewRecorder()
	u, ok := relayJSON(rec, strings.NewReader(body))
	if !ok || u.PromptTokens != 100 || u.CachedTokens != 80 {
		t.Fatalf("usage=%+v ok=%v", u, ok)
	}
	if rec.Body.String() != body {
		t.Fatalf("body altered: %s", rec.Body.String())
	}
}

func TestTotalsCacheHitPct(t *testing.T) {
	r := NewLogRing(10)
	r.Add(LogEntry{HasUsage: true, Usage: Usage{PromptTokens: 100, CachedTokens: 80, CompletionTokens: 5}})
	r.Add(LogEntry{HasUsage: true, Usage: Usage{PromptTokens: 100, CachedTokens: 20, CompletionTokens: 5}})
	r.Add(LogEntry{HasUsage: false})
	got := r.Totals()
	if got.Requests != 2 || got.Prompt != 200 || got.Cached != 100 {
		t.Fatalf("totals %+v", got)
	}
	if got.CacheHitPct < 49.9 || got.CacheHitPct > 50.1 {
		t.Fatalf("pct %v", got.CacheHitPct)
	}
}
