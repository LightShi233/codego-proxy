package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/LightShi233/codego-proxy/internal/config"
	"github.com/LightShi233/codego-proxy/internal/server"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg := config.Load()
	if cfg.APIKey == "" {
		logger.Warn("OPENCODE_API_KEY is empty; upstream requests will be rejected with 401")
	}

	srv, err := server.New(cfg)
	if err != nil {
		logger.Error("failed to build server", "error", err)
		os.Exit(1)
	}

	httpServer := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 30 * time.Second,
		// Streaming responses are long-lived; per-request contexts bound them.
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}
	logger.Info("qoder-go-proxy starting",
		"addr", "http://"+cfg.Addr()+"/v1",
		"upstream", cfg.UpstreamBase,
		"egress", cfg.Egress,
		"requireKey", cfg.ProxyKey != "",
	)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
