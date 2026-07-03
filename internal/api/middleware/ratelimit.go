package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"github.com/gaaavr/taskflow/internal/models"
)

type rateLimitMetrics interface {
	IncRateLimited(path string)
}

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// RateLimiter — троттлинг «N запросов/мин на клиента». Ключ — id пользователя,
// а для публичных ручек — client IP.
type RateLimiter struct {
	mu       sync.Mutex
	visitors map[string]*visitor
	limit    rate.Limit
	burst    int
	metrics  rateLimitMetrics
}

func NewRateLimiter(rpm, burst int, metrics rateLimitMetrics) *RateLimiter {
	return &RateLimiter{
		visitors: make(map[string]*visitor),
		limit:    rate.Limit(float64(rpm) / 60.0),
		burst:    burst,
		metrics:  metrics,
	}
}

func (rl *RateLimiter) StartCleanup(stop <-chan struct{}) {
	ticker := time.NewTicker(time.Minute)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				rl.evictStale()
			}
		}
	}()
}

func (rl *RateLimiter) evictStale() {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	for key, v := range rl.visitors {
		if time.Since(v.lastSeen) > 3*time.Minute {
			delete(rl.visitors, key)
		}
	}
}

func (rl *RateLimiter) limiterFor(key string) *rate.Limiter {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	v, ok := rl.visitors[key]
	if !ok {
		v = &visitor{limiter: rate.NewLimiter(rl.limit, rl.burst)}
		rl.visitors[key] = v
	}
	v.lastSeen = time.Now()
	return v.limiter
}

func (rl *RateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		key := clientKey(c)
		if !rl.limiterFor(key).Allow() {
			path := c.FullPath()
			if path == "" {
				path = "unknown"
			}
			if rl.metrics != nil {
				rl.metrics.IncRateLimited(path)
			}
			c.AbortWithStatusJSON(http.StatusTooManyRequests,
				models.NewErrorResponse(errTooManyRequests))
			return
		}
		c.Next()
	}
}

func clientKey(c *gin.Context) string {
	if id, ok := UserID(c); ok {
		return "user:" + itoa(id)
	}
	return "ip:" + c.ClientIP()
}
