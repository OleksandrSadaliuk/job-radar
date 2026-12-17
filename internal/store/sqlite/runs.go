package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

func (s *Store) StartRun(ctx context.Context, trigger string) (int64, error) {
	res, err := s.writer.ExecContext(ctx, `INSERT INTO runs (trigger, started_at) VALUES (?, ?)`,
		trigger, formatTime(time.Now()))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) FinishRun(ctx context.Context, r domain.Run) error {
	res, err := s.writer.ExecContext(ctx, `UPDATE runs SET finished_at = ?, fetched = ?, fresh = ?, filtered = ?,
		scored = ?, alerted = ?, errors = ? WHERE id = ?`,
		formatTime(r.FinishedAt), r.Fetched, r.Fresh, r.Filtered, r.Scored, r.Alerted, encodeList(r.Errors), r.ID)
	if err != nil {
		return err
	}
	return expectOneRow(res)
}

func (s *Store) ListRuns(ctx context.Context, limit int) ([]domain.Run, error) {
	if limit <= 0 {
		limit = -1
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT id, trigger, started_at, finished_at, fetched, fresh, filtered,
		scored, alerted, errors FROM runs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Run{}
	for rows.Next() {
		var (
			r             domain.Run
			started, errs string
			finished      sql.NullString
		)
		if err := rows.Scan(&r.ID, &r.Trigger, &started, &finished, &r.Fetched, &r.Fresh, &r.Filtered,
			&r.Scored, &r.Alerted, &errs); err != nil {
			return nil, err
		}
		if r.StartedAt, err = parseTime(started); err != nil {
			return nil, err
		}
		if r.FinishedAt, err = parseNullTime(finished); err != nil {
			return nil, err
		}
		if r.Errors, err = decodeList(errs); err != nil {
			return nil, fmt.Errorf("run %d: %w", r.ID, err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) LastSourceRun(ctx context.Context, source string) (time.Time, error) {
	var at string
	err := s.reader.QueryRowContext(ctx, `SELECT last_at FROM source_runs WHERE source = ?`, source).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return parseTime(at)
}

func (s *Store) MarkSourceRun(ctx context.Context, source string, at time.Time) error {
	_, err := s.writer.ExecContext(ctx, `INSERT INTO source_runs (source, last_at) VALUES (?, ?)
		ON CONFLICT (source) DO UPDATE SET last_at = excluded.last_at`, source, formatTime(at))
	return err
}
