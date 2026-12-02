// Package upstream talks to the OpenCode Go inference gateway.
//
// The gateway is OpenAI-Chat-Completions compatible. Two headers carry the
// traffic-identification contract: a stable x-opencode-session per
// conversation and a client User-Agent that is not a generic SDK name.
package upstream

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultBaseURL is the OpenCode Go gateway root. Chat completions append
// /openai/v1/chat/completions, model discovery /v1/models, usage /v1/usage.
const DefaultBaseURL = "https://opencode.ai/inference/go"

// UserAgent is what the gateway sees. OpenCode Go rejects generic SDK or
// HTTP-library user agents, so it names this proxy explicitly.
const UserAgent = "qoder-shim-opencode-go/0.1.0"

// Client is a thin OpenAI-compatible client bound to one API key and base URL.
type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

// New returns a client with a sane default timeout. Streaming responses are
// long-lived, so the transport timeout is left to per-request contexts.
func New(baseURL, apiKey string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			MaxIdleConns:        100,
			MaxIdleConnsPerHost: 20,
			IdleConnTimeout:     90 * time.Second,
		}}
	}
	return &Client{BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"), APIKey: apiKey, HTTP: httpClient}
}

// SessionID derives a stable, gateway-shaped session id. When the caller has a
// non-empty session key we hash it so arbitrary host ids still yield a stable
// value; otherwise a fresh id is generated.
func SessionID(sessionKey string) string {
	sessionKey = strings.TrimSpace(sessionKey)
	if sessionKey == "" {
		return "ses_" + randomHex(16)
	}
	return "ses_" + hashHex(sessionKey)
}

// ChatRequest is the subset of an OpenAI chat body the proxy needs to rewrite.
// Everything else is forwarded verbatim, including multimodal content parts.
type ChatRequest struct {
	Model    string `json:"model"`
	Stream   bool   `json:"stream"`
	Messages []any  `json:"messages"`
}

// Endpoint joins the base URL and an OpenAI path, collapsing duplicate slashes.
func (c *Client) Endpoint(path string) string {
	base := strings.TrimRight(c.BaseURL, "/")
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return base + path
}

// ChatCompletionsURL is the OpenAI-compatible chat endpoint for the gateway.
func (c *Client) ChatCompletionsURL() string {
	return c.Endpoint("/openai/v1/chat/completions")
}

// ModelsURL is the gateway's model directory.
func (c *Client) ModelsURL() string { return c.Endpoint("/v1/models") }

// UsageURL is the gateway's quota meter.
func (c *Client) UsageURL() string { return c.Endpoint("/v1/usage") }

// Headers builds the upstream request headers. session is required for chat;
// listing and usage calls pass an empty session. key overrides the client's
// configured key for this request (used to pass through the host's own key).
// The Authorization header is omitted when no key applies: the gateway treats
// a bare "Bearer " as an invalid credential and rejects otherwise-public
// endpoints.
func (c *Client) Headers(session, key string) http.Header {
	h := http.Header{}
	effective := strings.TrimSpace(key)
	if effective == "" {
		effective = strings.TrimSpace(c.APIKey)
	}
	if effective != "" {
		h.Set("Authorization", "Bearer "+effective)
	}
	h.Set("User-Agent", UserAgent)
	if s := strings.TrimSpace(session); s != "" {
		h.Set("x-opencode-session", s)
	}
	return h
}

// Do sends a request and returns the raw response. The caller owns closing the
// body. Body may be nil for GET. key overrides the configured upstream key.
func (c *Client) Do(ctx context.Context, method, url string, body []byte, session, key string) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return nil, err
	}
	req.Header = c.Headers(session, key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.HTTP.Do(req)
}

// UpstreamError is a non-2xx gateway response with a bounded body preview.
type UpstreamError struct {
	Status  int
	Message string
}

func (e *UpstreamError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("upstream returned HTTP %d", e.Status)
	}
	return fmt.Sprintf("upstream returned HTTP %d: %s", e.Status, e.Message)
}

// ReadError consumes a bounded slice of a non-2xx body for diagnostics.
func ReadError(resp *http.Response) *UpstreamError {
	const cap = 4 << 10
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, cap))
	return &UpstreamError{Status: resp.StatusCode, Message: strings.TrimSpace(string(raw))}
}

// Retryable reports whether a status is worth retrying once.
func Retryable(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// ErrNoAPIKey is returned when the proxy has no upstream credential.
var ErrNoAPIKey = errors.New("no OpenCode Go API key configured")

// DecodeModelID extracts the model id from a chat body without a full decode.
func DecodeModelID(body []byte) string {
	var probe struct {
		Model string `json:"model"`
	}
	if err := json.Unmarshal(body, &probe); err != nil {
		return ""
	}
	return strings.TrimSpace(probe.Model)
}

// DecodePromptCacheKey extracts prompt_cache_key, a stable conversation hint
// some clients send, for session derivation.
func DecodePromptCacheKey(body []byte) string {
	var probe struct {
		PromptCacheKey string `json:"prompt_cache_key"`
	}
	if err := json.Unmarshal(body, &probe); err != nil {
		return ""
	}
	return strings.TrimSpace(probe.PromptCacheKey)
}

func randomHex(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func hashHex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
