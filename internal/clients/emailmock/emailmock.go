// Package emailmock — мок внешнего email-сервиса для приглашений, защищённый
// circuit breaker'ом (sony/gobreaker): при серии сбоев цепь размыкается и клиент
// перестаёт дёргать «лежачий» сервис, быстро возвращая ошибку.
package emailmock

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/sony/gobreaker"

	"github.com/gaaavr/taskflow/internal/config"
	"github.com/gaaavr/taskflow/internal/metrics/observer"
	"github.com/gaaavr/taskflow/internal/models"
)

const clientName = "email"

var errUpstream = errors.New("email upstream failure")

type Client struct {
	cb          *gobreaker.CircuitBreaker
	metrics     observer.Recorder
	failureRate float64
	latency     time.Duration
	callSeq     uint64
}

func New(cfg config.EmailConfig, metrics observer.Recorder) *Client {
	settings := gobreaker.Settings{
		Name:        "email-service",
		MaxRequests: 1,                // в half-open пропускаем один пробный запрос
		Timeout:     cfg.OpenTimeout,  // сколько цепь остаётся разомкнутой
		Interval:    30 * time.Second, // окно сброса счётчиков в closed
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			if counts.Requests < cfg.MinRequests {
				return false
			}
			ratio := float64(counts.TotalFailures) / float64(counts.Requests)
			return ratio >= cfg.FailureRatio
		},
		OnStateChange: func(name string, from, to gobreaker.State) {
			slog.Warn("email circuit breaker state change",
				"name", name, "from", from.String(), "to", to.String())
		},
	}

	return &Client{
		cb:          gobreaker.NewCircuitBreaker(settings),
		metrics:     metrics,
		failureRate: cfg.FailureRate,
		latency:     time.Duration(cfg.LatencyMillis) * time.Millisecond,
	}
}

// SendInvite «отправляет» письмо-приглашение; при разомкнутой цепи возвращает
// models.ErrEmailUnavailable, не трогая внешний сервис.
func (c *Client) SendInvite(ctx context.Context, email string, teamID int64) (err error) {
	defer observer.Observe(c.metrics, clientName, "SendInvite", time.Now(), &err)

	_, err = c.cb.Execute(func() (interface{}, error) {
		return nil, c.call(ctx, email, teamID)
	})
	if err != nil {
		if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
			return models.ErrEmailUnavailable
		}
		return fmt.Errorf("send invite: %w", err)
	}

	return nil
}

func (c *Client) call(ctx context.Context, email string, teamID int64) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(c.latency):
	}

	c.callSeq++
	if c.shouldFail() {
		return errUpstream
	}

	slog.Info("invite email sent", "email", email, "team_id", teamID)
	return nil
}

// shouldFail детерминированно раскидывает сбои согласно failureRate ∈ [0,1]
// (например rate=0.5 → каждый второй вызов падает).
func (c *Client) shouldFail() bool {
	if c.failureRate <= 0 {
		return false
	}
	if c.failureRate >= 1 {
		return true
	}
	step := uint64(1.0 / c.failureRate)
	return step > 0 && c.callSeq%step == 0
}
