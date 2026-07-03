package auth

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gaaavr/taskflow/internal/models"
	"github.com/gaaavr/taskflow/internal/password"
)

// fakeUserStore — ин-мемори реализация userStore для тестов.
type fakeUserStore struct {
	byEmail   map[string]models.User
	nextID    int64
	createErr error
}

func newFakeUserStore() *fakeUserStore {
	return &fakeUserStore{byEmail: map[string]models.User{}, nextID: 1}
}

func (f *fakeUserStore) CreateUser(_ context.Context, u models.User) (int64, error) {
	if f.createErr != nil {
		return 0, f.createErr
	}
	if _, ok := f.byEmail[u.Email]; ok {
		return 0, models.ErrAlreadyExists
	}
	u.ID = f.nextID
	f.nextID++
	f.byEmail[u.Email] = u
	return u.ID, nil
}

func (f *fakeUserStore) GetUserByEmail(_ context.Context, email string) (models.User, error) {
	u, ok := f.byEmail[email]
	if !ok {
		return models.User{}, models.ErrNotFound
	}
	return u, nil
}

// fakeTokens возвращает предсказуемый токен.
type fakeTokens struct{ lastUser int64 }

func (f *fakeTokens) Generate(userID int64, _ time.Time) (string, error) {
	f.lastUser = userID
	return "token-for-user", nil
}

func TestRegister_OK(t *testing.T) {
	store := newFakeUserStore()
	tokens := &fakeTokens{}
	svc := New(store, tokens)

	token, err := svc.Register(context.Background(), "User@Example.com ", "secret1", "Vova")
	require.NoError(t, err)
	require.Equal(t, "token-for-user", token)

	// email нормализуется в нижний регистр и без пробелов.
	u, err := store.GetUserByEmail(context.Background(), "user@example.com")
	require.NoError(t, err)
	require.Equal(t, "Vova", u.Name)
	require.True(t, password.Verify(u.PasswordHash, "secret1"))
	require.Equal(t, u.ID, tokens.lastUser)
}

func TestRegister_Validation(t *testing.T) {
	svc := New(newFakeUserStore(), &fakeTokens{})

	cases := map[string]struct{ email, pass, name string }{
		"bad email":  {"no-at", "secret1", "n"},
		"short pass": {"a@b.c", "123", "n"},
		"empty name": {"a@b.c", "secret1", "  "},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := svc.Register(context.Background(), tc.email, tc.pass, tc.name)
			require.ErrorIs(t, err, models.ErrInvalidInput)
		})
	}
}

func TestRegister_Duplicate(t *testing.T) {
	store := newFakeUserStore()
	svc := New(store, &fakeTokens{})

	_, err := svc.Register(context.Background(), "a@b.c", "secret1", "n")
	require.NoError(t, err)

	_, err = svc.Register(context.Background(), "a@b.c", "secret1", "n")
	require.ErrorIs(t, err, models.ErrAlreadyExists)
}

func TestLogin_OK(t *testing.T) {
	store := newFakeUserStore()
	svc := New(store, &fakeTokens{})

	_, err := svc.Register(context.Background(), "a@b.c", "secret1", "n")
	require.NoError(t, err)

	token, err := svc.Login(context.Background(), "A@b.c", "secret1")
	require.NoError(t, err)
	require.Equal(t, "token-for-user", token)
}

func TestLogin_WrongPassword(t *testing.T) {
	store := newFakeUserStore()
	svc := New(store, &fakeTokens{})
	_, _ = svc.Register(context.Background(), "a@b.c", "secret1", "n")

	_, err := svc.Login(context.Background(), "a@b.c", "nope")
	require.ErrorIs(t, err, models.ErrInvalidCreds)
}

func TestLogin_UnknownUser(t *testing.T) {
	svc := New(newFakeUserStore(), &fakeTokens{})
	_, err := svc.Login(context.Background(), "ghost@b.c", "secret1")
	require.ErrorIs(t, err, models.ErrInvalidCreds)
}
