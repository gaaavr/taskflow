// Package handler — HTTP-обработчики: разбор запроса, вызов сервиса, сериализация.
package handler

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/gaaavr/taskflow/internal/api/middleware"
	"github.com/gaaavr/taskflow/internal/models"
)

func wrapInvalid(msg string) error {
	return fmt.Errorf("%w: %s", models.ErrInvalidInput, msg)
}

func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, models.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, models.NewErrorResponse(err))
	case errors.Is(err, models.ErrInvalidCreds):
		c.JSON(http.StatusUnauthorized, models.NewErrorResponse(err))
	case errors.Is(err, models.ErrForbidden), errors.Is(err, models.ErrNotTeamMember):
		c.JSON(http.StatusForbidden, models.NewErrorResponse(err))
	case errors.Is(err, models.ErrNotFound):
		c.JSON(http.StatusNotFound, models.NewErrorResponse(err))
	case errors.Is(err, models.ErrAlreadyExists):
		c.JSON(http.StatusConflict, models.NewErrorResponse(err))
	case errors.Is(err, models.ErrEmailUnavailable):
		c.JSON(http.StatusServiceUnavailable, models.NewErrorResponse(err))
	default:
		c.JSON(http.StatusInternalServerError, models.NewErrorResponse(err))
	}
}

func currentUser(c *gin.Context) (int64, bool) {
	id, ok := middleware.UserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, models.NewErrorResponse(models.ErrInvalidCreds))
		return 0, false
	}
	return id, true
}
