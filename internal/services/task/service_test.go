package task

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/gaaavr/taskflow/internal/models"
)

// fakeStore — ин-мемори реализация taskStore.
type fakeStore struct {
	tasks       map[int64]models.Task
	nextTaskID  int64
	memberships map[[2]int64]models.Role // ключ {teamID, userID}
	users       map[int64]bool
	history     map[int64][]models.TaskHistory
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		tasks:       map[int64]models.Task{},
		nextTaskID:  1,
		memberships: map[[2]int64]models.Role{},
		users:       map[int64]bool{},
		history:     map[int64][]models.TaskHistory{},
	}
}

func (f *fakeStore) addMember(teamID, userID int64, role models.Role) {
	f.memberships[[2]int64{teamID, userID}] = role
	f.users[userID] = true
}

func (f *fakeStore) CreateTask(_ context.Context, t models.Task) (int64, error) {
	t.ID = f.nextTaskID
	f.nextTaskID++
	f.tasks[t.ID] = t
	return t.ID, nil
}

func (f *fakeStore) GetTaskByID(_ context.Context, id int64) (models.Task, error) {
	t, ok := f.tasks[id]
	if !ok {
		return models.Task{}, models.ErrNotFound
	}
	return t, nil
}

func (f *fakeStore) ListTasks(_ context.Context, flt models.TaskFilter) ([]models.Task, error) {
	var res []models.Task
	for _, t := range f.tasks {
		if t.TeamID != flt.TeamID {
			continue
		}
		if flt.Status != nil && t.Status != *flt.Status {
			continue
		}
		if flt.AssigneeID != nil && (t.AssigneeID == nil || *t.AssigneeID != *flt.AssigneeID) {
			continue
		}
		res = append(res, t)
	}
	return res, nil
}

func (f *fakeStore) UpdateTaskWithHistory(_ context.Context, t models.Task, h []models.TaskHistory) error {
	if _, ok := f.tasks[t.ID]; !ok {
		return models.ErrNotFound
	}
	f.tasks[t.ID] = t
	f.history[t.ID] = append(f.history[t.ID], h...)
	return nil
}

func (f *fakeStore) GetTaskHistory(_ context.Context, taskID int64) ([]models.TaskHistory, error) {
	return f.history[taskID], nil
}

func (f *fakeStore) GetMembership(_ context.Context, teamID, userID int64) (models.Role, error) {
	role, ok := f.memberships[[2]int64{teamID, userID}]
	if !ok {
		return "", models.ErrNotTeamMember
	}
	return role, nil
}

func (f *fakeStore) UserExists(_ context.Context, userID int64) (bool, error) {
	return f.users[userID], nil
}

func (f *fakeStore) GetTeamStats(context.Context) ([]models.TeamStats, error) { return nil, nil }
func (f *fakeStore) GetTopCreators(context.Context, uint64) ([]models.TopCreator, error) {
	return nil, nil
}
func (f *fakeStore) GetIntegrityIssues(context.Context) ([]models.IntegrityIssue, error) {
	return nil, nil
}

// newSvc собирает сервис с nil-кешем (кеш работает в no-op режиме).
func newSvc(store *fakeStore) *Service {
	return New(Deps{Store: store})
}

func ptrStatus(s models.TaskStatus) *models.TaskStatus { return &s }
func ptrStr(s string) *string                          { return &s }
func ptrInt(i int64) *int64                            { return &i }

func TestCreate_RequiresMembership(t *testing.T) {
	store := newFakeStore()
	svc := newSvc(store)

	_, err := svc.Create(context.Background(), 100, CreateInput{TeamID: 1, Title: "T"})
	require.ErrorIs(t, err, models.ErrForbidden)
}

func TestCreate_OK_DefaultStatus(t *testing.T) {
	store := newFakeStore()
	store.addMember(1, 10, models.RoleMember)
	svc := newSvc(store)

	got, err := svc.Create(context.Background(), 10, CreateInput{TeamID: 1, Title: "  Task  "})
	require.NoError(t, err)
	require.Equal(t, "Task", got.Title)
	require.Equal(t, models.StatusTodo, got.Status)
	require.Equal(t, int64(10), got.CreatedBy)
}

func TestCreate_UnknownAssignee(t *testing.T) {
	store := newFakeStore()
	store.addMember(1, 10, models.RoleMember)
	svc := newSvc(store)

	_, err := svc.Create(context.Background(), 10, CreateInput{TeamID: 1, Title: "T", AssigneeID: ptrInt(999)})
	require.ErrorIs(t, err, models.ErrInvalidInput)
}

