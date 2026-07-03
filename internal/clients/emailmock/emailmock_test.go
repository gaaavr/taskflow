package emailmock

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gaaavr/taskflow/internal/config"
	"github.com/gaaavr/taskflow/internal/models"
)

func TestSendInvite_Success(t *testing.T) {
	c := New(config.EmailConfig{LatencyMillis: 0, FailureRate: 0}, nil)
	require.NoError(t, c.SendInvite(context.Background(), "a@b.c", 1))
}

// При постоянных сбоях внешнего сервиса цепь размыкается и клиент начинает
// быстро возвращать ErrEmailUnavailable, не дёргая «лежачий» сервис.
func TestCircuitBreaker_Opens(t *testing.T) {
	cfg := config.EmailConfig{
		LatencyMillis: 0,
		FailureRate:   1.0, // каждый вызов падает
		MinRequests:   3,
		FailureRatio:  0.5,
		OpenTimeout:   time.Minute,
	}
	c := New(cfg, nil)

	// Набиваем сбои, пока цепь не разомкнётся.
	var lastErr error
	for i := 0; i < 10; i++ {
		lastErr = c.SendInvite(context.Background(), "a@b.c", 1)
	}
	require.ErrorIs(t, lastErr, models.ErrEmailUnavailable)
}
