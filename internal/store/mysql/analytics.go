package mysql

import (
	"context"
	"fmt"
	"time"

	"github.com/gaaavr/taskflow/internal/metrics/observer"
	"github.com/gaaavr/taskflow/internal/models"
)

// Для каждой команды: участники и число задач done за последние 7 дней.
// LEFT JOIN, чтобы команды без задач тоже попадали в выборку.
func (s *Store) GetTeamStats(ctx context.Context) (stats []models.TeamStats, err error) {
	defer observer.Observe(s.metrics, clientName, "GetTeamStats", time.Now(), &err)

	query, args, err := qb.
		Select(
			"t.id AS team_id",
			"t.name AS team_name",
			"COUNT(DISTINCT tm.user_id) AS member_count",
			"COUNT(DISTINCT CASE "+
				"WHEN tsk.status = ? AND tsk.updated_at >= (NOW() - INTERVAL 7 DAY) "+
				"THEN tsk.id END) AS done_last_7d",
		).
		From(teamsTable+" t").
		LeftJoin(teamMembersTable+" tm ON tm.team_id = t.id").
		LeftJoin(tasksTable+" tsk ON tsk.team_id = t.id").
		GroupBy("t.id", "t.name").
		OrderBy("done_last_7d DESC, member_count DESC").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("[analytics] build team stats: %w", err)
	}

	// squirrel не собирает args из Select — плейсхолдер статуса из CASE добавляем сами.
	args = append([]interface{}{models.StatusDone}, args...)

	rows, err := s.db.QueryxContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("[analytics] team stats: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var st models.TeamStats
		if err = rows.StructScan(&st); err != nil {
			return nil, fmt.Errorf("[analytics] scan team stats: %w", err)
		}
		stats = append(stats, st)
	}

	return stats, rows.Err()
}

// Топ-N создателей задач в каждой команде за последний месяц.
// ROW_NUMBER() нумерует внутри команды, внешняя обёртка отсекает rnk <= N.
func (s *Store) GetTopCreators(ctx context.Context, topN uint64) (res []models.TopCreator, err error) {
	defer observer.Observe(s.metrics, clientName, "GetTopCreators", time.Now(), &err)

	inner := qb.
		Select(
			"tsk.team_id",
			"tm_team.name AS team_name",
			"tsk.created_by AS user_id",
			"u.name AS user_name",
			"COUNT(*) AS created_tasks",
			"ROW_NUMBER() OVER ("+
				"PARTITION BY tsk.team_id ORDER BY COUNT(*) DESC, tsk.created_by ASC) AS rnk",
		).
		From(tasksTable+" tsk").
		Join(usersTable+" u ON u.id = tsk.created_by").
		Join(teamsTable+" tm_team ON tm_team.id = tsk.team_id").
		Where("tsk.created_at >= (NOW() - INTERVAL 1 MONTH)").
		GroupBy("tsk.team_id", "tm_team.name", "tsk.created_by", "u.name")

	innerSQL, innerArgs, err := inner.ToSql()
	if err != nil {
		return nil, fmt.Errorf("[analytics] build top creators inner: %w", err)
	}

	// squirrel не умеет заворачивать готовый SQL в подзапрос — обёртку пишем руками.
	finalSQL := fmt.Sprintf(
		"SELECT team_id, team_name, user_id, user_name, created_tasks, rnk "+
			"FROM (%s) ranked WHERE rnk <= ? ORDER BY team_id ASC, rnk ASC",
		innerSQL,
	)
	finalArgs := append(innerArgs, topN)

	rows, err := s.db.QueryxContext(ctx, finalSQL, finalArgs...)
	if err != nil {
		return nil, fmt.Errorf("[analytics] top creators: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var tc models.TopCreator
		if err = rows.StructScan(&tc); err != nil {
			return nil, fmt.Errorf("[analytics] scan top creators: %w", err)
		}
		res = append(res, tc)
	}

	return res, rows.Err()
}

// Задачи, где assignee задан, но не состоит в команде задачи.
func (s *Store) GetIntegrityIssues(ctx context.Context) (issues []models.IntegrityIssue, err error) {
	defer observer.Observe(s.metrics, clientName, "GetIntegrityIssues", time.Now(), &err)

	query, args, err := qb.
		Select(
			"tsk.id AS task_id",
			"tsk.title AS task_title",
			"tsk.team_id AS team_id",
			"tsk.assignee_id AS assignee_id",
		).
		From(tasksTable + " tsk").
		Where("tsk.assignee_id IS NOT NULL").
		Where(
			"NOT EXISTS (SELECT 1 FROM " + teamMembersTable + " tm " +
				"WHERE tm.team_id = tsk.team_id AND tm.user_id = tsk.assignee_id)",
		).
		OrderBy("tsk.team_id ASC, tsk.id ASC").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("[analytics] build integrity: %w", err)
	}

	rows, err := s.db.QueryxContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("[analytics] integrity: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var iss models.IntegrityIssue
		if err = rows.StructScan(&iss); err != nil {
			return nil, fmt.Errorf("[analytics] scan integrity: %w", err)
		}
		issues = append(issues, iss)
	}

	return issues, rows.Err()
}
