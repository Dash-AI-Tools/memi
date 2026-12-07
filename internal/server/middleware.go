package server

import (
	"net"
	"net/http"
	"net/netip"
	"runtime/debug"
	"strings"
	"time"
)

// statusWriter records the status code and bytes written. It forwards Flush
// and exposes the wrapped writer so streaming (MCP) keeps working.
type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int64
	wrote  bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wrote {
		w.status, w.wrote = code, true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.status, w.wrote = http.StatusOK, true
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		level := s.log.Info
		if r.URL.Path == "/healthz" {
			level = s.log.Debug
		}
		level("request",
			"method", r.Method, "path", LoggablePath(r.URL.Path), "status", sw.status,
			"bytes", sw.bytes, "duration_ms", time.Since(start).Milliseconds(),
			"client", ClientIP(r, s.cfg.TrustProxy))
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil || rec == http.ErrAbortHandler {
				if rec != nil {
					panic(rec)
				}
				return
			}
			s.log.Error("panic in handler", "panic", rec, "method", r.Method, "path", LoggablePath(r.URL.Path), "stack", string(debug.Stack()))
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}()
		next.ServeHTTP(w, r)
	})
}

// securityHeaders sets conservative defaults. A Content-Security-Policy is
// left to the web adapter, which knows its own inline-style needs.
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	hsts := s.cfg.SecureCookies()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if hsts {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// ClientIP returns the caller's address. When trustProxy is set it uses the
// last X-Forwarded-For entry: the one appended by the reverse proxy directly in
// front of Memi (e.g. Dokploy's Traefik). Earlier entries are supplied by the
// client and could be spoofed to dodge login throttling. Otherwise, or when
// that entry is not a well-formed IP, it returns the TCP peer.
func ClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if vals := r.Header.Values("X-Forwarded-For"); len(vals) > 0 {
			hops := strings.Split(vals[len(vals)-1], ",")
			if ip, err := netip.ParseAddr(strings.TrimSpace(hops[len(hops)-1])); err == nil {
				return ip.String()
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// LoggablePath hides secrets that travel in the URL path: an invite code is a
// bearer credential that lets whoever holds it join a collection.
func LoggablePath(p string) string {
	if strings.HasPrefix(p, "/invite/") {
		rest := strings.TrimPrefix(p, "/invite/")
		if _, tail, ok := strings.Cut(rest, "/"); ok {
			return "/invite/{code}/" + tail
		}
		return "/invite/{code}"
	}
	return p
}
