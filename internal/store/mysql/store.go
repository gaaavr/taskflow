package mysql

import (
	"errors"

	"github.com/go-sql-driver/mysql"

	sq "github.com/Masterminds/squirrel"

	"github.com/gaaavr/taskflow/internal/metrics/observer"
	storage "github.com/gaaavr/taskflow/internal/storage/mysql"
)

const (
	clientName          = "mysql"
	mysqlDuplicateEntry = 1062
)

var qb = sq.StatementBuilder.PlaceholderFormat(sq.Question)

type Store struct {
	db      *storage.Storage
	metrics observer.Recorder
}

func New(db *storage.Storage, metrics observer.Recorder) *Store {
	return &Store{db: db, metrics: metrics}
}

func isDuplicate(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == mysqlDuplicateEntry
}
