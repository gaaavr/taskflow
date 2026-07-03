package handler

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gaaavr/taskflow/internal/models"
	"github.com/gaaavr/taskflow/internal/services/team"
)

type TeamService interface {
	Create(ctx context.Context, ownerID int64, name string) (models.Team, error)
	List(ctx context.Context, userID int64) ([]models.Team, error)
	Invite(ctx context.Context, actorID, teamID int64, in team.InviteInput) error
}

type TeamHandler struct {
	svc TeamService
}

func NewTeamHandler(svc TeamService) *TeamHandler {
	return &TeamHandler{svc: svc}
}

type createTeamRequest struct {
	Name string `json:"name"`
}

type teamResponse struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedBy int64     `json:"created_by"`
	CreatedAt time.Time `json:"created_at,omitempty"`
}

func toTeamResponse(t models.Team) teamResponse {
	return teamResponse{ID: t.ID, Name: t.Name, CreatedBy: t.CreatedBy, CreatedAt: t.CreatedAt}
}

// Create godoc
// @Summary  Создать команду (стать owner)
// @Tags     teams
// @Security BearerAuth
// @Accept   json
// @Produce  json
// @Param    request body     createTeamRequest true "название команды"
// @Success  201     {object} teamResponse
// @Failure  400     {object} models.ErrorResponse
// @Failure  401     {object} models.ErrorResponse
// @Router   /api/v1/teams [post]
func (h *TeamHandler) Create(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}

	var req createTeamRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, wrapBind(err))
		return
	}

	t, err := h.svc.Create(c.Request.Context(), userID, req.Name)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusCreated, toTeamResponse(t))
}

// List godoc
// @Summary  Команды, где пользователь состоит
// @Tags     teams
// @Security BearerAuth
// @Produce  json
// @Success  200 {object} map[string][]teamResponse
// @Failure  401 {object} models.ErrorResponse
// @Router   /api/v1/teams [get]
func (h *TeamHandler) List(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}

	teams, err := h.svc.List(c.Request.Context(), userID)
	if err != nil {
		respondError(c, err)
		return
	}

	resp := make([]teamResponse, 0, len(teams))
	for _, t := range teams {
		resp = append(resp, toTeamResponse(t))
	}

	c.JSON(http.StatusOK, gin.H{"teams": resp})
}

type inviteRequest struct {
	UserID int64  `json:"user_id"`
	Email  string `json:"email"`
	Role   string `json:"role"`
}

// Invite godoc
// @Summary  Пригласить пользователя в команду (owner/admin)
// @Tags     teams
// @Security BearerAuth
// @Accept   json
// @Produce  json
// @Param    id      path     int           true "id команды"
// @Param    request body     inviteRequest true "user_id или email + роль"
// @Success  200     {object} map[string]string
// @Failure  400     {object} models.ErrorResponse
// @Failure  403     {object} models.ErrorResponse
// @Failure  404     {object} models.ErrorResponse
// @Failure  409     {object} models.ErrorResponse
// @Router   /api/v1/teams/{id}/invite [post]
func (h *TeamHandler) Invite(c *gin.Context) {
	actorID, ok := currentUser(c)
	if !ok {
		return
	}

	teamID, err := pathInt64(c, "id")
	if err != nil {
		respondError(c, err)
		return
	}

	var req inviteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, wrapBind(err))
		return
	}

	in := team.InviteInput{
		InviteeID:    req.UserID,
		InviteeEmail: req.Email,
		Role:         models.Role(req.Role),
	}

	if err := h.svc.Invite(c.Request.Context(), actorID, teamID, in); err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "invited"})
}

func pathInt64(c *gin.Context, name string) (int64, error) {
	raw := c.Param(name)
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return 0, wrapInvalid(name + " must be a positive integer")
	}
	return v, nil
}
