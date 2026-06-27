package httpapi

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/hlop3z/lumic/config"
)

// Router builds the chi router with a lean, throughput-friendly middleware
// chain and all routes wired to the Server handlers.
func Router(s *Server, cfg *config.Config) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RealIP)
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)

	// Bound in-flight work: shed load with 503 instead of unbounded queueing.
	if cfg.Server.MaxInflight > 0 {
		r.Use(middleware.ThrottleBacklog(cfg.Server.MaxInflight, cfg.Server.MaxInflight*2, 5*time.Second))
	}

	// Per-request timeout → propagated as the context deadline into Complete.
	if cfg.Server.RequestTimeoutMS > 0 {
		r.Use(middleware.Timeout(time.Duration(cfg.Server.RequestTimeoutMS) * time.Millisecond))
	}

	// Cap request body size cheaply.
	if cfg.Server.MaxBodyBytes > 0 {
		maxBytes := int64(cfg.Server.MaxBodyBytes)
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				req.Body = http.MaxBytesReader(w, req.Body, maxBytes)
				next.ServeHTTP(w, req)
			})
		})
	}

	// Health checks (no upstream calls, no body).
	r.Get("/healthz", s.handleHealth)
	r.Get("/readyz", s.handleHealth)

	r.Route("/v1", func(r chi.Router) {
		r.With(requireJSONContentType).Post("/chat", s.handleChat)
		r.With(requireJSONContentType).Post("/ask", s.handleAsk)
		r.Get("/models", s.handleModels)
		r.Get("/providers", s.handleProviders)
	})

	return r
}

// requireJSONContentType rejects non-JSON POST bodies before reading them.
func requireJSONContentType(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ct := r.Header.Get("Content-Type")
		if ct != "" && !hasJSONContentType(ct) {
			writeJSON(w, http.StatusUnsupportedMediaType, errorDTO{Error: errorBody{
				Message: "Content-Type must be application/json",
				Status:  http.StatusUnsupportedMediaType,
			}})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func hasJSONContentType(ct string) bool {
	// Accept "application/json" optionally with parameters (charset).
	for i := 0; i < len(ct); i++ {
		if ct[i] == ';' {
			ct = ct[:i]
			break
		}
	}
	return trimSpace(ct) == "application/json"
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return s[start:end]
}
