package server

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/LightShi233/codego-proxy/internal/config"
	"github.com/LightShi233/codego-proxy/internal/egress"
	"github.com/LightShi233/codego-proxy/internal/httputil"
	"github.com/LightShi233/codego-proxy/internal/sessionpin"
	"github.com/LightShi233/codego-proxy/internal/upstream"
)

// Server routes OpenAI-compatible calls to the OpenCode Go gateway.
type Server struct {
	cfg     config.Config
	client  *upstream.Client
	maxBody int64
}

// New builds a server. The upstream HTTP client honours the configured egress.
func New(cfg config.Config) (*Server, error) {
	base := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
	}
	proxy, err := egress.Parse(cfg.Egress)
	if err != nil {
		return nil, err
	}
	transport, err := proxy.Transport(base)
	if err != nil {
		return nil, err
	}
	return &Server{
		cfg:     cfg,
		client:  upstream.New(cfg.UpstreamBase, cfg.APIKey, &http.Client{Transport: transport}),
		maxBody: httputil.MaxJSONBodyBytes,
	}, nil
}

// Handler returns the root mux.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /v1/models", s.handleModels)
	mux.HandleFunc("GET /models", s.handleModels)
	mux.HandleFunc("POST /v1/chat/completions", s.handleChat)
	mux.HandleFunc("POST /chat/completions", s.handleChat)
	mux.HandleFunc("GET /v1/usage", s.handleUsage)
	mux.HandleFunc("GET /usage", s.handleUsage)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

// authorize gates local access. When no proxy key is configured, the incoming
// bearer is treated as the upstream key and passed through; when one is
// configured, the bearer must match it and the upstream key comes from
// OPENCODE_API_KEY.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) (upstreamKey string, ok bool) {
	incoming := httputil.BearerToken(r)
	if incoming == "" {
		incoming = strings.TrimSpace(r.Header.Get("X-API-Key"))
	}
	if s.cfg.ProxyKey == "" {
		return incoming, true
	}
	if incoming == s.cfg.ProxyKey {
		return s.cfg.APIKey, true
	}
	httputil.WriteJSON(w, http.StatusUnauthorized, errorBody("missing or invalid proxy API key", "authentication_error"))
	return "", false
}

// handleChat forwards a chat completion verbatim and relays the response,
// streaming SSE frames without re-encoding.
func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	upstreamKey, ok := s.authorize(w, r)
	if !ok {
		return
	}
	body, err := httputil.ReadAllLimited(r, s.maxBody)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, httputil.ErrBodyTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		httputil.WriteJSON(w, status, errorBody(err.Error(), "invalid_request_error"))
		return
	}

	sessionKey, _ := sessionpin.Key(r.Header, upstream.DecodePromptCacheKey(body), messagesOf(body))
	session := upstream.SessionID(sessionKey)

	ctx := r.Context()
	resp, err := s.client.Do(ctx, http.MethodPost, s.client.ChatCompletionsURL(), body, session, upstreamKey)
	if err != nil {
		httputil.WriteJSON(w, http.StatusBadGateway, errorBody(err.Error(), "upstream_error"))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		upErr := upstream.ReadError(resp)
		status := resp.StatusCode
		if status < 400 || status > 599 {
			status = http.StatusBadGateway
		}
		httputil.WriteJSON(w, status, errorBody(upErr.Message, "upstream_error"))
		return
	}

	copyUpstreamHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	relay(w, resp.Body)
}

// handleModels relays the gateway model directory.
func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	upstreamKey, ok := s.authorize(w, r)
	if !ok {
		return
	}
	resp, err := s.client.Do(r.Context(), http.MethodGet, s.client.ModelsURL(), nil, "", upstreamKey)
	if err != nil {
		httputil.WriteJSON(w, http.StatusBadGateway, errorBody(err.Error(), "upstream_error"))
		return
	}
	defer resp.Body.Close()
	copyUpstreamHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// handleUsage relays the gateway usage meter.
func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	upstreamKey, ok := s.authorize(w, r)
	if !ok {
		return
	}
	resp, err := s.client.Do(r.Context(), http.MethodGet, s.client.UsageURL(), nil, "", upstreamKey)
	if err != nil {
		httputil.WriteJSON(w, http.StatusBadGateway, errorBody(err.Error(), "upstream_error"))
		return
	}
	defer resp.Body.Close()
	copyUpstreamHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// copyUpstreamHeaders carries content type and caching hints, dropping hop-by-
// hop headers the local server owns.
func copyUpstreamHeaders(dst, src http.Header) {
	for _, key := range []string{"Content-Type", "Cache-Control", "ETag", "Last-Modified"} {
		if value := src.Get(key); value != "" {
			dst.Set(key, value)
		}
	}
	if dst.Get("Content-Type") == "" {
		dst.Set("Content-Type", "application/json; charset=utf-8")
	}
}

// relay copies the upstream body to the client, flushing after each chunk so
// SSE deltas reach the host promptly.
func relay(w http.ResponseWriter, body io.Reader) {
	flusher, _ := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}
