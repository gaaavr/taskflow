// Package task: создание/фильтрация/обновление задач с аудитом и кешем.
package task

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gaaavr/taskflow/internal/models"
)

type taskStore interface {
	CreateTask(ctx context.Context, t models.Task) (int64, error)
	GetTaskByID(ctx context.Context, id int64) (models.Task, error)
	ListTasks(ctx context.Context, f models.TaskFilter) ([]models.Task, error)
	UpdateTaskWithHistory(ctx context.Context, t models.Task, history []models.TaskHistory) error
	GetTaskHistory(ctx context.Context, taskID int64) ([]models.TaskHistory, error)

	GetMembership(ctx context.Context, teamID, userID int64) (models.Role, error)
	UserExists(ctx context.Context, userID int64) (bool, error)

	GetTeamStats(ctx context.Context) ([]models.TeamStats, error)
	GetTopCreators(ctx context.Context, topN uint64) ([]models.TopCreator, error)
	GetIntegrityIssues(ctx context.Context) ([]models.IntegrityIssue, error)
}

type Service struct {
	store taskStore
	cache *cache
}

type Deps struct {
	Store    taskStore
	Cache    CacheClient
	CacheTTL Duration
}

func New(d Deps) *Service {
	return &Service{
		store: d.Store,
		cache: newCache(d.Cache, d.CacheTTL),
	}
}

type CreateInput struct {
	TeamID      int64
	Title       string
	Description string
	Status      models.TaskStatus
	AssigneeID  *int64
}

func (s *Service) Create(ctx context.Context, userID int64, in CreateInput) (models.Task, error) {
	if err := s.assertMember(ctx, in.TeamID, userID); err != nil {
		return models.Task{}, err
	}

	title := strings.TrimSpace(in.Title)
	if title == "" {
		return models.Task{}, fmt.Errorf("%w: title is required", models.ErrInvalidInput)
	}

	status := in.Status
	if status == "" {
		status = models.StatusTodo
	}
	if !status.Valid() {
		return models.Task{}, fmt.Errorf("%w: invalid status", models.ErrInvalidInput)
	}

	if err := s.assertAssignee(ctx, in.AssigneeID); err != nil {
		return models.Task{}, err
	}

	t := models.Task{
		TeamID:      in.TeamID,
		Title:       title,
		Description: in.Description,
		Status:      status,
		AssigneeID:  in.AssigneeID,
		CreatedBy:   userID,
	}

	id, err := s.store.CreateTask(ctx, t)
	if err != nil {
		return models.Task{}, fmt.Errorf("create task: %w", err)
	}
	t.ID = id

	s.cache.invalidate(ctx, in.TeamID)

	return s.store.GetTaskByID(ctx, id)
}

// List кешируется в Redis; ключ версионируется по команде, так что запись задач инвалидирует кеш.
func (s *Service) List(ctx context.Context, userID int64, f models.TaskFilter) ([]models.Task, error) {
	if err := s.assertMember(ctx, f.TeamID, userID); err != nil {
		return nil, err
	}

	if cached, ok := s.cache.get(ctx, f); ok {
		return cached, nil
	}

	tasks, err := s.store.ListTasks(ctx, f)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}

	s.cache.set(ctx, f, tasks)

	return tasks, nil
}

// UpdateInput: nil-поле — «не менять».
type UpdateInput struct {
	Title         *string
	Description   *string
	Status        *models.TaskStatus
	AssigneeID    *int64
	ClearAssignee bool // сбросить исполнителя в NULL
}

// Update пишет историю по каждому изменённому полю. Права см. canEdit.
func (s *Service) Update(ctx context.Context, userID, taskID int64, in UpdateInput) (models.Task, error) {
	current, err := s.store.GetTaskByID(ctx, taskID)
	if err != nil {
		return models.Task{}, err
	}

	role, err := s.store.GetMembership(ctx, current.TeamID, userID)
	if err != nil {
		if errors.Is(err, models.ErrNotTeamMember) {
			return models.Task{}, models.ErrForbidden
		}
		return models.Task{}, fmt.Errorf("get membership: %w", err)
	}
	if !canEdit(role, current, userID) {
		return models.Task{}, fmt.Errorf("%w: not allowed to edit this task", models.ErrForbidden)
	}

	updated, history, err := s.applyChanges(ctx, current, userID, in)
	if err != nil {
		return models.Task{}, err
	}

	if len(history) == 0 {
		return current, nil
	}

	if err := s.store.UpdateTaskWithHistory(ctx, updated, history); err != nil {
		return models.Task{}, fmt.Errorf("update task: %w", err)
	}

	s.cache.invalidate(ctx, current.TeamID)

	return s.store.GetTaskByID(ctx, taskID)
}

func (s *Service) History(ctx context.Context, userID, taskID int64) ([]models.TaskHistory, error) {
	t, err := s.store.GetTaskByID(ctx, taskID)
	if err != nil {
		return nil, err
	}

	if err := s.assertMember(ctx, t.TeamID, userID); err != nil {
		return nil, err
	}

	items, err := s.store.GetTaskHistory(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("get history: %w", err)
	}

	return items, nil
}

func (s *Service) TeamStats(ctx context.Context) ([]models.TeamStats, error) {
	return s.store.GetTeamStats(ctx)
}

func (s *Service) TopCreators(ctx context.Context, topN uint64) ([]models.TopCreator, error) {
	if topN == 0 {
		topN = 3
	}
	return s.store.GetTopCreators(ctx, topN)
}

func (s *Service) IntegrityIssues(ctx context.Context) ([]models.IntegrityIssue, error) {
	return s.store.GetIntegrityIssues(ctx)
}

func (s *Service) assertMember(ctx context.Context, teamID, userID int64) error {
	_, err := s.store.GetMembership(ctx, teamID, userID)
	if err != nil {
		if errors.Is(err, models.ErrNotTeamMember) {
			return fmt.Errorf("%w: not a team member", models.ErrForbidden)
		}
		return fmt.Errorf("get membership: %w", err)
	}
	return nil
}

func (s *Service) assertAssignee(ctx context.Context, assigneeID *int64) error {
	if assigneeID == nil {
		return nil
	}
	exists, err := s.store.UserExists(ctx, *assigneeID)
	if err != nil {
		return fmt.Errorf("check assignee: %w", err)
	}
	if !exists {
		return fmt.Errorf("%w: assignee not found", models.ErrInvalidInput)
	}
	return nil
}

func canEdit(role models.Role, t models.Task, userID int64) bool {
	if role == models.RoleOwner || role == models.RoleAdmin {
		return true
	}
	// member — только свои задачи или где он исполнитель
	if t.CreatedBy == userID {
		return true
	}
	return t.AssigneeID != nil && *t.AssigneeID == userID
}
