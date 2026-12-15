// Command api is the composition root: it reads configuration, connects and
// migrates the database, wires repositories into services into handlers, and
// serves HTTP until it receives SIGINT or SIGTERM.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/habitshaper/api/internal/config"
	"github.com/habitshaper/api/internal/platform/security"
	"github.com/habitshaper/api/internal/repository/postgres"
	"github.com/habitshaper/api/internal/seed"
	"github.com/habitshaper/api/internal/service"
	"github.com/habitshaper/api/internal/transport/httpapi"
)

func main() {
	// The runtime image is distroless and has no curl or shell, so the binary
	// doubles as its own container healthcheck: `api healthcheck`.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.Connect(ctx, cfg.DatabaseURL, log)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := postgres.Migrate(ctx, pool, log); err != nil {
		return err
	}

	users := postgres.NewUserRepo(pool)
	habits := postgres.NewHabitRepo(pool)
	logs := postgres.NewLogRepo(pool)
	goals := postgres.NewGoalRepo(pool)
	hasher := security.BcryptHasher{Cost: 12}
	tokens := security.NewJWT(cfg.JWTSecret, cfg.JWTTTL)
	clock := service.Clock(time.Now)

	if cfg.SeedDemo {
		if err := seed.Demo(ctx, seed.Deps{Users: users, Habits: habits, Logs: logs, Goals: goals, Hasher: hasher, Log: log}); err != nil {
			return fmt.Errorf("seed demo data: %w", err)
		}
	}

	habitSvc := service.NewHabitService(habits, logs, clock)
	api := httpapi.New(httpapi.Options{
		Services: httpapi.Services{
			Auth:     service.NewAuthService(users, hasher, tokens),
			Habits:   habitSvc,
			Logs:     service.NewLogService(habitSvc, logs, clock),
			Goals:    service.NewGoalService(goals, habitSvc, logs, clock),
			Insights: service.NewInsightService(habits, logs, clock),
		},
		Tokens:         tokens,
		Health:         pool.Ping,
		Logger:         log,
		AllowedOrigins: cfg.AllowedOrigins,
	})

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func healthcheck() int {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://127.0.0.1:" + port + "/api/health")
	if err != nil {
		return 1
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
