// Package observer — хелпер записи метрик исходящих вызовов (MySQL/Redis/email).
// Каждый store/клиент вызывает Observe через defer на каждой операции; при
// Recorder == nil функции no-op, что удобно в юнит-тестах.
package observer

import (
	"context"
	"errors"
	"time"
)

type Recorder interface {
	ObserveExternalCall(client, method, status string, duration float64)
	IncExternalCallError(client, method, reason string)
}

func Observe(rec Recorder, client, method string, start time.Time, errPtr *error) {
	if rec == nil {
		return
	}

	var err error
	if errPtr != nil {
		err = *errPtr
	}

	status := "ok"
	if err != nil {
		status = "error"
		rec.IncExternalCallError(client, method, Classify(err))
	}

	rec.ObserveExternalCall(client, method, status, time.Since(start).Seconds())
}

func Classify(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	default:
		return "error"
	}
}
