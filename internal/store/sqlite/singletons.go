package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

func (s *Store) GetProfile(ctx context.Context) (domain.Profile, error) {
	var p domain.Profile
	found, err := s.readSingleton(ctx, "profile", &p)
	if err != nil {
		return domain.Profile{}, err
	}
	if !found {
		return domain.Profile{}, domain.ErrNotFound
	}
	return p, nil
}

func (s *Store) SaveProfile(ctx context.Context, p domain.Profile) error {
	return writeSingleton(ctx, s.writer, "profile", p)
}

func (s *Store) GetSettings(ctx context.Context) (domain.Settings, error) {
	st := domain.DefaultSettings()
	if _, err := s.readSingleton(ctx, "settings", &st); err != nil {
		return domain.Settings{}, err
	}
	return st, nil
}

func (s *Store) SaveSettings(ctx context.Context, st domain.Settings) error {
	return writeSingleton(ctx, s.writer, "settings", st)
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func (s *Store) readSingleton(ctx context.Context, table string, dst any) (bool, error) {
	var data string
	err := s.reader.QueryRowContext(ctx, "SELECT data FROM "+table+" WHERE id = 1").Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal([]byte(data), dst); err != nil {
		return false, fmt.Errorf("decode %s: %w", table, err)
	}
	return true, nil
}

func writeSingleton(ctx context.Context, db execer, table string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode %s: %w", table, err)
	}
	_, err = db.ExecContext(ctx, "INSERT INTO "+table+" (id, data) VALUES (1, ?) "+
		"ON CONFLICT (id) DO UPDATE SET data = excluded.data", string(data))
	return err
}
