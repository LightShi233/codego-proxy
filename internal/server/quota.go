package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/LightShi233/codego-proxy/internal/upstream"
)

// quotaWindow is one allowance window from the gateway's /v1/usage meter.
type quotaWindow struct {
	Percent  float64 `json:"percent"`
	Status   string  `json:"status"`
	ResetsAt string  `json:"resetsAt"`
}

// quotaSnapshot is the gateway's rolling/weekly/monthly allowance. Any window
// the gateway omits stays nil.
type quotaSnapshot struct {
	Rolling *quotaWindow `json:"rolling,omitempty"`
	Weekly  *quotaWindow `json:"weekly,omitempty"`
	Monthly *quotaWindow `json:"monthly,omitempty"`
}

// quotaCache memoizes the meter. The dashboard polls status every few seconds,
// and the gateway only changes usage on requests, so a short TTL is enough.
type quotaCache struct {
	mu   sync.Mutex
	at   time.Time
	snap quotaSnapshot
	err  string
	ok   bool
}

const (
	quotaTTL      = 60 * time.Second
	quotaErrorTTL = 15 * time.Second
)

// usageSnapshot returns the cached allowance, refreshing it when stale. The
// second value is a diagnostic shown by the dashboard when the meter fails.
func (s *Server) usageSnapshot(ctx context.Context) (quotaSnapshot, string) {
	s.quota.mu.Lock()
	defer s.quota.mu.Unlock()

	ttl := quotaTTL
	if s.quota.err != "" {
		ttl = quotaErrorTTL
	}
	if s.quota.ok && time.Since(s.quota.at) < ttl {
		return s.quota.snap, s.quota.err
	}

	snap, err := s.fetchUsage(ctx)
	s.quota.at = time.Now()
	s.quota.ok = true
	if err != nil {
		s.quota.err = err.Error()
		s.quota.snap = quotaSnapshot{}
		return s.quota.snap, s.quota.err
	}
	s.quota.err = ""
	s.quota.snap = snap
	return snap, ""
}

func (s *Server) fetchUsage(ctx context.Context) (quotaSnapshot, error) {
	var snap quotaSnapshot
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cfg := s.store.Get()
	if cfg.APIKey == "" {
		return snap, fmt.Errorf("尚未配置上游 API Key")
	}
	client := s.client()
	// Usage carries the same traffic-identification contract as chat; a stable
	// synthetic session keeps the meter call valid without inventing activity.
	session := upstream.SessionID("usage-meter")
	resp, err := client.Do(ctx, http.MethodGet, client.UsageURL(), nil, session, cfg.APIKey)
	if err != nil {
		return snap, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return snap, fmt.Errorf("网关返回 %w", upstream.ReadError(resp))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return snap, err
	}
	var payload struct {
		Usage quotaSnapshot `json:"usage"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return snap, fmt.Errorf("解析 /v1/usage: %w", err)
	}
	return payload.Usage, nil
}
