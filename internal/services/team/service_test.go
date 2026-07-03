package team

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/gaaavr/taskflow/internal/models"
)

type fakeStore struct {
	memberships map[[2]int64]models.Role
	users       map[int64]models.User
	usersByMail map[string]models.User
	added       []addCall
	addErr      error
}

type addCall struct {
	teamID, userID int64
	role           models.Role
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		memberships: map[[2]int64]models.Role{},
		users:       map[int64]models.User{},
		usersByMail: map[string]models.User{},
	}
}

func (f *fakeStore) CreateTeamWithOwner(_ context.Context, _ string, ownerID int64) (int64, error) {
	f.memberships[[2]int64{1, ownerID}] = models.RoleOwner
	return 1, nil
}

func (f *fakeStore) ListTeamsByUser(context.Context, int64) ([]models.Team, error) {
	return []models.Team{{ID: 1, Name: "t"}}, nil
}

func (f *fakeStore) GetMembership(_ context.Context, teamID, userID int64) (models.Role, error) {
	r, ok := f.memberships[[2]int64{teamID, userID}]
	if !ok {
		return "", models.ErrNotTeamMember
	}
	return r, nil
}

func (f *fakeStore) AddMember(_ context.Context, teamID, userID int64, role models.Role) error {
	if f.addErr != nil {
		return f.addErr
	}
	f.added = append(f.added, addCall{teamID, userID, role})
	f.memberships[[2]int64{teamID, userID}] = role
	return nil
}

func (f *fakeStore) TeamExists(context.Context, int64) (bool, error) { return true, nil }

func (f *fakeStore) UserExists(_ context.Context, userID int64) (bool, error) {
	_, ok := f.users[userID]
	return ok, nil
}

func (f *fakeStore) GetUserByEmail(_ context.Context, email string) (models.User, error) {
	u, ok := f.usersByMail[email]
	if !ok {
		return models.User{}, models.ErrNotFound
	}
	return u, nil
}

// fakeEmail фиксирует вызовы и умеет возвращать ошибку.
type fakeEmail struct {
	calls int
	err   error
}

func (e *fakeEmail) SendInvite(context.Context, string, int64) error {
	e.calls++
	return e.err
}

func TestCreate_OK(t *testing.T) {
	store := newFakeStore()
	svc := New(store, &fakeEmail{})

	team, err := svc.Create(context.Background(), 10, "  Team A  ")
	require.NoError(t, err)
	require.Equal(t, "Team A", team.Name)
	require.Equal(t, models.RoleOwner, store.memberships[[2]int64{1, 10}])
}

func TestCreate_EmptyName(t *testing.T) {
	svc := New(newFakeStore(), &fakeEmail{})
	_, err := svc.Create(context.Background(), 10, "   ")
	require.ErrorIs(t, err, models.ErrInvalidInput)
}

func TestInvite_OnlyOwnerAdmin(t *testing.T) {
	store := newFakeStore()
	store.memberships[[2]int64{1, 10}] = models.RoleMember // приглашающий — обычный member
	store.users[20] = models.User{ID: 20}
	svc := New(store, &fakeEmail{})

	err := svc.Invite(context.Background(), 10, 1, InviteInput{InviteeID: 20})
	require.ErrorIs(t, err, models.ErrForbidden)
}

func TestInvite_ActorNotMember(t *testing.T) {
	store := newFakeStore()
	store.users[20] = models.User{ID: 20}
	svc := New(store, &fakeEmail{})

	err := svc.Invite(context.Background(), 99, 1, InviteInput{InviteeID: 20})
	require.ErrorIs(t, err, models.ErrForbidden)
}

func TestInvite_OK_ByID(t *testing.T) {
	store := newFakeStore()
	store.memberships[[2]int64{1, 10}] = models.RoleAdmin
	store.users[20] = models.User{ID: 20}
	email := &fakeEmail{}
	svc := New(store, email)

	err := svc.Invite(context.Background(), 10, 1, InviteInput{InviteeID: 20, Role: models.RoleMember})
	require.NoError(t, err)
	require.Len(t, store.added, 1)
	require.Equal(t, 1, email.calls)
}

func TestInvite_CannotAssignOwner(t *testing.T) {
	store := newFakeStore()
	store.memberships[[2]int64{1, 10}] = models.RoleOwner
	store.users[20] = models.User{ID: 20}
	svc := New(store, &fakeEmail{})

	err := svc.Invite(context.Background(), 10, 1, InviteInput{InviteeID: 20, Role: models.RoleOwner})
	require.ErrorIs(t, err, models.ErrInvalidInput)
}

func TestInvite_InviteeNotFound(t *testing.T) {
	store := newFakeStore()
	store.memberships[[2]int64{1, 10}] = models.RoleOwner
	svc := New(store, &fakeEmail{})

	err := svc.Invite(context.Background(), 10, 1, InviteInput{InviteeID: 777})
	require.ErrorIs(t, err, models.ErrNotFound)
}

func TestInvite_EmailFailureDoesNotRollback(t *testing.T) {
	store := newFakeStore()
	store.memberships[[2]int64{1, 10}] = models.RoleOwner
	store.users[20] = models.User{ID: 20}
	email := &fakeEmail{err: models.ErrEmailUnavailable}
	svc := New(store, email)

	// Сбой отправки письма не должен ронять приглашение — членство уже добавлено.
	err := svc.Invite(context.Background(), 10, 1, InviteInput{InviteeID: 20})
	require.NoError(t, err)
	require.Len(t, store.added, 1)
}

func TestInvite_AlreadyMember(t *testing.T) {
	store := newFakeStore()
	store.memberships[[2]int64{1, 10}] = models.RoleOwner
	store.users[20] = models.User{ID: 20}
	store.addErr = models.ErrAlreadyExists
	svc := New(store, &fakeEmail{})

	err := svc.Invite(context.Background(), 10, 1, InviteInput{InviteeID: 20})
	require.ErrorIs(t, err, models.ErrAlreadyExists)
}

func TestInvite_ByEmail(t *testing.T) {
	store := newFakeStore()
	store.memberships[[2]int64{1, 10}] = models.RoleOwner
	store.usersByMail["invitee@x.com"] = models.User{ID: 30, Email: "invitee@x.com"}
	email := &fakeEmail{}
	svc := New(store, email)

	err := svc.Invite(context.Background(), 10, 1, InviteInput{InviteeEmail: "Invitee@X.com"})
	require.NoError(t, err)
	require.Len(t, store.added, 1)
	require.Equal(t, int64(30), store.added[0].userID)
}

// sanity: ошибки-обёртки корректно раскручиваются errors.Is.
func TestInvite_WrapsForbidden(t *testing.T) {
	store := newFakeStore()
	store.memberships[[2]int64{1, 10}] = models.RoleMember
	store.users[20] = models.User{ID: 20}
	svc := New(store, &fakeEmail{})

	err := svc.Invite(context.Background(), 10, 1, InviteInput{InviteeID: 20})
	require.True(t, errors.Is(err, models.ErrForbidden))
}
