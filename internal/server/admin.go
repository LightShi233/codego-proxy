package server

import (
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/LightShi233/codego-proxy/internal/httputil"
)

//go:embed dist/index.html
var dashboardHTML string

func (s *Server) handleDashboard(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, dashboardHTML)
}

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, s.store.View())
}

// handleRegenerateKey rotates the local access key and returns the new value.
func (s *Server) handleRegenerateKey(w http.ResponseWriter, _ *http.Request) {
	if s.store.NeedsUnlock() {
		httputil.WriteJSON(w, http.StatusServiceUnavailable, errorBody("config locked: unlock first", "config_locked"))
		return
	}
	if _, err := s.store.RegenerateProxyKey(); err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, errorBody(err.Error(), "invalid_request_error"))
		return
	}
	httputil.WriteJSON(w, http.StatusOK, s.store.View())
}

// settingsUpdate accepts the editable fields. An empty apiKey leaves the
// stored key unchanged; clearApiKey removes it. pin/pin2 set or change the
// encryption PIN, which must be present before any secret can be stored.
type settingsUpdate struct {
	Host            *string `json:"host"`
	Port            *int    `json:"port"`
	UpstreamBase    *string `json:"upstreamBase"`
	APIKey          *string `json:"apiKey"`
	ClearAPIKey     bool    `json:"clearApiKey"`
	ProxyKey        *string `json:"proxyKey"`
	Egress          *string `json:"egress"`
	UpstreamTimeout *string `json:"upstreamTimeout"`
	PIN             *string `json:"pin"`
	PIN2            *string `json:"pin2"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var upd settingsUpdate
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&upd); err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, errorBody("invalid JSON body", "invalid_request_error"))
		return
	}

	// Set or change the PIN first so subsequent secrets seal under the right key.
	if upd.PIN != nil && strings.TrimSpace(*upd.PIN) != "" {
		pin := strings.TrimSpace(*upd.PIN)
		if upd.PIN2 != nil && strings.TrimSpace(*upd.PIN2) != pin {
			httputil.WriteJSON(w, http.StatusBadRequest, errorBody("两次输入的 PIN 不一致", "invalid_request_error"))
			return
		}
		if err := s.store.SetPIN(pin); err != nil {
			httputil.WriteJSON(w, http.StatusBadRequest, errorBody(err.Error(), "invalid_request_error"))
			return
		}
	}

	next := s.store.Get()
	if upd.Host != nil {
		next.Host = *upd.Host
	}
	if upd.Port != nil {
		next.Port = *upd.Port
	}
	if upd.UpstreamBase != nil {
		next.UpstreamBase = *upd.UpstreamBase
	}
	if upd.ProxyKey != nil && strings.TrimSpace(*upd.ProxyKey) != "" {
		next.ProxyKey = strings.TrimSpace(*upd.ProxyKey)
	}
	if upd.Egress != nil {
		next.Egress = *upd.Egress
	}
	if upd.UpstreamTimeout != nil {
		next.UpstreamTimeout = *upd.UpstreamTimeout
	}
	if upd.ClearAPIKey {
		next.APIKey = ""
	} else if upd.APIKey != nil && strings.TrimSpace(*upd.APIKey) != "" {
		next.APIKey = *upd.APIKey
	}
	if err := s.store.Update(next); err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, errorBody(err.Error(), "invalid_request_error"))
		return
	}
	httputil.WriteJSON(w, http.StatusOK, s.store.View())
}

// unlockRequest supplies the PIN to recover secrets held only on disk.
type unlockRequest struct {
	PIN string `json:"pin"`
}

func (s *Server) handleUnlock(w http.ResponseWriter, r *http.Request) {
	var req unlockRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&req); err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, errorBody("invalid JSON body", "invalid_request_error"))
		return
	}
	if err := s.store.Unlock(strings.TrimSpace(req.PIN)); err != nil {
		httputil.WriteJSON(w, http.StatusUnauthorized, errorBody("PIN 错误", "authentication_error"))
		return
	}
	httputil.WriteJSON(w, http.StatusOK, s.store.View())
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	view := s.store.View()
	usage, usageErr := s.usageSnapshot(r.Context())
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"upstream":   view.UpstreamBase,
		"host":       view.Host,
		"port":       view.Port,
		"hasKey":     view.APIKeySet,
		"locked":     view.Locked,
		"egress":     view.Egress,
		"timeout":    view.UpstreamTimeout,
		"logs":       s.logs.Recent(),
		"totals":     s.logs.Totals(),
		"usage":      usage,
		"usageError": usageErr,
		"checkedAt":  time.Now().UnixMilli(),
	})
}

func (s *Server) handleLogs(w http.ResponseWriter, _ *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"logs": s.logs.Recent()})
}
