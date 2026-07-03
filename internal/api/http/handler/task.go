package handler

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gaaavr/taskflow/internal/models"
	"github.com/gaaavr/taskflow/internal/services/task"
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

type TaskService interface {
	Create(ctx context.Context, userID int64, in task.CreateInput) (models.Task, error)
	List(ctx context.Context, userID int64, f models.TaskFilter) ([]models.Task, error)
	Update(ctx context.Context, userID, taskID int64, in task.UpdateInput) (models.Task, error)
	History(ctx context.Context, userID, taskID int64) ([]models.TaskHistory, error)
}

type TaskHandler struct {
	svc TaskService
}

func NewTaskHandler(svc TaskService) *TaskHandler {
	return &TaskHandler{svc: svc}
}

type createTaskRequest struct {
	TeamID      int64  `json:"team_id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	AssigneeID  *int64 `json:"assignee_id"`
}

type taskResponse struct {
	ID          int64     `json:"id"`
	TeamID      int64     `json:"team_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	AssigneeID  *int64    `json:"assignee_id"`
	CreatedBy   int64     `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func toTaskResponse(t models.Task) taskResponse {
	return taskResponse{
		ID:          t.ID,
		TeamID:      t.TeamID,
		Title:       t.Title,
		Description: t.Description,
		Status:      string(t.Status),
		AssigneeID:  t.AssigneeID,
		CreatedBy:   t.CreatedBy,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
	}
}

// Create godoc
// @Summary  Создать задачу (только член команды)
// @Tags     tasks
// @Security BearerAuth
// @Accept   json
// @Produce  json
// @Param    request body     createTaskRequest true "данные задачи"
// @Success  201     {object} taskResponse
// @Failure  400     {object} models.ErrorResponse
// @Failure  403     {object} models.ErrorResponse
// @Router   /api/v1/tasks [post]
func (h *TaskHandler) Create(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}

	var req createTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, wrapBind(err))
		return
	}

	if req.TeamID <= 0 {
		respondError(c, wrapInvalid("team_id is required"))
		return
	}

	in := task.CreateInput{
		TeamID:      req.TeamID,
		Title:       req.Title,
		Description: req.Description,
		Status:      models.TaskStatus(req.Status),
		AssigneeID:  req.AssigneeID,
	}

	t, err := h.svc.Create(c.Request.Context(), userID, in)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusCreated, toTaskResponse(t))
}

// List godoc
// @Summary  Список задач команды с фильтрами и пагинацией
// @Tags     tasks
// @Security BearerAuth
// @Produce  json
// @Param    team_id     query    int    true  "id команды"
// @Param    status      query    string false "todo|in_progress|done"
// @Param    assignee_id query    int    false "id исполнителя"
// @Param    limit       query    int    false "лимит (по умолч. 20, макс. 100)"
// @Param    offset      query    int    false "смещение"
// @Success  200         {object} map[string]interface{}
// @Failure  400         {object} models.ErrorResponse
// @Failure  403         {object} models.ErrorResponse
// @Router   /api/v1/tasks [get]
func (h *TaskHandler) List(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}

	f, err := parseTaskFilter(c)
	if err != nil {
		respondError(c, err)
		return
	}

	tasks, err := h.svc.List(c.Request.Context(), userID, f)
	if err != nil {
		respondError(c, err)
		return
	}

	resp := make([]taskResponse, 0, len(tasks))
	for _, t := range tasks {
		resp = append(resp, toTaskResponse(t))
	}

	c.JSON(http.StatusOK, gin.H{
		"tasks":  resp,
		"limit":  f.Limit,
		"offset": f.Offset,
	})
}

type updateTaskRequest struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
	AssigneeID  *int64  `json:"assignee_id"`
	// true — снять исполнителя (иначе nil = «не менять»)
	ClearAssignee bool `json:"clear_assignee"`
}

// Update godoc
// @Summary  Обновить задачу (проверка прав, пишет историю)
// @Tags     tasks
// @Security BearerAuth
// @Accept   json
// @Produce  json
// @Param    id      path     int               true "id задачи"
// @Param    request body     updateTaskRequest true "изменяемые поля"
// @Success  200     {object} taskResponse
// @Failure  400     {object} models.ErrorResponse
// @Failure  403     {object} models.ErrorResponse
// @Failure  404     {object} models.ErrorResponse
// @Router   /api/v1/tasks/{id} [put]
func (h *TaskHandler) Update(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}

	taskID, err := pathInt64(c, "id")
	if err != nil {
		respondError(c, err)
		return
	}

	var req updateTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, wrapBind(err))
		return
	}

	in := task.UpdateInput{
		Title:         req.Title,
		Description:   req.Description,
		AssigneeID:    req.AssigneeID,
		ClearAssignee: req.ClearAssignee,
	}
	if req.Status != nil {
		st := models.TaskStatus(*req.Status)
		in.Status = &st
	}

	t, err := h.svc.Update(c.Request.Context(), userID, taskID, in)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, toTaskResponse(t))
}

type historyResponse struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"task_id"`
	ChangedBy int64     `json:"changed_by"`
	FieldName string    `json:"field_name"`
	OldValue  string    `json:"old_value"`
	NewValue  string    `json:"new_value"`
	ChangedAt time.Time `json:"changed_at"`
}

