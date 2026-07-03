package task

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gaaavr/taskflow/internal/models"
)

// fakeCache — ин-мемори реализация CacheClient.
type fakeCache struct {
	mu   sync.Mutex
	data map[string][]byte
}

func newFakeCache() *fakeCache { return &fakeCache{data: map[string][]byte{}} }

func (f *fakeCache) Get(_ context.Context, key string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.data[key]
	if !ok {
		return nil, nil
	}
	return v, nil
}

func (f *fakeCache) Set(_ context.Context, key string, value []byte, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data[key] = value
	return nil
}

func (f *fakeCache) Incr(_ context.Context, key string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	// Простейший инкремент строкового счётчика.
	var cur int64
	if v, ok := f.data[key]; ok {
		for _, b := range v {
			cur = cur*10 + int64(b-'0')
		}
	}
	cur++
	f.data[key] = []byte(itoaCache(cur))
	return cur, nil
}

func itoaCache(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf []byte
	for v > 0 {
		buf = append([]byte{byte('0' + v%10)}, buf...)
		v /= 10
	}
	return string(buf)
}

func newSvcWithCache(store *fakeStore, c CacheClient) *Service {
	return New(Deps{Store: store, Cache: c, CacheTTL: 5 * time.Minute})
}

// Второй List того же фильтра обслуживается из кеша: store.ListTasks не вызывается.
func TestList_UsesCache(t *testing.T) {
	store := newFakeStore()
	store.addMember(1, 10, models.RoleMember)
	cache := newFakeCache()
	svc := newSvcWithCache(store, cache)

	_, _ = svc.Create(context.Background(), 10, CreateInput{TeamID: 1, Title: "a"})

	f := models.TaskFilter{TeamID: 1}
	first, err := svc.List(context.Background(), 10, f)
	require.NoError(t, err)
	require.Len(t, first, 1)

	// Удаляем задачу из store напрямую, минуя сервис — кеш об этом «не знает».
	delete(store.tasks, first[0].ID)

	second, err := svc.List(context.Background(), 10, f)
	require.NoError(t, err)
	require.Len(t, second, 1, "второй List должен прийти из кеша")
}

// После Update версия команды растёт → кеш инвалидируется и List идёт в store.
func TestList_InvalidatedOnUpdate(t *testing.T) {
	store := newFakeStore()
	store.addMember(1, 10, models.RoleOwner)
	cache := newFakeCache()
	svc := newSvcWithCache(store, cache)

	created, _ := svc.Create(context.Background(), 10, CreateInput{TeamID: 1, Title: "a"})

	f := models.TaskFilter{TeamID: 1}
	_, err := svc.List(context.Background(), 10, f) // прогреваем кеш
	require.NoError(t, err)

	_, err = svc.Update(context.Background(), 10, created.ID, UpdateInput{Title: ptrStr("b")})
	require.NoError(t, err)

	got, err := svc.List(context.Background(), 10, f)
	require.NoError(t, err)
	require.Equal(t, "b", got[0].Title, "после инвалидации List отдаёт свежие данные")
}
