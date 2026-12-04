package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/LightShi233/codego-proxy/internal/config"
	"github.com/LightShi233/codego-proxy/internal/egress"
	"github.com/LightShi233/codego-proxy/internal/httputil"
	"github.com/LightShi233/codego-proxy/internal/sessionpin"
	"github.com/LightShi233/codego-proxy/internal/upstream"
)

// Server routes OpenAI-compatible calls to the OpenCode Go gateway.
type Server struct {
	store   *config.Store
	maxBody int64
	logs    *LogRing
	quota   quotaCache
}

// New builds a server bound to a settings store. Upstream clients are rebuilt
// per request from the current settings, so secrets and egress changes apply
// immediately without a restart.
func New(store *config.Store) *Server {
	return &Server{store: store, maxBody: httputil.MaxJSONBodyBytes, logs: NewLogRing(256)}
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
	mux.HandleFunc("GET /dashboard", s.handleDashboard)
	mux.HandleFunc("GET /dashboard/{$}", s.handleDashboard)
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	mux.HandleFunc("POST /api/unlock", s.handleUnlock)
	mux.HandleFunc("POST /api/regenerate-key", s.handleRegenerateKey)
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/logs", s.handleLogs)
	mux.HandleFunc("GET /api/qoder/targets", s.handleQoderTargets)
	mux.HandleFunc("POST /api/qoder/apply", s.handleQoderApply)
	mux.HandleFunc("GET /api/dsh/targets", s.handleDshTargets)
	mux.HandleFunc("POST /api/dsh/apply", s.handleDshApply)
	return mux
}

func (s *Server) client() *upstream.Client {
	cfg := s.store.Get()
	transport := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     0,
	}
	if proxy, err := egress.Parse(cfg.Egress); err == nil {
		if t, err := proxy.Transport(transport); err == nil {
			transport = t
		}
	}
	return upstream.New(cfg.UpstreamBase, cfg.APIKey, &http.Client{Transport: transport})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	cfg := s.store.Get()
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"upstream": cfg.UpstreamBase,
		"hasKey":   cfg.APIKey != "",
	})
}

// authorize gates local access. With no proxy key configured the incoming
// bearer is treated as the upstream key; otherwise it must match the proxy key
// and the upstream key comes from settings.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) (upstreamKey string, ok bool) {
	cfg := s.store.Get()
	if s.store.NeedsUnlock() {
		httputil.WriteJSON(w, http.StatusServiceUnavailable, errorBody("config locked: open the dashboard and enter the PIN", "config_locked"))
		return "", false
	}
	incoming := httputil.BearerToken(r)
	if incoming == "" {
		incoming = strings.TrimSpace(r.Header.Get("X-API-Key"))
	}
	if cfg.ProxyKey == "" {
		return incoming, true
	}
	if incoming == cfg.ProxyKey {
		return cfg.APIKey, true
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
	body = normalizeToolContent(body)

	sessionKey, _ := sessionpin.Key(r.Header, upstream.DecodePromptCacheKey(body), messagesOf(body))
	session := upstream.SessionID(sessionKey)
	model := upstream.DecodeModelID(body)

	client := s.client()
	resp, err := client.Do(r.Context(), http.MethodPost, client.ChatCompletionsURL(), body, session, upstreamKey)
	if err != nil {
		s.logs.Add(LogEntry{Model: model, Status: 0, Error: err.Error()})
		httputil.WriteJSON(w, http.StatusBadGateway, errorBody(err.Error(), "upstream_error"))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		upErr := upstream.ReadError(resp)
		s.logs.Add(LogEntry{Model: model, Session: session, Status: resp.StatusCode, Error: upErr.Message})
		status := resp.StatusCode
		if status < 400 || status > 599 {
			status = http.StatusBadGateway
		}
		httputil.WriteJSON(w, status, errorBody(upErr.Message, "upstream_error"))
		return
	}

	entry := LogEntry{Model: model, Session: session, Status: resp.StatusCode, Stream: isSSE(resp.Header)}
	copyUpstreamHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)

	if entry.Stream {
		entry.Usage, entry.HasUsage = relayStream(w, resp.Body)
	} else {
		entry.Usage, entry.HasUsage = relayJSON(w, resp.Body)
	}
	s.logs.Add(entry)
}

// relayStream copies SSE frames to the client while scanning them for the
// final usage chunk, returning the reported token accounting. The usage chunk
// arrives last, so only a trailing window of the stream is retained.
func relayStream(w http.ResponseWriter, body io.Reader) (Usage, bool) {
	flusher, _ := w.(http.Flusher)
	var tail []byte
	const tailMax = 64 * 1024
	buf := make([]byte, 32*1024)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				break
			}
			if flusher != nil {
				flusher.Flush()
			}
			tail = append(tail, buf[:n]...)
			if len(tail) > tailMax {
				tail = tail[len(tail)-tailMax:]
			}
		}
		if err != nil {
			break
		}
	}
	return extractUsageFromSSE(tail)
}

// relayJSON buffers a non-streaming response body so usage can be parsed, then
// writes it through unchanged.
func relayJSON(w http.ResponseWriter, body io.Reader) (Usage, bool) {
	raw, err := io.ReadAll(io.LimitReader(body, 32<<20))
	if err != nil {
		return Usage{}, false
	}
	if _, werr := w.Write(raw); werr != nil {
		return Usage{}, false
	}
	var probe struct {
		Usage *upstreamUsage `json:"usage"`
	}
	if json.Unmarshal(raw, &probe) == nil && probe.Usage != nil {
		return toUsage(probe.Usage)
	}
	return Usage{}, false
}

// handleModels relays the gateway model directory. It is intentionally public
// (no local key required) so clients can discover models before they hold a
// key, matching the gateway's own public listing. The configured upstream key
// is used when present so a workspace-scoped listing still works.
func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	client := s.client()
	resp, err := client.Do(r.Context(), http.MethodGet, client.ModelsURL(), nil, "", cfg.APIKey)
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
	client := s.client()
	session := upstream.SessionID("usage-meter")
	resp, err := client.Do(r.Context(), http.MethodGet, client.UsageURL(), nil, session, upstreamKey)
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

func isSSE(h http.Header) bool {
	return strings.Contains(strings.ToLower(h.Get("Content-Type")), "text/event-stream")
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
