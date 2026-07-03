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

const usersTable = "users"

var userColumns = []string{"id", "email", "password_hash", "name", "created_at"}

func (s *Store) CreateUser(ctx context.Context, u models.User) (id int64, err error) {
	defer observer.Observe(s.metrics, clientName, "CreateUser", time.Now(), &err)

	query, args, err := qb.Insert(usersTable).
		Columns("email", "password_hash", "name").
		Values(u.Email, u.PasswordHash, u.Name).
		ToSql()
	if err != nil {
		return 0, fmt.Errorf("[users] build insert: %w", err)
	}

	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		if isDuplicate(err) {
			return 0, models.ErrAlreadyExists
		}
		return 0, fmt.Errorf("[users] insert: %w", err)
	}

	id, err = res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("[users] last insert id: %w", err)
	}

	return id, nil
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (u models.User, err error) {
	defer observer.Observe(s.metrics, clientName, "GetUserByEmail", time.Now(), &err)

	query, args, err := qb.Select(userColumns...).
		From(usersTable).
		Where(sq.Eq{"email": email}).
		ToSql()
	if err != nil {
		return u, fmt.Errorf("[users] build select: %w", err)
	}

	if err = s.db.QueryRowxContext(ctx, query, args...).StructScan(&u); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return u, models.ErrNotFound
		}
		return u, fmt.Errorf("[users] select: %w", err)
	}

	return u, nil
}

func (s *Store) UserExists(ctx context.Context, id int64) (exists bool, err error) {
	defer observer.Observe(s.metrics, clientName, "UserExists", time.Now(), &err)

	query, args, err := qb.Select("1").
		From(usersTable).
		Where(sq.Eq{"id": id}).
		Limit(1).
		ToSql()
	if err != nil {
		return false, fmt.Errorf("[users] build exists: %w", err)
	}

	var one int
	err = s.db.QueryRowxContext(ctx, query, args...).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("[users] exists: %w", err)
	default:
		return true, nil
	}
}
