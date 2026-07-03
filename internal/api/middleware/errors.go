package middleware

import (
	"errors"
	"strconv"
)

var errTooManyRequests = errors.New("rate limit exceeded: too many requests")

func itoa(v int64) string {
	return strconv.FormatInt(v, 10)
}
