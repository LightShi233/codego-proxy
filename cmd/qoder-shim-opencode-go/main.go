package main

import (
	"bufio"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/LightShi233/codego-proxy/internal/config"
	"github.com/LightShi233/codego-proxy/internal/server"
	"github.com/LightShi233/codego-proxy/internal/version"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	store, err := config.LoadStore(config.DefaultPath())
	if err != nil {
		fatal(logger, "failed to load settings", err)
	}
	cfg := store.Get()
	if cfg.APIKey == "" {
		logger.Warn("no OpenCode Go API key configured yet; open the dashboard to add one")
	}

	srv := server.New(store)
	httpServer := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 30 * time.Second,
		// Streaming responses are long-lived; per-request contexts bound them.
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}

	// Bind before announcing so a busy port is reported once, clearly.
	ln, err := net.Listen("tcp", cfg.Addr())
	if err != nil && cfg.Port == config.LegacyDefaultPort {
		// Old config still pins the legacy port (often taken by another proxy);
		// migrate to the current default and retry once.
		cfg.Port = config.DefaultPort
		if uerr := store.Update(cfg); uerr == nil {
			logger.Info("migrated legacy port to current default", "port", cfg.Port)
			ln, err = net.Listen("tcp", cfg.Addr())
		}
	}
	if err != nil {
		fatal(logger, fmt.Sprintf("cannot listen on %s (port busy?)", cfg.Addr()), err)
	}
	logger.Info("qoder-shim-opencode-go starting",
		"version", version.Version,
		"addr", "http://"+cfg.Addr(),
		"dashboard", "http://"+cfg.Addr()+"/dashboard",
		"upstream", cfg.UpstreamBase,
	)
	if err := httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fatal(logger, "server stopped", err)
	}
}

// fatal logs the reason and, when attached to a console, waits for Enter so a
// double-clicked window does not vanish before the error can be read.
func fatal(logger *slog.Logger, msg string, err error) {
	logger.Error(msg, "error", err)
	fmt.Fprintf(os.Stderr, "\n%s: %v\n按回车退出…\n", msg, err)
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(1)
}
