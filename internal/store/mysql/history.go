package mysql

import (
	"context"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"

	"github.com/gaaavr/taskflow/internal/metrics/observer"
	"github.com/gaaavr/taskflow/internal/models"
)

const taskHistoryTable = "task_history"

var historyColumns = []string{
	"id", "task_id", "changed_by", "field_name", "old_value", "new_value", "changed_at",
}

func (s *Store) GetTaskHistory(ctx context.Context, taskID int64) (items []models.TaskHistory, err error) {
	defer observer.Observe(s.metrics, clientName, "GetTaskHistory", time.Now(), &err)

	query, args, err := qb.Select(historyColumns...).
		From(taskHistoryTable).
		Where(sq.Eq{"task_id": taskID}).
		OrderBy("changed_at DESC, id DESC").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("[task_history] build select: %w", err)
	}

	rows, err := s.db.QueryxContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("[task_history] select: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var h models.TaskHistory
		if err = rows.StructScan(&h); err != nil {
			return nil, fmt.Errorf("[task_history] scan: %w", err)
		}
		items = append(items, h)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("[task_history] rows: %w", err)
	}

	return items, nil
}
