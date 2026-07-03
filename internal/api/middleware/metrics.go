package middleware

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

type requestMetrics interface {
	IncRequests(method, path, code string)
	IncError(method, path, code string)
	ObserveResponseTime(method, path string, seconds float64)
}

func Metrics(m requestMetrics) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		// шаблон маршрута, а не конкретный URL — иначе взорвём кардинальность
		path := c.FullPath()
		if path == "" {
			path = "unknown"
		}
		method := c.Request.Method
		code := strconv.Itoa(c.Writer.Status())

		m.ObserveResponseTime(method, path, time.Since(start).Seconds())
		m.IncRequests(method, path, code)
		if c.Writer.Status() >= 400 {
			m.IncError(method, path, code)
		}
	}
}
