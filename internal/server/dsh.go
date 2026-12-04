package server

import (
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/LightShi233/codego-proxy/internal/dsh"
	"github.com/LightShi233/codego-proxy/internal/httputil"
)

// handleDshTargets lists the DeepSeek Harness home found on this machine.
func (s *Server) handleDshTargets(w http.ResponseWriter, _ *http.Request) {
	cfg := s.store.Get()
	view := s.store.View()
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"baseUrl":     localBaseURL(cfg),
		"locked":      view.Locked,
		"proxyKeySet": view.ProxyKeySet,
		"targets":     dsh.Discover(),
	})
}

type dshApplyRequest struct {
	Dir         string   `json:"dir"`
	DisplayName string   `json:"displayName"`
	Models      []string `json:"models"`
}

// handleDshApply merges this shim into dsh's home patch layer.
func (s *Server) handleDshApply(w http.ResponseWriter, r *http.Request) {
	var req dshApplyRequest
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

	target, ok := findDshTarget(req.Dir)
	if !ok {
		httputil.WriteJSON(w, http.StatusBadRequest, errorBody("unknown dsh home directory", "invalid_request_error"))
		return
	}

	catalog, err := s.fetchCatalog(r)
	if err != nil {
		httputil.WriteJSON(w, http.StatusBadGateway, errorBody(err.Error(), "upstream_error"))
		return
	}
	specs := dshSpecsFor(catalog, req.Models)
	if len(specs) == 0 {
		httputil.WriteJSON(w, http.StatusBadRequest, errorBody("none of the selected models exist on the gateway", "invalid_request_error"))
		return
	}

	result, err := dsh.Apply(target.PatchPath, localBaseURL(cfg), cfg.ProxyKey, req.DisplayName, specs)
	if err != nil {
		httputil.WriteJSON(w, http.StatusInternalServerError, errorBody(err.Error(), "dsh_config_error"))
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"result": result,
		"hint":   "dsh 的 cordis.patch.yml 是明文 YAML，本地 qgp_ 密钥会以 Authorization 头明文写入；上游 OpenCode Key 仍只以密文保存在本 shim。重启 dsh 后新 provider 才会出现。",
	})
}

func findDshTarget(dir string) (dsh.Target, bool) {
	dir = filepath.Clean(strings.TrimSpace(dir))
	for _, t := range dsh.Discover() {
		if filepath.Clean(t.Home) == dir {
			return t, true
		}
	}
	return dsh.Target{}, false
}

func dshSpecsFor(catalog gatewayCatalog, wanted []string) []dsh.ModelSpec {
	selected := map[string]bool{}
	for _, id := range wanted {
		selected[strings.TrimSpace(id)] = true
	}
	var specs []dsh.ModelSpec
	seen := map[string]bool{}
	for _, m := range catalog.Data {
		if !selected[m.ID] || seen[m.ID] {
			continue
		}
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
		specs = append(specs, dsh.ModelSpec{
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