func TestCreate_EmptyTitle(t *testing.T) {
	store := newFakeStore()
	store.addMember(1, 10, models.RoleMember)
	svc := newSvc(store)

	_, err := svc.Create(context.Background(), 10, CreateInput{TeamID: 1, Title: "   "})
	require.ErrorIs(t, err, models.ErrInvalidInput)
}

func TestUpdate_WritesHistoryPerField(t *testing.T) {
	store := newFakeStore()
	store.addMember(1, 10, models.RoleOwner)
	svc := newSvc(store)

	created, err := svc.Create(context.Background(), 10, CreateInput{TeamID: 1, Title: "Old", Description: "d1"})
	require.NoError(t, err)

	_, err = svc.Update(context.Background(), 10, created.ID, UpdateInput{
		Title:  ptrStr("New"),
		Status: ptrStatus(models.StatusDone),
	})
	require.NoError(t, err)

	hist, err := svc.History(context.Background(), 10, created.ID)
	require.NoError(t, err)
	require.Len(t, hist, 2) // title + status

	fields := map[string][2]string{}
	for _, h := range hist {
		fields[h.FieldName] = [2]string{h.OldValue, h.NewValue}
	}
	require.Equal(t, [2]string{"Old", "New"}, fields["title"])
	require.Equal(t, [2]string{"todo", "done"}, fields["status"])
}

func TestUpdate_NoChangesNoHistory(t *testing.T) {
	store := newFakeStore()
	store.addMember(1, 10, models.RoleOwner)
	svc := newSvc(store)

	created, err := svc.Create(context.Background(), 10, CreateInput{TeamID: 1, Title: "Same"})
	require.NoError(t, err)

	_, err = svc.Update(context.Background(), 10, created.ID, UpdateInput{Title: ptrStr("Same")})
	require.NoError(t, err)

	hist, _ := svc.History(context.Background(), 10, created.ID)
	require.Empty(t, hist)
}

func TestUpdate_MemberCannotEditForeignTask(t *testing.T) {
	store := newFakeStore()
	store.addMember(1, 10, models.RoleOwner)  // автор
	store.addMember(1, 20, models.RoleMember) // другой member
	svc := newSvc(store)

	created, err := svc.Create(context.Background(), 10, CreateInput{TeamID: 1, Title: "T"})
	require.NoError(t, err)

	// member #20 не автор и не исполнитель → нельзя.
	_, err = svc.Update(context.Background(), 20, created.ID, UpdateInput{Title: ptrStr("Hack")})
	require.ErrorIs(t, err, models.ErrForbidden)
}

func TestUpdate_AssigneeCanEdit(t *testing.T) {
	store := newFakeStore()
	store.addMember(1, 10, models.RoleOwner)
	store.addMember(1, 20, models.RoleMember)
	svc := newSvc(store)

	created, err := svc.Create(context.Background(), 10, CreateInput{TeamID: 1, Title: "T", AssigneeID: ptrInt(20)})
	require.NoError(t, err)

	_, err = svc.Update(context.Background(), 20, created.ID, UpdateInput{Status: ptrStatus(models.StatusInProgress)})
	require.NoError(t, err)
}

func TestUpdate_NotFound(t *testing.T) {
	store := newFakeStore()
	svc := newSvc(store)
	_, err := svc.Update(context.Background(), 10, 404, UpdateInput{Title: ptrStr("x")})
	require.ErrorIs(t, err, models.ErrNotFound)
}

func TestList_FiltersByStatus(t *testing.T) {
	store := newFakeStore()
	store.addMember(1, 10, models.RoleMember)
	svc := newSvc(store)

	_, _ = svc.Create(context.Background(), 10, CreateInput{TeamID: 1, Title: "a", Status: models.StatusTodo})
	_, _ = svc.Create(context.Background(), 10, CreateInput{TeamID: 1, Title: "b", Status: models.StatusDone})

	done := models.StatusDone
	got, err := svc.List(context.Background(), 10, models.TaskFilter{TeamID: 1, Status: &done})
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "b", got[0].Title)
}

func TestList_RequiresMembership(t *testing.T) {
	store := newFakeStore()
	svc := newSvc(store)
	_, err := svc.List(context.Background(), 10, models.TaskFilter{TeamID: 1})
	require.ErrorIs(t, err, models.ErrForbidden)
}

func TestCanEdit(t *testing.T) {
	task := models.Task{CreatedBy: 1, AssigneeID: ptrInt(2)}
	require.True(t, canEdit(models.RoleAdmin, task, 999))
	require.True(t, canEdit(models.RoleMember, task, 1)) // автор
	require.True(t, canEdit(models.RoleMember, task, 2)) // исполнитель
	require.False(t, canEdit(models.RoleMember, task, 3))
}
