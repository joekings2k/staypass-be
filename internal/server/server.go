package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/joekings2k/staypass-be/internal/auth"
	"github.com/joekings2k/staypass-be/internal/estate"
	"github.com/joekings2k/staypass-be/internal/members"
	"github.com/joekings2k/staypass-be/internal/membership"
	"github.com/joekings2k/staypass-be/internal/onboarding"
	"github.com/joekings2k/staypass-be/internal/platform/config"
	"github.com/joekings2k/staypass-be/internal/platform/logger"
	"github.com/joekings2k/staypass-be/internal/platform/token"
)

type Handlers struct {
	Onboarding *onboarding.Handler
	Auth       *auth.Handler
	Estate     *estate.Handler
	Members    *members.Handler
}

type Deps struct {
	Maker       token.Maker
	Memberships EstateAccessReader
	Estates     EstateReader
}

type Server struct {
	cfg      *config.Config
	handlers Handlers
	health   http.HandlerFunc
	deps     Deps
}

func New(cfg *config.Config, handlers Handlers, health http.HandlerFunc, deps Deps) *Server {
	return &Server{
		cfg:      cfg,
		handlers: handlers,
		health:   health,
		deps:     deps,
	}
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(requestLogger)
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   s.cfg.CorsAllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type"},
		ExposedHeaders:   []string{"Retry-After"},
		AllowCredentials: true,
		MaxAge:           300,
	}))
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/health", s.health)

	r.Route("/api/v1", func(r chi.Router) {
		s.handlers.Onboarding.RegisterRoutes(r)
		r.Route("/auth", s.handlers.Auth.RegisterRoutes) // must match auth.CookiePath

		r.Group(func(r chi.Router) {
			r.Use(RequireAuth(s.deps.Maker))
			r.Get("/me", s.handlers.Auth.Me)
			r.Route("/estates/{estate_id}", func(r chi.Router) {
				r.Use(RequireEstate(s.deps.Memberships, s.deps.Estates))
				s.handlers.Estate.RegisterRoutes(r)

				r.Group(func(r chi.Router) {
					r.Use(RequireRole(membership.MembershipRoleEstateAdmin))
					r.Route("/members", s.handlers.Members.RegisterRoutes)
				})
			})
		})
	})

	return r
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log := slog.Default().With(
			"request_id", middleware.GetReqID(r.Context()),
			"method", r.Method,
			"path", r.URL.Path,
		)

		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()
		log.Info("request started")

		next.ServeHTTP(ww, r.WithContext(logger.WithLogger(r.Context(), log)))

		log.Info("request completed",
			"status", ww.Status(),
			"bytes", ww.BytesWritten(),
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}
