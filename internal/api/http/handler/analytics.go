package handler

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/gaaavr/taskflow/internal/models"
)

type AnalyticsService interface {
	TeamStats(ctx context.Context) ([]models.TeamStats, error)
	TopCreators(ctx context.Context, topN uint64) ([]models.TopCreator, error)
	IntegrityIssues(ctx context.Context) ([]models.IntegrityIssue, error)
}

type AnalyticsHandler struct {
	svc AnalyticsService
}

func NewAnalyticsHandler(svc AnalyticsService) *AnalyticsHandler {
	return &AnalyticsHandler{svc: svc}
}

// TeamStats godoc
// @Summary  Статистика команд (JOIN 3+ таблиц + агрегация)
// @Tags     analytics
// @Security BearerAuth
// @Produce  json
// @Success  200 {object} map[string][]models.TeamStats
// @Router   /api/v1/analytics/team-stats [get]
func (h *AnalyticsHandler) TeamStats(c *gin.Context) {
	stats, err := h.svc.TeamStats(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"team_stats": stats})
}

// TopCreators godoc
// @Summary  Топ создателей задач по командам за месяц (оконная функция)
// @Tags     analytics
// @Security BearerAuth
// @Produce  json
// @Param    top query    int false "сколько на команду (по умолч. 3)"
// @Success  200 {object} map[string][]models.TopCreator
// @Failure  400 {object} models.ErrorResponse
// @Router   /api/v1/analytics/top-creators [get]
func (h *AnalyticsHandler) TopCreators(c *gin.Context) {
	var topN uint64 = 3
	if raw := c.Query("top"); raw != "" {
		v, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || v == 0 {
			respondError(c, wrapInvalid("top must be a positive integer"))
			return
		}
		topN = v
	}

	res, err := h.svc.TopCreators(c.Request.Context(), topN)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"top_creators": res})
}

// IntegrityIssues godoc
// @Summary  Задачи, где assignee не в команде (условие по связанным таблицам)
// @Tags     analytics
// @Security BearerAuth
// @Produce  json
// @Success  200 {object} map[string][]models.IntegrityIssue
// @Router   /api/v1/analytics/integrity-issues [get]
func (h *AnalyticsHandler) IntegrityIssues(c *gin.Context) {
	issues, err := h.svc.IntegrityIssues(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"integrity_issues": issues})
}
