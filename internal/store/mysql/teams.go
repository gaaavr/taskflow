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

const (
	teamsTable       = "teams"
	teamMembersTable = "team_members"
)

func (s *Store) CreateTeamWithOwner(ctx context.Context, name string, ownerID int64) (teamID int64, err error) {
	defer observer.Observe(s.metrics, clientName, "CreateTeamWithOwner", time.Now(), &err)

	tx, err := s.db.BeginTxx(ctx)
	if err != nil {
		return 0, fmt.Errorf("[teams] begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	teamQuery, teamArgs, err := qb.Insert(teamsTable).
		Columns("name", "created_by").
		Values(name, ownerID).
		ToSql()
	if err != nil {
		return 0, fmt.Errorf("[teams] build insert: %w", err)
	}

	res, err := tx.ExecContext(ctx, teamQuery, teamArgs...)
	if err != nil {
		return 0, fmt.Errorf("[teams] insert: %w", err)
	}

	teamID, err = res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("[teams] last insert id: %w", err)
	}

	memberQuery, memberArgs, err := qb.Insert(teamMembersTable).
		Columns("team_id", "user_id", "role").
		Values(teamID, ownerID, models.RoleOwner).
		ToSql()
	if err != nil {
		return 0, fmt.Errorf("[team_members] build insert: %w", err)
	}

	if _, err = tx.ExecContext(ctx, memberQuery, memberArgs...); err != nil {
		return 0, fmt.Errorf("[team_members] insert owner: %w", err)
	}

	if err = tx.Commit(); err != nil {
		return 0, fmt.Errorf("[teams] commit: %w", err)
	}

	return teamID, nil
}

func (s *Store) ListTeamsByUser(ctx context.Context, userID int64) (teams []models.Team, err error) {
	defer observer.Observe(s.metrics, clientName, "ListTeamsByUser", time.Now(), &err)

	query, args, err := qb.Select("t.id", "t.name", "t.created_by", "t.created_at").
		From(teamsTable + " t").
		Join(teamMembersTable + " tm ON tm.team_id = t.id").
		Where(sq.Eq{"tm.user_id": userID}).
		OrderBy("t.created_at DESC").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("[teams] build list: %w", err)
	}

	rows, err := s.db.QueryxContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("[teams] list: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var t models.Team
		if err = rows.StructScan(&t); err != nil {
			return nil, fmt.Errorf("[teams] scan: %w", err)
		}
		teams = append(teams, t)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("[teams] rows: %w", err)
	}

	return teams, nil
}

func (s *Store) GetMembership(ctx context.Context, teamID, userID int64) (role models.Role, err error) {
	defer observer.Observe(s.metrics, clientName, "GetMembership", time.Now(), &err)

	query, args, err := qb.Select("role").
		From(teamMembersTable).
		Where(sq.Eq{"team_id": teamID, "user_id": userID}).
		ToSql()
	if err != nil {
		return "", fmt.Errorf("[team_members] build select: %w", err)
	}

	if err = s.db.QueryRowxContext(ctx, query, args...).Scan(&role); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", models.ErrNotTeamMember
		}
		return "", fmt.Errorf("[team_members] select: %w", err)
	}

	return role, nil
}

func (s *Store) AddMember(ctx context.Context, teamID, userID int64, role models.Role) (err error) {
	defer observer.Observe(s.metrics, clientName, "AddMember", time.Now(), &err)

	query, args, err := qb.Insert(teamMembersTable).
		Columns("team_id", "user_id", "role").
		Values(teamID, userID, role).
		ToSql()
	if err != nil {
		return fmt.Errorf("[team_members] build insert: %w", err)
	}

	if _, err = s.db.ExecContext(ctx, query, args...); err != nil {
		if isDuplicate(err) {
			return models.ErrAlreadyExists
		}
		return fmt.Errorf("[team_members] insert: %w", err)
	}

	return nil
}

func (s *Store) TeamExists(ctx context.Context, teamID int64) (exists bool, err error) {
	defer observer.Observe(s.metrics, clientName, "TeamExists", time.Now(), &err)

	query, args, err := qb.Select("1").From(teamsTable).Where(sq.Eq{"id": teamID}).Limit(1).ToSql()
	if err != nil {
		return false, fmt.Errorf("[teams] build exists: %w", err)
	}

	var one int
	err = s.db.QueryRowxContext(ctx, query, args...).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("[teams] exists: %w", err)
	default:
		return true, nil
	}
}
