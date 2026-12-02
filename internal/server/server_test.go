package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LightShi233/codego-proxy/internal/config"
)

func newTestServer(t *testing.T, upstreamURL string) *Server {
	t.Helper()
	srv, err := New(config.Config{
		UpstreamBase: upstreamURL,
		APIKey:       "oc_sk_test",
		ProxyKey:     "",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return srv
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
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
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
	if gotUA != "qoder-go-proxy/0.1.0" {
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
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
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
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"hy3","messages":[]}`))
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
	srv, err := New(config.Config{UpstreamBase: "http://127.0.0.1:1", APIKey: "k", ProxyKey: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{}`))
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
}
