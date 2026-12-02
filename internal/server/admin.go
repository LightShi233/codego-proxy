package server

import (
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/LightShi233/codego-proxy/internal/config"
	"github.com/LightShi233/codego-proxy/internal/httputil"
)

//go:embed dist/index.html
var dashboardHTML string

func (s *Server) handleDashboard(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, dashboardHTML)
}

// settingsView is the settings payload with the API key masked for display.
type settingsView struct {
	config.Settings
	APIKeySet bool `json:"apiKeySet"`
}

func maskSettings(s config.Settings) settingsView {
	view := settingsView{Settings: s}
	view.APIKey = ""
	view.APIKeySet = s.APIKey != ""
	return view
}

func (s *Server) handleGetSettings(w http.ResponseWriter, _ *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, maskSettings(s.store.Get()))
}

// settingsUpdate accepts the editable fields. An empty apiKey leaves the
// stored key unchanged; apiKeySet=false with apiKey="" clears it.
type settingsUpdate struct {
	Host            *string `json:"host"`
	Port            *int    `json:"port"`
	UpstreamBase    *string `json:"upstreamBase"`
	APIKey          *string `json:"apiKey"`
	ClearAPIKey     bool    `json:"clearApiKey"`
	ProxyKey        *string `json:"proxyKey"`
	Egress          *string `json:"egress"`
	UpstreamTimeout *string `json:"upstreamTimeout"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var upd settingsUpdate
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&upd); err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, errorBody("invalid JSON body", "invalid_request_error"))
		return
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
	if upd.ProxyKey != nil {
		next.ProxyKey = *upd.ProxyKey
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
		httputil.WriteJSON(w, http.StatusInternalServerError, errorBody(err.Error(), "internal_error"))
		return
	}
	httputil.WriteJSON(w, http.StatusOK, maskSettings(s.store.Get()))
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	cfg := s.store.Get()
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"upstream":  cfg.UpstreamBase,
		"host":      cfg.Host,
		"port":      cfg.Port,
		"hasKey":    cfg.APIKey != "",
		"egress":    cfg.Egress,
		"timeout":   cfg.UpstreamTimeout,
		"logs":      s.logs.Recent(),
		"checkedAt": time.Now().UnixMilli(),
	})
}

func (s *Server) handleLogs(w http.ResponseWriter, _ *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"logs": s.logs.Recent()})
}
