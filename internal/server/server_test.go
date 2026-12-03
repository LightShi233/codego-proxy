package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LightShi233/codego-proxy/internal/config"
)

const testProxyKey = "qgp_test_key"

func newTestServer(t *testing.T, upstreamURL string) *Server {
	t.Helper()
	st, err := config.LoadStore(filepath.Join(t.TempDir(), "qgp-config.json"))
	if err != nil {
		t.Fatalf("LoadStore: %v", err)
	}
	// A PIN is required before any secret can be stored; SetPIN also mints a
	// random local key, which we then pin to a known value for the tests.
	if err := st.SetPIN("1234"); err != nil {
		t.Fatalf("SetPIN: %v", err)
	}
	_ = st.Update(config.Settings{
		Host:            "127.0.0.1",
		Port:            0,
		UpstreamBase:    upstreamURL,
		APIKey:          "oc_sk_test",
		ProxyKey:        testProxyKey,
		UpstreamTimeout: "30s",
	})
	return New(st)
}

func authReq(method, target string, body string) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+testProxyKey)
	return req
}

func TestChatForwardsSessionAndRelaysSSE(t *testing.T) {
	var gotSession, gotUA, gotAuth, gotBody string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/openai/v1/chat/completions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		gotSession = r.Header.Get("x-opencode-session")
		gotUA = r.Header.Get("User-Agent")
		gotAuth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"delta\":\"hi\"}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer up.Close()

	srv := newTestServer(t, up.URL)
	body := `{"model":"hy3","stream":true,"messages":[{"role":"user","content":"hello"}]}`
	req := authReq(http.MethodPost, "/v1/chat/completions", body)
	req.Header.Set("Session-Id", "conversation-42")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if gotSession == "" || !strings.HasPrefix(gotSession, "ses_") {
		t.Fatalf("x-opencode-session = %q", gotSession)
	}
	if strings.Contains(gotSession, "conversation-42") {
		t.Fatalf("session leaked plaintext key: %q", gotSession)
	}
	if gotUA != "qoder-shim-opencode-go/0.3.0" {
		t.Fatalf("user-agent = %q", gotUA)
	}
	if gotAuth != "Bearer oc_sk_test" {
		t.Fatalf("authorization = %q", gotAuth)
	}
	if gotBody != body {
		t.Fatalf("body altered:\n got %s\nwant %s", gotBody, body)
	}
	if !strings.Contains(rec.Body.String(), "data: [DONE]") {
		t.Fatalf("SSE not relayed: %s", rec.Body.String())
	}
}

func TestChatSessionIsStableAcrossTurns(t *testing.T) {
	sessions := make([]string, 0, 2)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sessions = append(sessions, r.Header.Get("x-opencode-session"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"x"}`)
	}))
	defer up.Close()

	srv := newTestServer(t, up.URL)
	for _, msg := range []string{"first", "second"} {
		body := `{"model":"hy3","messages":[{"role":"user","content":"` + msg + `"}]}`
		req := authReq(http.MethodPost, "/v1/chat/completions", body)
		req.Header.Set("Session-Id", "same-conversation")
		srv.Handler().ServeHTTP(httptest.NewRecorder(), req)
	}
	if len(sessions) != 2 || sessions[0] != sessions[1] || sessions[0] == "" {
		t.Fatalf("sessions not stable: %v", sessions)
	}
}

func TestUpstreamErrorStatusIsPreserved(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"error":{"message":"quota exhausted"}}`)
	}))
	defer up.Close()

	srv := newTestServer(t, up.URL)
	req := authReq(http.MethodPost, "/v1/chat/completions", `{"model":"hy3","messages":[]}`)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "quota exhausted") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestProxyKeyIsEnforced(t *testing.T) {
	st, err := config.LoadStore(filepath.Join(t.TempDir(), "qgp-config.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetPIN("1234")
	_ = st.Update(config.Settings{Host: "127.0.0.1", Port: 0, UpstreamBase: "http://127.0.0.1:1", APIKey: "k", ProxyKey: "secret"})
	srv := New(st)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{}`))
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestSettingsRoundTripMasksKey(t *testing.T) {
	st, err := config.LoadStore(filepath.Join(t.TempDir(), "qgp-config.json"))
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetPIN("1234")
	_ = st.Update(config.Settings{Host: "127.0.0.1", Port: 8000, UpstreamBase: "https://x", APIKey: "oc_sk_secret"})
	srv := New(st)

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/settings", nil))
	if strings.Contains(rec.Body.String(), "oc_sk_secret") {
		t.Fatalf("settings leaked key: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"apiKeySet":true`) {
		t.Fatalf("apiKeySet missing: %s", rec.Body.String())
	}

	// PUT with an empty apiKey must not clear the stored key.
	rec = httptest.NewRecorder()
	put := httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(`{"port":8001}`))
	srv.Handler().ServeHTTP(rec, put)
	if st.Get().APIKey != "oc_sk_secret" {
		t.Fatalf("empty patch cleared key: %q", st.Get().APIKey)
	}
	if st.Get().Port != 8001 {
		t.Fatalf("port not updated: %d", st.Get().Port)
	}
}

