package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"

	_ "github.com/gaaavr/taskflow/docs"
	"github.com/gaaavr/taskflow/internal/api/http"
	"github.com/gaaavr/taskflow/internal/api/http/handler"
	"github.com/gaaavr/taskflow/internal/api/middleware"
	"github.com/gaaavr/taskflow/internal/clients/emailmock"
	"github.com/gaaavr/taskflow/internal/config"
	"github.com/gaaavr/taskflow/internal/jwt"
	"github.com/gaaavr/taskflow/internal/prometheus"
	"github.com/gaaavr/taskflow/internal/services/auth"
	"github.com/gaaavr/taskflow/internal/services/task"
	"github.com/gaaavr/taskflow/internal/services/team"
	storageMySQL "github.com/gaaavr/taskflow/internal/storage/mysql"
	storeMySQL "github.com/gaaavr/taskflow/internal/store/mysql"
	storeRedis "github.com/gaaavr/taskflow/internal/store/redis"
)

// @title           TaskFlow API
// @version         1.0
// @description     Сервис управления задачами с командами, ролями и историей изменений.
// @BasePath        /
// @securityDefinitions.apikey  BearerAuth
// @in              header
// @name            Authorization
func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if err := run(); err != nil {
		slog.Error("service stopped with error", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.New()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	metrics := prometheus.New(cfg.Server.Name)

	mysqlStorage, err := storageMySQL.New(ctx, cfg.MySQL)
	if err != nil {
		return err
	}
	defer func() { _ = mysqlStorage.Close() }()

	redisClient, err := storeRedis.New(ctx, cfg.Redis, metrics)
	if err != nil {
		return err
	}

	store := storeMySQL.New(mysqlStorage, metrics)
	emailClient := emailmock.New(cfg.Email, metrics)
	jwtManager := jwt.NewManager(cfg.JWT.Secret, cfg.JWT.TTL)

	authService := auth.New(store, jwtManager)
	teamService := team.New(store, emailClient)
	taskService := task.New(task.Deps{
		Store:    store,
		Cache:    redisClient,
		CacheTTL: cfg.TasksCache.TTL,
	})

	handlers := http.Handlers{
		Auth:      handler.NewAuthHandler(authService),
		Team:      handler.NewTeamHandler(teamService),
		Task:      handler.NewTaskHandler(taskService),
		Analytics: handler.NewAnalyticsHandler(taskService),
	}

	rateLimiter := middleware.NewRateLimiter(cfg.RateLimit.RPM, cfg.RateLimit.Burst, metrics)
	rlStop := make(chan struct{})
	if cfg.RateLimit.Enabled {
		rateLimiter.StartCleanup(rlStop)
	}
	defer close(rlStop)

	mw := http.Middlewares{
		Auth:        middleware.Auth(jwtManager),
		RateLimit:   rateLimitMiddleware(cfg, rateLimiter),
		Metrics:     middleware.Metrics(metrics),
		MetricsHTTP: metrics.Handler(),
	}

	server := http.NewServer(cfg.Server, handlers, mw)

	serverErr := make(chan error, 1)
	go func() { serverErr <- server.Run() }()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		slog.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	return server.Shutdown(shutdownCtx)
}

func rateLimitMiddleware(cfg *config.Config, rl *middleware.RateLimiter) gin.HandlerFunc {
	if !cfg.RateLimit.Enabled {
		return func(c *gin.Context) { c.Next() }
	}
	return rl.Middleware()
}
