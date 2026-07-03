package task

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/gaaavr/taskflow/internal/models"
)

type Duration = time.Duration

// CacheClient — контракт кеша (реализуется store/redis.Redis).
type CacheClient interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Incr(ctx context.Context, key string) (int64, error)
}

// cache — версионированный кеш списков задач по командам. Ключ данных содержит
// «версию» команды; при изменениях версия инкрементится, делая прежние ключи
// недостижимыми (истекут по TTL), — инвалидация без SCAN.
type cache struct {
	client CacheClient
	ttl    time.Duration
}

func newCache(client CacheClient, ttl time.Duration) *cache {
	return &cache{client: client, ttl: ttl}
}

func versionKey(teamID int64) string {
	return fmt.Sprintf("tasks:ver:team:%d", teamID)
}

func dataKey(version int64, f models.TaskFilter) string {
	status := "all"
	if f.Status != nil {
		status = string(*f.Status)
	}
	assignee := "all"
	if f.AssigneeID != nil {
		assignee = strconv.FormatInt(*f.AssigneeID, 10)
	}
	return fmt.Sprintf("tasks:list:team:%d:v%d:st:%s:as:%s:l:%d:o:%d",
		f.TeamID, version, status, assignee, f.Limit, f.Offset)
}

func (c *cache) currentVersion(ctx context.Context, teamID int64) int64 {
	if c.client == nil {
		return 0
	}
	raw, err := c.client.Get(ctx, versionKey(teamID))
	if err != nil || len(raw) == 0 {
		return 0
	}
	v, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil {
		return 0
	}
	return v
}

func (c *cache) get(ctx context.Context, f models.TaskFilter) ([]models.Task, bool) {
	if c.client == nil {
		return nil, false
	}
	version := c.currentVersion(ctx, f.TeamID)
	raw, err := c.client.Get(ctx, dataKey(version, f))
	if err != nil || len(raw) == 0 {
		return nil, false
	}

	var tasks []models.Task
	if err := json.Unmarshal(raw, &tasks); err != nil {
		slog.Warn("failed to unmarshal cached tasks", "err", err)
		return nil, false
	}
	return tasks, true
}

func (c *cache) set(ctx context.Context, f models.TaskFilter, tasks []models.Task) {
	if c.client == nil {
		return
	}
	raw, err := json.Marshal(tasks)
	if err != nil {
		slog.Warn("failed to marshal tasks for cache", "err", err)
		return
	}
	version := c.currentVersion(ctx, f.TeamID)
	if err := c.client.Set(ctx, dataKey(version, f), raw, c.ttl); err != nil {
		slog.Warn("failed to set tasks cache", "err", err)
	}
}

func (c *cache) invalidate(ctx context.Context, teamID int64) {
	if c.client == nil {
		return
	}
	if _, err := c.client.Incr(ctx, versionKey(teamID)); err != nil {
		slog.Warn("failed to invalidate tasks cache", "team_id", teamID, "err", err)
	}
}
