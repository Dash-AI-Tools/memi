// Package server builds Memi's HTTP server: routing, middleware, health
// checks, bearer-token authentication helpers and graceful shutdown.
package server

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/Dash-AI-Tools/memi/internal/config"
	"github.com/Dash-AI-Tools/memi/internal/core"
)

// Handlers are the adapters mounted by the server. Nil handlers are not
// mounted. Handlers receive requests with their original path (no prefix is
// stripped), so each adapter routes its own full paths.
type Handlers struct {
	MCP http.Handler // mounted at /mcp
	API http.Handler // mounted at /api/v1/
	Web http.Handler // mounted at / (catch-all)
}

// Server is the HTTP server.
type Server struct {
	cfg     config.Config
	svc     *core.Service
	log     *slog.Logger
	handler http.Handler
}

// New builds the server. The returned Server's Handler can be used directly
// with httptest; Serve/ListenAndServe run it with graceful shutdown.
func New(cfg config.Config, svc *core.Service, h Handlers) *Server {
	mux := http.NewServeMux()
	s := &Server{cfg: cfg, svc: svc, log: slog.Default()}
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("HEAD /healthz", s.healthz)
	if h.MCP != nil {
		mux.Handle("/mcp", h.MCP)
		mux.Handle("/mcp/", h.MCP)
	}
	if h.API != nil {
		mux.Handle("/api/v1/", h.API)
	}
	if h.Web != nil {
		mux.Handle("/", h.Web)
	}
	s.handler = s.recoverer(s.securityHeaders(s.logRequests(mux)))
	return s
}

// Handler returns the fully wrapped root handler.
func (s *Server) Handler() http.Handler { return s.handler }

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	w.Header().Set("Cache-Control", "no-store")
	if err := s.svc.Pool().Ping(ctx); err != nil {
		s.log.Error("health check: database unreachable", "err", err)
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

// ListenAndServe listens on the configured address and blocks until ctx is
// cancelled (then drains in-flight requests) or the server fails.
func (s *Server) ListenAndServe(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return err
	}
	return s.Serve(ctx, ln)
}

// Serve serves on ln until ctx is cancelled, then shuts down gracefully
// (up to 15 seconds for in-flight requests).
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// No WriteTimeout: MCP streams responses.
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	s.log.Info("listening", "addr", ln.Addr().String(), "base_url", s.cfg.BaseURL)

	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}
	s.log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		_ = srv.Close()
		return err
	}
	return nil
}
