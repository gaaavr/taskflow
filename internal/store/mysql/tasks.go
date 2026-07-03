package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"

	"github.com/gaaavr/taskflow/internal/metrics/observer"
	"github.com/gaaavr/taskflow/internal/models"
)

const tasksTable = "tasks"

var taskColumns = []string{
	"id", "team_id", "title", "description", "status",
	"assignee_id", "created_by", "created_at", "updated_at",
}

func (s *Store) CreateTask(ctx context.Context, t models.Task) (id int64, err error) {
	defer observer.Observe(s.metrics, clientName, "CreateTask", time.Now(), &err)

	query, args, err := qb.Insert(tasksTable).
		Columns("team_id", "title", "description", "status", "assignee_id", "created_by").
		Values(t.TeamID, t.Title, t.Description, t.Status, t.AssigneeID, t.CreatedBy).
		ToSql()
	if err != nil {
		return 0, fmt.Errorf("[tasks] build insert: %w", err)
	}

	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, fmt.Errorf("[tasks] insert: %w", err)
	}

	id, err = res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("[tasks] last insert id: %w", err)
	}

	return id, nil
}

func (s *Store) GetTaskByID(ctx context.Context, id int64) (t models.Task, err error) {
	defer observer.Observe(s.metrics, clientName, "GetTaskByID", time.Now(), &err)

	query, args, err := qb.Select(taskColumns...).
		From(tasksTable).
		Where(sq.Eq{"id": id}).
		ToSql()
	if err != nil {
		return t, fmt.Errorf("[tasks] build select: %w", err)
	}

	if err = s.db.QueryRowxContext(ctx, query, args...).StructScan(&t); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return t, models.ErrNotFound
		}
		return t, fmt.Errorf("[tasks] select: %w", err)
	}

	return t, nil
}

func (s *Store) ListTasks(ctx context.Context, f models.TaskFilter) (tasks []models.Task, err error) {
	defer observer.Observe(s.metrics, clientName, "ListTasks", time.Now(), &err)

	query, args, err := buildListTasks(f)
	if err != nil {
		return nil, fmt.Errorf("[tasks] build list: %w", err)
	}

	rows, err := s.db.QueryxContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("[tasks] list: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var t models.Task
		if err = rows.StructScan(&t); err != nil {
			return nil, fmt.Errorf("[tasks] scan: %w", err)
		}
		tasks = append(tasks, t)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("[tasks] rows: %w", err)
	}

	return tasks, nil
}

func buildListTasks(f models.TaskFilter) (string, []interface{}, error) {
	q := qb.Select(taskColumns...).
		From(tasksTable).
		OrderBy("created_at DESC, id DESC")

	conds := sq.And{sq.Eq{"team_id": f.TeamID}}

	if f.Status != nil {
		conds = append(conds, sq.Eq{"status": *f.Status})
	}
	if f.AssigneeID != nil {
		conds = append(conds, sq.Eq{"assignee_id": *f.AssigneeID})
	}

	q = q.Where(conds)

	if f.Limit > 0 {
		q = q.Limit(f.Limit)
	}
	q = q.Offset(f.Offset)

	return q.ToSql()
}

// UpdateTaskWithHistory: апдейт задачи и запись аудита в одной транзакции.
func (s *Store) UpdateTaskWithHistory(ctx context.Context, t models.Task, history []models.TaskHistory) (err error) {
	defer observer.Observe(s.metrics, clientName, "UpdateTaskWithHistory", time.Now(), &err)

	updateQuery, updateArgs, err := qb.Update(tasksTable).
		Set("title", t.Title).
		Set("description", t.Description).
		Set("status", t.Status).
		Set("assignee_id", t.AssigneeID).
		Where(sq.Eq{"id": t.ID}).
		ToSql()
	if err != nil {
		return fmt.Errorf("[tasks] build update: %w", err)
	}

	tx, err := s.db.BeginTxx(ctx)
	if err != nil {
		return fmt.Errorf("[tasks] begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, updateQuery, updateArgs...)
	if err != nil {
		return fmt.Errorf("[tasks] update: %w", err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("[tasks] rows affected: %w", err)
	}
	if affected == 0 {
		return models.ErrNotFound
	}

	for _, h := range history {
		hQuery, hArgs, buildErr := qb.Insert(taskHistoryTable).
			Columns("task_id", "changed_by", "field_name", "old_value", "new_value").
			Values(h.TaskID, h.ChangedBy, h.FieldName, h.OldValue, h.NewValue).
			ToSql()
		if buildErr != nil {
			return fmt.Errorf("[task_history] build insert: %w", buildErr)
		}
		if _, err = tx.ExecContext(ctx, hQuery, hArgs...); err != nil {
			return fmt.Errorf("[task_history] insert: %w", err)
		}
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("[tasks] commit: %w", err)
	}

	return nil
}
