// Package prometheus собирает метрики сервиса: входящие HTTP-запросы
// (количество, ошибки, время ответа) и исходящие вызовы (MySQL/Redis/email).
package prometheus

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var externalCallBuckets = []float64{
	0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10,
}

var responseTimeBuckets = []float64{
	0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5,
}

type Prometheus struct {
	requests             *prometheus.CounterVec
	errors               *prometheus.CounterVec
	responseTime         *prometheus.HistogramVec
	rateLimited          *prometheus.CounterVec
	externalCallDuration *prometheus.HistogramVec
	externalCallErrors   *prometheus.CounterVec
}

func New(service string) *Prometheus {
	p := &Prometheus{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: fmt.Sprintf("%s_requests_total", service),
			Help: "Количество HTTP-запросов",
		}, []string{"method", "path", "code"}),

		errors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: fmt.Sprintf("%s_request_errors_total", service),
			Help: "Количество HTTP-запросов, завершившихся ошибкой (code >= 400)",
		}, []string{"method", "path", "code"}),

		responseTime: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    fmt.Sprintf("%s_response_time_seconds", service),
			Help:    "Время ответа HTTP-обработчиков",
			Buckets: responseTimeBuckets,
		}, []string{"method", "path"}),

		rateLimited: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: fmt.Sprintf("%s_rate_limited_total", service),
			Help: "Количество запросов, отклонённых rate limiter'ом",
		}, []string{"path"}),

		externalCallDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    fmt.Sprintf("%s_external_call_duration_seconds", service),
			Help:    "Длительность исходящих вызовов (mysql/redis/email)",
			Buckets: externalCallBuckets,
		}, []string{"client", "method", "status"}),

		externalCallErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: fmt.Sprintf("%s_external_call_errors_total", service),
			Help: "Ошибки исходящих вызовов",
		}, []string{"client", "method", "reason"}),
	}

	prometheus.MustRegister(
		p.requests,
		p.errors,
		p.responseTime,
		p.rateLimited,
		p.externalCallDuration,
		p.externalCallErrors,
	)

	return p
}

func (p *Prometheus) Handler() gin.HandlerFunc {
	return gin.WrapH(promhttp.Handler())
}

func (p *Prometheus) IncRequests(method, path, code string) {
	p.requests.With(prometheus.Labels{"method": method, "path": path, "code": code}).Inc()
}

func (p *Prometheus) IncError(method, path, code string) {
	p.errors.With(prometheus.Labels{"method": method, "path": path, "code": code}).Inc()
}

func (p *Prometheus) ObserveResponseTime(method, path string, seconds float64) {
	p.responseTime.With(prometheus.Labels{"method": method, "path": path}).Observe(seconds)
}

func (p *Prometheus) IncRateLimited(path string) {
	p.rateLimited.With(prometheus.Labels{"path": path}).Inc()
}

func (p *Prometheus) ObserveExternalCall(client, method, status string, duration float64) {
	p.externalCallDuration.With(prometheus.Labels{
		"client": client, "method": method, "status": status,
	}).Observe(duration)
}

func (p *Prometheus) IncExternalCallError(client, method, reason string) {
	p.externalCallErrors.With(prometheus.Labels{
		"client": client, "method": method, "reason": reason,
	}).Inc()
}
