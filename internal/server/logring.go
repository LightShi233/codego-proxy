package server

import (
	"encoding/json"
	"strings"
	"sync"
	"time"
)

// Usage holds the token accounting for one request, taken from the upstream
// response so the dashboard can show real cache-hit ratios.
type Usage struct {
	PromptTokens     int `json:"promptTokens"`
	CompletionTokens int `json:"completionTokens"`
	CachedTokens     int `json:"cachedTokens"`
	// CacheWrite is the prompt tokens written into the cache (misses that were
	// stored for future reuse); upstream reports it under opencode.tokens.
	CacheWrite int `json:"cacheWrite"`
}

// LogEntry is one proxied request as shown in the dashboard.
type LogEntry struct {
	At       time.Time `json:"at"`
	Model    string    `json:"model"`
	Session  string    `json:"session"`
	Status   int       `json:"status"`
	Stream   bool      `json:"stream"`
	Error    string    `json:"error,omitempty"`
	Usage    Usage     `json:"usage"`
	HasUsage bool      `json:"hasUsage"`
}

// LogRing keeps the most recent N entries in memory for the dashboard.
type LogRing struct {
	mu      sync.Mutex
	entries []LogEntry
	max     int
}

// NewLogRing returns a ring holding up to max entries.
func NewLogRing(max int) *LogRing {
	if max <= 0 {
		max = 128
	}
	return &LogRing{entries: make([]LogEntry, 0, max), max: max}
}

// Add appends an entry, dropping the oldest when full.
func (r *LogRing) Add(entry LogEntry) {
	if entry.At.IsZero() {
		entry.At = time.Now()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.entries) >= r.max {
		r.entries = r.entries[1:]
	}
	r.entries = append(r.entries, entry)
}

// Recent returns the newest-first snapshot.
func (r *LogRing) Recent() []LogEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]LogEntry, len(r.entries))
	for i, e := range r.entries {
		out[len(r.entries)-1-i] = e
	}
	return out
}

// Totals aggregates token usage across recorded entries with usage data.
type Totals struct {
	Requests    int     `json:"requests"`
	Prompt      int     `json:"prompt"`
	Cached      int     `json:"cached"`
	Completion  int     `json:"completion"`
	CacheHitPct float64 `json:"cacheHitPct"`
}

// Totals sums usage and computes the cache-hit ratio over prompt tokens.
func (r *LogRing) Totals() Totals {
	r.mu.Lock()
	defer r.mu.Unlock()
	var t Totals
	for _, e := range r.entries {
		if !e.HasUsage {
			continue
		}
		t.Requests++
		t.Prompt += e.Usage.PromptTokens
		t.Cached += e.Usage.CachedTokens
		t.Completion += e.Usage.CompletionTokens
	}
	if t.Prompt > 0 {
		t.CacheHitPct = float64(t.Cached) / float64(t.Prompt) * 100
	}
	return t
}

// upstreamUsage mirrors the fields OpenCode Go returns in both the JSON body
// and the final SSE chunk's "usage" object.
type upstreamUsage struct {
	PromptTokens        int `json:"prompt_tokens"`
	CompletionTokens    int `json:"completion_tokens"`
	PromptTokensDetails *struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	Opencode *struct {
		Tokens struct {
			CacheRead  int `json:"cache_read"`
			CacheWrite int `json:"cache_write_5m"`
		} `json:"tokens"`
	} `json:"opencode"`
}

// toUsage normalizes upstream usage into our Usage. cached_tokens and
// opencode.tokens.cache_read carry the same number; prefer whichever is set.
func toUsage(u *upstreamUsage) (Usage, bool) {
	if u == nil {
		return Usage{}, false
	}
	cached := 0
	if u.PromptTokensDetails != nil {
		cached = u.PromptTokensDetails.CachedTokens
	}
	cacheWrite := 0
	if u.Opencode != nil {
		if u.Opencode.Tokens.CacheRead > cached {
			cached = u.Opencode.Tokens.CacheRead
		}
		cacheWrite = u.Opencode.Tokens.CacheWrite
	}
	return Usage{
		PromptTokens:     u.PromptTokens,
		CompletionTokens: u.CompletionTokens,
		CachedTokens:     cached,
		CacheWrite:       cacheWrite,
	}, true
}

// extractUsageFromSSE scans a raw SSE chunk buffer and returns the last usage
// object if present. Safe on partial data: it only parses complete "data:"
// lines whose JSON decodes.
func extractUsageFromSSE(data []byte) (Usage, bool) {
	var found Usage
	var ok bool
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(line[len("data:"):])
		if payload == "" || payload == "[DONE]" {
			continue
		}
		var probe struct {
			Usage *upstreamUsage `json:"usage"`
		}
		if err := json.Unmarshal([]byte(payload), &probe); err != nil {
			continue
		}
		if probe.Usage != nil {
			if u, has := toUsage(probe.Usage); has {
				found, ok = u, true
			}
		}
	}
	return found, ok
}
