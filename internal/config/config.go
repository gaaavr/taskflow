package config

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	Server     ServerConfig
	MySQL      MySQLConfig
	Redis      RedisConfig
	JWT        JWTConfig
	RateLimit  RateLimitConfig
	Email      EmailConfig
	TasksCache TasksCacheConfig
}

type ServerConfig struct {
	Host            string        `env:"SERVICE_HOST" envDefault:"0.0.0.0"`
	Port            string        `env:"SERVICE_PORT" envDefault:"8080"`
	DevMode         bool          `env:"DEV_MODE" envDefault:"true"`
	Name            string        `env:"SERVICE_NAME" envDefault:"taskflow"`
	MetricsPath     string        `env:"METRICS_PATH" envDefault:"/metrics"`
	ShutdownTimeout time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"10s"`
}

type MySQLConfig struct {
	Host         string        `env:"MYSQL_HOST" envDefault:"127.0.0.1"`
	Port         string        `env:"MYSQL_PORT" envDefault:"3306"`
	Username     string        `env:"MYSQL_USERNAME" envDefault:"taskflow"`
	Password     string        `env:"MYSQL_PASSWORD" envDefault:"taskflow"`
	Database     string        `env:"MYSQL_DATABASE" envDefault:"taskflow"`
	MaxOpenConns int           `env:"MYSQL_MAX_OPEN_CONNS" envDefault:"25"`
	MaxIdleConns int           `env:"MYSQL_MAX_IDLE_CONNS" envDefault:"10"`
	ConnLifetime time.Duration `env:"MYSQL_CONN_LIFETIME" envDefault:"1h"`
}

type RedisConfig struct {
	Host         string `env:"REDIS_HOST" envDefault:"127.0.0.1"`
	Port         string `env:"REDIS_PORT" envDefault:"6379"`
	Username     string `env:"REDIS_USERNAME"`
	Password     string `env:"REDIS_PASSWORD"`
	MaxOpenConns int    `env:"REDIS_MAX_OPEN_CONNS" envDefault:"10"`
	MaxIdleConns int    `env:"REDIS_MAX_IDLE_CONNS" envDefault:"10"`
}

type JWTConfig struct {
	Secret string        `env:"JWT_SECRET" envDefault:"change-me-in-production"`
	TTL    time.Duration `env:"JWT_TTL" envDefault:"24h"`
}

type RateLimitConfig struct {
	Enabled bool `env:"RATE_LIMIT_ENABLED" envDefault:"true"`
	RPM     int  `env:"RATE_LIMIT_RPM" envDefault:"100"`
	Burst   int  `env:"RATE_LIMIT_BURST" envDefault:"20"`
}

// EmailConfig — настройки circuit breaker для мок email-сервиса.
// FailureRate — вероятность искусственного сбоя мока (0..1).
type EmailConfig struct {
	FailureRatio  float64       `env:"EMAIL_CB_FAILURE_RATIO" envDefault:"0.5"`
	MinRequests   uint32        `env:"EMAIL_CB_MIN_REQUESTS" envDefault:"3"`
	OpenTimeout   time.Duration `env:"EMAIL_CB_OPEN_TIMEOUT" envDefault:"15s"`
	FailureRate   float64       `env:"EMAIL_FAILURE_RATE" envDefault:"0"`
	LatencyMillis int           `env:"EMAIL_LATENCY_MILLIS" envDefault:"20"`
}

type TasksCacheConfig struct {
	TTL time.Duration `env:"TASKS_CACHE_TTL" envDefault:"5m"`
}

func New() (*Config, error) {
	_ = godotenv.Load()

	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	return &cfg, nil
}
