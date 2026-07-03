// Package http — сервер gin: маршруты, middleware, graceful shutdown.
package http

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	"github.com/gaaavr/taskflow/internal/api/http/handler"
	"github.com/gaaavr/taskflow/internal/config"
)

type Handlers struct {
	Auth      *handler.AuthHandler
	Team      *handler.TeamHandler
	Task      *handler.TaskHandler
	Analytics *handler.AnalyticsHandler
}

type Middlewares struct {
	Auth        gin.HandlerFunc
	RateLimit   gin.HandlerFunc
	Metrics     gin.HandlerFunc
	MetricsHTTP gin.HandlerFunc // отдаёт /metrics (prometheus handler)
}

type Server struct {
	httpServer *http.Server
	address    string
}

func NewServer(cfg config.ServerConfig, h Handlers, mw Middlewares) *Server {
	if !cfg.DevMode {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Recovery(), mw.Metrics)

	router.GET("/health", handler.Health)
	router.GET(cfg.MetricsPath, mw.MetricsHTTP)
	router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	registerRoutes(router, h, mw)

	address := fmt.Sprintf("%s:%s", cfg.Host, cfg.Port)

	return &Server{
		address: address,
		httpServer: &http.Server{
			Addr:              address,
			Handler:           router,
			ReadHeaderTimeout: 5 * time.Second,
		},
	}
}

func registerRoutes(router *gin.Engine, h Handlers, mw Middlewares) {
	api := router.Group("/api/v1")

	// публичные ручки — лимит по IP
	api.POST("/register", mw.RateLimit, h.Auth.Register)
	api.POST("/login", mw.RateLimit, h.Auth.Login)

	// защищённые — auth ставит user_id, лимит уже по пользователю
	protected := api.Group("")
	protected.Use(mw.Auth, mw.RateLimit)
	{
		protected.POST("/teams", h.Team.Create)
		protected.GET("/teams", h.Team.List)
		protected.POST("/teams/:id/invite", h.Team.Invite)

		protected.POST("/tasks", h.Task.Create)
		protected.GET("/tasks", h.Task.List)
		protected.PUT("/tasks/:id", h.Task.Update)
		protected.GET("/tasks/:id/history", h.Task.History)

		protected.GET("/analytics/team-stats", h.Analytics.TeamStats)
		protected.GET("/analytics/top-creators", h.Analytics.TopCreators)
		protected.GET("/analytics/integrity-issues", h.Analytics.IntegrityIssues)
	}
}

// Run блокирующий; ErrServerClosed после Shutdown — не ошибка.
func (s *Server) Run() error {
	slog.Info("HTTP server started", "address", s.address)
	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("http server failed: %w", err)
	}
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	slog.Info("HTTP server shutting down")
	return s.httpServer.Shutdown(ctx)
}
