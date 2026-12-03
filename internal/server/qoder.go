package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/LightShi233/codego-proxy/internal/config"
	"github.com/LightShi233/codego-proxy/internal/httputil"
	"github.com/LightShi233/codego-proxy/internal/qoder"
	"github.com/LightShi233/codego-proxy/internal/upstream"
)

// localBaseURL is the URL a desktop client on this machine should use. A
// wildcard bind is advertised as loopback, which always works locally.
func localBaseURL(cfg config.Settings) string {
	host := strings.TrimSpace(cfg.Host)
	switch host {
	case "", "0.0.0.0", "::", "::0", "[::]":
		host = "127.0.0.1"
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return fmt.Sprintf("http://%s:%d/v1", host, cfg.Port)
}

// handleQoderTargets lists detected Qoder installations for the dashboard.
func (s *Server) handleQoderTargets(w http.ResponseWriter, _ *http.Request) {
	cfg := s.store.Get()
	view := s.store.View()
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"baseUrl":     localBaseURL(cfg),
		"locked":      view.Locked,
		"proxyKeySet": view.ProxyKeySet,
		"targets":     qoder.Discover(cfg.Port),
	})
}

type qoderApplyRequest struct {
	Dir          string   `json:"dir"`
	DisplayName  string   `json:"displayName"`
	DefaultModel string   `json:"defaultModel"`
	Models       []string `json:"models"`
}

// gatewayCatalog is the subset of the gateway model payload needed to fill
// Qoder's capability fields.
type gatewayCatalog struct {
	Data []struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Type       string `json:"type"`
		Modalities struct {
			Input []string `json:"input"`
		} `json:"modalities"`
		Capabilities struct {
			Reasoning struct {
				Supported bool     `json:"supported"`
				Effort    []string `json:"effort"`
			} `json:"reasoning"`
		} `json:"capabilities"`
		Limit struct {
			Context int `json:"context"`
			Output  int `json:"output"`
		} `json:"limit"`
	} `json:"data"`
}

// handleQoderApply writes this shim into Qoder's settings as a custom provider.
func (s *Server) handleQoderApply(w http.ResponseWriter, r *http.Request) {
	var req qoderApplyRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 256<<10)).Decode(&req); err != nil {
		httputil.WriteJSON(w, http.StatusBadRequest, errorBody("invalid JSON body", "invalid_request_error"))
		return
	}
	if s.store.NeedsUnlock() {
		httputil.WriteJSON(w, http.StatusServiceUnavailable, errorBody("config locked: unlock with the PIN first", "config_locked"))
		return
	}
	cfg := s.store.Get()
	if strings.TrimSpace(cfg.ProxyKey) == "" {
		httputil.WriteJSON(w, http.StatusBadRequest, errorBody("set a PIN first so a local access key exists", "invalid_request_error"))
		return
	}
	if len(req.Models) == 0 || len(req.Models) > 200 {
		httputil.WriteJSON(w, http.StatusBadRequest, errorBody("select between 1 and 200 models", "invalid_request_error"))
		return
	}

	target, ok := findTarget(cfg.Port, req.Dir)
	if !ok {
		httputil.WriteJSON(w, http.StatusBadRequest, errorBody("unknown Qoder settings directory", "invalid_request_error"))
		return
	}

	catalog, err := s.fetchCatalog(r)
	if err != nil {
		httputil.WriteJSON(w, http.StatusBadGateway, errorBody(err.Error(), "upstream_error"))
		return
	}
	specs := specsFor(catalog, req.Models)
	if len(specs) == 0 {
		httputil.WriteJSON(w, http.StatusBadRequest, errorBody("none of the selected models exist on the gateway", "invalid_request_error"))
		return
	}

	result, err := qoder.Apply(target.SettingsPath, localBaseURL(cfg), cfg.ProxyKey, req.DisplayName, req.DefaultModel, specs)
	if err != nil {
		httputil.WriteJSON(w, http.StatusInternalServerError, errorBody(err.Error(), "qoder_config_error"))
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"result": result,
		"hint":   "重启 Qoder 后模型列表才会刷新；若 Qoder 正在运行，建议先退出再写入，避免它用内存中的旧配置覆盖该文件。",
	})
}

func (s *Server) fetchCatalog(r *http.Request) (gatewayCatalog, error) {
	var catalog gatewayCatalog
	cfg := s.store.Get()
	client := s.client()
	resp, err := client.Do(r.Context(), http.MethodGet, client.ModelsURL(), nil, "", cfg.APIKey)
	if err != nil {
		return catalog, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return catalog, fmt.Errorf("gateway model directory: %w", upstream.ReadError(resp))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return catalog, err
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return catalog, fmt.Errorf("decode gateway model directory: %w", err)
	}
	return catalog, nil
}

func findTarget(port int, dir string) (qoder.Target, bool) {
	dir = filepath.Clean(strings.TrimSpace(dir))
	for _, t := range qoder.Discover(port) {
		if filepath.Clean(t.Dir) == dir {
			return t, true
		}
	}
	return qoder.Target{}, false
}

func specsFor(catalog gatewayCatalog, wanted []string) []qoder.ModelSpec {
	selected := map[string]bool{}
	for _, id := range wanted {
		selected[strings.TrimSpace(id)] = true
	}
	var specs []qoder.ModelSpec
	seen := map[string]bool{}
	for _, m := range catalog.Data {
		if !selected[m.ID] || seen[m.ID] {
			continue
		}
		// Qoder's custom providers are chat endpoints; embedding models would
		// produce entries that cannot answer a prompt.
		if m.Type != "" && m.Type != "chat" {
			continue
		}
		seen[m.ID] = true
		vision := false
		for _, modality := range m.Modalities.Input {
			if strings.HasPrefix(strings.ToLower(modality), "image") {
				vision = true
				break
			}
		}
		specs = append(specs, qoder.ModelSpec{
			ID:              m.ID,
			Name:            m.Name,
			ContextWindow:   m.Limit.Context,
			MaxOutputTokens: m.Limit.Output,
			Vision:          vision,
			Reasoning:       m.Capabilities.Reasoning.Supported,
			Efforts:         m.Capabilities.Reasoning.Effort,
		})
	}
	return specs
}
