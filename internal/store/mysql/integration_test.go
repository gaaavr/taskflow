package mysql_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcmysql "github.com/testcontainers/testcontainers-go/modules/mysql"

	"github.com/gaaavr/taskflow/internal/config"
	"github.com/gaaavr/taskflow/internal/models"
	storage "github.com/gaaavr/taskflow/internal/storage/mysql"
	store "github.com/gaaavr/taskflow/internal/store/mysql"
)

// setupStore поднимает MySQL-контейнер с применённым init.sql и возвращает Store.
// Тесты интеграционные: требуют Docker и пропускаются в режиме -short.
func setupStore(t *testing.T) *store.Store {
	t.Helper()

	if testing.Short() {
		t.Skip("integration test: requires Docker, skipped in -short mode")
	}

	ctx := context.Background()

	initPath, err := filepath.Abs(filepath.Join("..", "..", "..", "db", "mysql", "init.sql"))
	require.NoError(t, err)

	container, err := tcmysql.Run(ctx,
		"mysql:8.0",
		tcmysql.WithDatabase("taskflow"),
		tcmysql.WithUsername("taskflow"),
		tcmysql.WithPassword("taskflow"),
		tcmysql.WithScripts(initPath),
	)
	require.NoError(t, err)
	testcontainers.CleanupContainer(t, container)

	host, err := container.Host(ctx)
	require.NoError(t, err)
	port, err := container.MappedPort(ctx, "3306/tcp")
	require.NoError(t, err)

	cfg := config.MySQLConfig{
		Host:         host,
		Port:         port.Port(),
		Username:     "taskflow",
		Password:     "taskflow",
		Database:     "taskflow",
		MaxOpenConns: 10,
		MaxIdleConns: 5,
		ConnLifetime: time.Hour,
	}

	st, err := storage.New(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	return store.New(st, nil)
}

func TestIntegration_UserAndTeamFlow(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()

	ownerID, err := s.CreateUser(ctx, models.User{Email: "owner@x.com", PasswordHash: "h", Name: "Owner"})
	require.NoError(t, err)

	// Повторный email → ErrAlreadyExists.
	_, err = s.CreateUser(ctx, models.User{Email: "owner@x.com", PasswordHash: "h", Name: "Dup"})
	require.ErrorIs(t, err, models.ErrAlreadyExists)

	got, err := s.GetUserByEmail(ctx, "owner@x.com")
	require.NoError(t, err)
	require.Equal(t, ownerID, got.ID)

	teamID, err := s.CreateTeamWithOwner(ctx, "Team A", ownerID)
	require.NoError(t, err)

	role, err := s.GetMembership(ctx, teamID, ownerID)
	require.NoError(t, err)
	require.Equal(t, models.RoleOwner, role)

	memberID, err := s.CreateUser(ctx, models.User{Email: "m@x.com", PasswordHash: "h", Name: "Member"})
	require.NoError(t, err)
	require.NoError(t, s.AddMember(ctx, teamID, memberID, models.RoleMember))

	// Повторное членство → ErrAlreadyExists.
	require.ErrorIs(t, s.AddMember(ctx, teamID, memberID, models.RoleMember), models.ErrAlreadyExists)

	teams, err := s.ListTeamsByUser(ctx, memberID)
	require.NoError(t, err)
	require.Len(t, teams, 1)
	require.Equal(t, "Team A", teams[0].Name)
}

func TestIntegration_TaskFilterPaginationHistory(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()

	ownerID, _ := s.CreateUser(ctx, models.User{Email: "o@x.com", PasswordHash: "h", Name: "O"})
	teamID, _ := s.CreateTeamWithOwner(ctx, "T", ownerID)

	// Создаём 3 задачи разных статусов.
	for i, st := range []models.TaskStatus{models.StatusTodo, models.StatusTodo, models.StatusDone} {
		_, err := s.CreateTask(ctx, models.Task{
			TeamID: teamID, Title: "task", Description: "d",
			Status: st, CreatedBy: ownerID,
		})
		require.NoError(t, err, "task %d", i)
	}

	// Фильтр по статусу.
	todo := models.StatusTodo
	list, err := s.ListTasks(ctx, models.TaskFilter{TeamID: teamID, Status: &todo, Limit: 10})
	require.NoError(t, err)
	require.Len(t, list, 2)

	// Пагинация: LIMIT 1 возвращает одну запись.
	page, err := s.ListTasks(ctx, models.TaskFilter{TeamID: teamID, Limit: 1, Offset: 0})
	require.NoError(t, err)
	require.Len(t, page, 1)

	// Обновление задачи с историей.
	task := list[0]
	task.Status = models.StatusInProgress
	hist := []models.TaskHistory{{
		TaskID: task.ID, ChangedBy: ownerID,
		FieldName: "status", OldValue: "todo", NewValue: "in_progress",
	}}
	require.NoError(t, s.UpdateTaskWithHistory(ctx, task, hist))

	items, err := s.GetTaskHistory(ctx, task.ID)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, "status", items[0].FieldName)

	// Update несуществующей задачи → ErrNotFound.
	task.ID = 999999
	require.ErrorIs(t, s.UpdateTaskWithHistory(ctx, task, nil), models.ErrNotFound)
}

func TestIntegration_ComplexQueries(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()

	ownerID, _ := s.CreateUser(ctx, models.User{Email: "o@x.com", PasswordHash: "h", Name: "Owner"})
	outsiderID, _ := s.CreateUser(ctx, models.User{Email: "out@x.com", PasswordHash: "h", Name: "Outsider"})
	teamID, _ := s.CreateTeamWithOwner(ctx, "Team", ownerID)

	// Задача done (для запроса «а»).
	_, err := s.CreateTask(ctx, models.Task{
		TeamID: teamID, Title: "done task", Description: "d",
		Status: models.StatusDone, CreatedBy: ownerID,
	})
	require.NoError(t, err)

	// Задача с assignee-не-членом команды (для запроса «в»).
	_, err = s.CreateTask(ctx, models.Task{
		TeamID: teamID, Title: "bad assignee", Description: "d",
		Status: models.StatusTodo, AssigneeID: &outsiderID, CreatedBy: ownerID,
	})
	require.NoError(t, err)

	// «а» — статистика команд: JOIN 3+ таблиц + агрегация.
	stats, err := s.GetTeamStats(ctx)
	require.NoError(t, err)
	require.Len(t, stats, 1)
	require.Equal(t, int64(1), stats[0].MemberCount)
	require.Equal(t, int64(1), stats[0].DoneLast7d)

	// «б» — топ создателей задач (оконная функция).
	top, err := s.GetTopCreators(ctx, 3)
	require.NoError(t, err)
	require.Len(t, top, 1)
	require.Equal(t, ownerID, top[0].UserID)
	require.Equal(t, int64(2), top[0].CreatedTasks)
	require.Equal(t, int64(1), top[0].Rank)

	// «в» — нарушения целостности: assignee не в команде.
	issues, err := s.GetIntegrityIssues(ctx)
	require.NoError(t, err)
	require.Len(t, issues, 1)
	require.Equal(t, outsiderID, issues[0].AssigneeID)
}
