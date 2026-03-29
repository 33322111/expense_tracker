package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"expense_tracker/internal/expenseservice"
	"expense_tracker/internal/gen/expenseapi"
	"expense_tracker/internal/gen/expensedb"
	"expense_tracker/internal/platform/docs"
	"expense_tracker/internal/platform/jwtx"
	"expense_tracker/internal/platform/middleware"
	"expense_tracker/internal/platform/migrate"
)

func main() {
	logger := newLogger()

	cfg := struct {
		port          string
		dbDSN         string
		migrationsDir string
		jwtSecret     string
	}{
		port:          getEnv("EXPENSE_HTTP_PORT", "8082"),
		dbDSN:         getEnv("EXPENSE_DB_DSN", "postgres://expense:expense@localhost:5432/expense_db?sslmode=disable"),
		migrationsDir: getEnv("EXPENSE_MIGRATIONS_DIR", "db/expense/migrations"),
		jwtSecret:     getEnv("JWT_SECRET", "change-me-in-prod"),
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.dbDSN)
	if err != nil {
		logger.Error("db connect failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := migrate.Apply(ctx, pool, os.DirFS("."), cfg.migrationsDir); err != nil {
		logger.Error("migrations failed", "error", err)
		os.Exit(1)
	}

	registry := prometheus.NewRegistry()
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	httpMetrics := middleware.NewHTTPMetrics(registry, "expense_service")

	tokenManager := jwtx.NewManager(cfg.jwtSecret, 24*time.Hour)
	apiServer := expenseservice.NewServer(expensedb.New(pool))
	apiServer.SetMetrics(expenseservice.NewPromMetrics(registry))

	r := chi.NewRouter()
	r.Use(middleware.CORS())
	r.Use(httpMetrics.Middleware())
	r.Use(middleware.RequestLogger(logger))

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	r.Handle("/metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	r.Get("/swagger/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "api/expense.yaml")
	})
	r.Get("/docs", docs.SwaggerUI("swagger/openapi.yaml"))

	protected := chi.NewRouter()
	protected.Use(middleware.RequireJWT(tokenManager))
	expenseapi.HandlerFromMux(expenseapi.NewStrictHandler(apiServer, nil), protected)
	r.Mount("/", protected)

	srv := &http.Server{
		Addr:              ":" + cfg.port,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("expense service started", "port", cfg.port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("expense service crashed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func newLogger() *slog.Logger {
	level := slog.LevelInfo
	switch getEnv("LOG_LEVEL", "info") {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}

	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
}

func getEnv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
