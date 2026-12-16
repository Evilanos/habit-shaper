// Package httpapi is the HTTP transport: it decodes requests, calls a service,
// and encodes the result. It holds no business rules.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/habitshaper/api/internal/service"
)

type Services struct {
	Auth      *service.AuthService
	Habits    *service.HabitService
	Logs      *service.LogService
	Goals     *service.GoalService
	Insights  *service.InsightService
	Reminders *service.ReminderService
}

// HealthChecker reports whether a dependency (the database) is reachable.
type HealthChecker func(ctx context.Context) error

type API struct {
	svc            Services
	tokens         TokenVerifier
	health         HealthChecker
	log            *slog.Logger
	allowedOrigins []string
	authLimiter    *rateLimiter
}

type Options struct {
	Services       Services
	Tokens         TokenVerifier
	Health         HealthChecker
	Logger         *slog.Logger
	AllowedOrigins []string
	// AuthRateLimit is attempts per minute per IP on login/register; 0 = 10.
	AuthRateLimit int
}

func New(o Options) *API {
	limit := o.AuthRateLimit
	if limit == 0 {
		limit = 10
	}
	return &API{
		svc: o.Services, tokens: o.Tokens, health: o.Health, log: o.Logger,
		allowedOrigins: o.AllowedOrigins, authLimiter: newRateLimiter(limit, time.Minute),
	}
}

func (a *API) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, requestLogger(a.log), middleware.Recoverer,
		securityHeaders, cors(a.allowedOrigins))

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, r, http.StatusNotFound, "NOT_FOUND", "No such endpoint", nil)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method not allowed", nil)
	})

	r.Route("/api", func(r chi.Router) {
		r.Get("/health", a.handleHealth)

		r.Group(func(r chi.Router) {
			r.Use(a.authLimiter.middleware)
			r.Post("/auth/register", a.handleRegister)
			r.Post("/auth/login", a.handleLogin)
		})

		r.Group(func(r chi.Router) {
			r.Use(a.requireAuth)

			r.Get("/auth/me", a.handleMe)
			r.Patch("/me", a.handleUpdateProfile)
			r.Put("/me/password", a.handleChangePassword)
			r.Post("/me/sessions/revoke", a.handleRevokeSessions)
			r.Put("/me/device", a.handleUpdateDevice)

			r.Get("/push/public-key", a.handlePushPublicKey)
			r.Post("/push/subscriptions", a.handleSubscribe)
			r.Delete("/push/subscriptions", a.handleUnsubscribe)
			r.Post("/push/test", a.handlePushTest)
			r.Delete("/me", a.handleDeleteAccount)

			r.Get("/habits", a.handleListHabits)
			r.Post("/habits", a.handleCreateHabit)
			r.Get("/habits/{id}", a.handleGetHabit)
			r.Patch("/habits/{id}", a.handleUpdateHabit)
			r.Delete("/habits/{id}", a.handleDeleteHabit)

			r.Get("/habits/{id}/logs", a.handleListLogs)
			r.Put("/habits/{id}/logs/{date}", a.handleMarkDay)
			r.Delete("/habits/{id}/logs/{date}", a.handleUnmarkDay)

			r.Get("/goals", a.handleListGoals)
			r.Post("/goals", a.handleCreateGoal)
			r.Patch("/goals/{id}", a.handleUpdateGoal)
			r.Delete("/goals/{id}", a.handleDeleteGoal)

			r.Get("/insights", a.handleInsights)
		})
	})
	return r
}

func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if a.health != nil {
		if err := a.health(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "degraded", "database": "unreachable"})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
