package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"

	msqlite "modernc.org/sqlite"
)

const readerPoolSize = 4

type Store struct {
	writer *sql.DB
	reader *sql.DB
}

func Open(ctx context.Context, path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve db path: %w", err)
	}
	writer, err := openDB(ctx, dsn(abs, false), 1)
	if err != nil {
		return nil, fmt.Errorf("open writer: %w", err)
	}
	if _, err := migrate(ctx, writer, migrationFiles); err != nil {
		return nil, errors.Join(fmt.Errorf("migrate: %w", err), writer.Close())
	}
	reader, err := openDB(ctx, dsn(abs, true), readerPoolSize)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open reader: %w", err), writer.Close())
	}
	return &Store{writer: writer, reader: reader}, nil
}

func dsn(path string, readOnly bool) string {
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "synchronous(NORMAL)")
	if readOnly {
		q.Add("_pragma", "query_only(1)")
	} else {
		q.Add("_pragma", "journal_mode(WAL)")
		q.Set("_txlock", "immediate")
	}
	return "file:" + filepath.ToSlash(path) + "?" + q.Encode()
}

func openDB(ctx context.Context, dsn string, conns int) (*sql.DB, error) {
	connector, err := msqlite.NewConnector(dsn)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(conns)
	db.SetMaxIdleConns(conns)
	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

func (s *Store) Close() error {
	return errors.Join(s.reader.Close(), s.writer.Close())
}
