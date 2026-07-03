// Package redis — клиент кеша.
package redis

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/gaaavr/taskflow/internal/config"
	"github.com/gaaavr/taskflow/internal/metrics/observer"
)

const clientName = "redis"

var ErrCacheMiss = errors.New("cache miss")

type Redis struct {
	client  *redis.Client
	metrics observer.Recorder
}

func New(ctx context.Context, cfg config.RedisConfig, metrics observer.Recorder) (*Redis, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:         fmt.Sprintf("%s:%s", cfg.Host, cfg.Port),
		Username:     cfg.Username,
		Password:     cfg.Password,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		PoolSize:     cfg.MaxOpenConns,
		MinIdleConns: cfg.MaxIdleConns,
	})

	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("failed to connect to redis: %w", err)
	}

	// Закрываем клиент по завершении корневого контекста.
	go func() {
		<-ctx.Done()
		if err := rdb.Close(); err != nil {
			slog.Error("failed to close redis connection", "err", err)
		}
	}()

	return &Redis{client: rdb, metrics: metrics}, nil
}

func (r *Redis) Set(ctx context.Context, key string, value []byte, ttl time.Duration) (err error) {
	defer observer.Observe(r.metrics, clientName, "Set", time.Now(), &err)

	if err = r.client.Set(ctx, key, value, ttl).Err(); err != nil {
		return fmt.Errorf("redis set %q: %w", key, err)
	}

	return nil
}

// Get возвращает ErrCacheMiss при отсутствии ключа — это не ошибка вызова,
// поэтому в метрику она не попадает (err обнуляется).
func (r *Redis) Get(ctx context.Context, key string) (val []byte, err error) {
	defer observer.Observe(r.metrics, clientName, "Get", time.Now(), &err)

	val, err = r.client.Get(ctx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			err = nil
			return nil, ErrCacheMiss
		}
		return nil, fmt.Errorf("redis get %q: %w", key, err)
	}

	return val, nil
}

func (r *Redis) Incr(ctx context.Context, key string) (val int64, err error) {
	defer observer.Observe(r.metrics, clientName, "Incr", time.Now(), &err)

	val, err = r.client.Incr(ctx, key).Result()
	if err != nil {
		return 0, fmt.Errorf("redis incr %q: %w", key, err)
	}

	return val, nil
}

func (r *Redis) Del(ctx context.Context, keys ...string) (err error) {
	defer observer.Observe(r.metrics, clientName, "Del", time.Now(), &err)

	if len(keys) == 0 {
		return nil
	}

	if err = r.client.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("redis del: %w", err)
	}

	return nil
}