// History godoc
// @Summary  История изменений задачи
// @Tags     tasks
// @Security BearerAuth
// @Produce  json
// @Param    id  path     int true "id задачи"
// @Success  200 {object} map[string][]historyResponse
// @Failure  403 {object} models.ErrorResponse
// @Failure  404 {object} models.ErrorResponse
// @Router   /api/v1/tasks/{id}/history [get]
func (h *TaskHandler) History(c *gin.Context) {
	userID, ok := currentUser(c)
	if !ok {
		return
	}

	taskID, err := pathInt64(c, "id")
	if err != nil {
		respondError(c, err)
		return
	}

	items, err := h.svc.History(c.Request.Context(), userID, taskID)
	if err != nil {
		respondError(c, err)
		return
	}

	resp := make([]historyResponse, 0, len(items))
	for _, it := range items {
		resp = append(resp, historyResponse{
			ID:        it.ID,
			TaskID:    it.TaskID,
			ChangedBy: it.ChangedBy,
			FieldName: it.FieldName,
			OldValue:  it.OldValue,
			NewValue:  it.NewValue,
			ChangedAt: it.ChangedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{"history": resp})
}

func parseTaskFilter(c *gin.Context) (models.TaskFilter, error) {
	teamID, err := strconv.ParseInt(c.Query("team_id"), 10, 64)
	if err != nil || teamID <= 0 {
		return models.TaskFilter{}, wrapInvalid("team_id query param is required")
	}

	f := models.TaskFilter{TeamID: teamID, Limit: defaultLimit}

	if raw := c.Query("status"); raw != "" {
		st := models.TaskStatus(raw)
		if !st.Valid() {
			return models.TaskFilter{}, wrapInvalid("invalid status filter")
		}
		f.Status = &st
	}

	if raw := c.Query("assignee_id"); raw != "" {
		aid, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || aid <= 0 {
			return models.TaskFilter{}, wrapInvalid("assignee_id must be a positive integer")
		}
		f.AssigneeID = &aid
	}

	if raw := c.Query("limit"); raw != "" {
		limit, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			return models.TaskFilter{}, wrapInvalid("limit must be a non-negative integer")
		}
		if limit == 0 || limit > maxLimit {
			limit = maxLimit
		}
		f.Limit = limit
	}

	if raw := c.Query("offset"); raw != "" {
		offset, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			return models.TaskFilter{}, wrapInvalid("offset must be a non-negative integer")
		}
		f.Offset = offset
	}

	return f, nil
}