func TestLockedStoreServes503UntilUnlocked(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "qgp-config.json")
	st, err := config.LoadStore(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetPIN("1234")
	_ = st.Update(config.Settings{Host: "127.0.0.1", Port: 0, UpstreamBase: "http://127.0.0.1:1", APIKey: "oc_sk_secret"})

	// Reload: secrets are on disk but locked until a PIN is supplied.
	locked, err := config.LoadStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if !locked.NeedsUnlock() {
		t.Fatal("expected locked store after reload")
	}
	srv := New(locked)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{}`)))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("locked status = %d", rec.Code)
	}

	// Wrong PIN is rejected, correct PIN unlocks.
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/unlock", strings.NewReader(`{"pin":"0000"}`)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong pin status = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/unlock", strings.NewReader(`{"pin":"1234"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("unlock status = %d body=%s", rec.Code, rec.Body.String())
	}
	if locked.NeedsUnlock() {
		t.Fatal("store still locked after correct PIN")
	}
	if locked.Get().APIKey != "oc_sk_secret" {
		t.Fatalf("key not recovered: %q", locked.Get().APIKey)
	}
}

func TestConfigFileHoldsNoPlaintextKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "qgp-config.json")
	st, err := config.LoadStore(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetPIN("4821")
	_ = st.Update(config.Settings{Host: "127.0.0.1", Port: 32130, UpstreamBase: "https://x", APIKey: "oc_sk_top_secret"})

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "oc_sk_top_secret") {
		t.Fatalf("plaintext key found on disk: %s", raw)
	}
	if !strings.Contains(string(raw), "apiKeyEnc") {
		t.Fatalf("encrypted field missing: %s", raw)
	}
}

func TestStatusIncludesGatewayUsage(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/usage" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer oc_sk_test" {
			t.Errorf("auth = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"usage":{
			"rolling":{"status":"ok","percent":42,"resetsAt":"2026-12-03T17:32:56.000Z"},
			"weekly":{"status":"warn","percent":71,"resetsAt":"2026-12-07T00:00:00.000Z"},
			"monthly":{"status":"ok","percent":3,"resetsAt":"2027-01-03T11:38:16.000Z"}
		}}`)
	}))
	defer up.Close()

	s := newTestServer(t, up.URL)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Usage      quotaSnapshot `json:"usage"`
		UsageError string        `json:"usageError"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.UsageError != "" {
		t.Fatalf("usageError = %q", payload.UsageError)
	}
	if payload.Usage.Rolling == nil || payload.Usage.Rolling.Percent != 42 {
		t.Fatalf("rolling = %+v", payload.Usage.Rolling)
	}
	if payload.Usage.Weekly == nil || payload.Usage.Weekly.Status != "warn" {
		t.Fatalf("weekly = %+v", payload.Usage.Weekly)
	}
	if payload.Usage.Monthly == nil || payload.Usage.Monthly.ResetsAt != "2027-01-03T11:38:16.000Z" {
		t.Fatalf("monthly = %+v", payload.Usage.Monthly)
	}
}
