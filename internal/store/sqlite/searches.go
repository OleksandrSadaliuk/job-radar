package sqlite

import (
	"context"
	"fmt"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

func (s *Store) ListSearches(ctx context.Context) ([]domain.Search, error) {
	rows, err := s.reader.QueryContext(ctx, `SELECT id, name, keywords, exclude, locations, remote_only, max_age_days,
		sources, enabled FROM searches ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Search{}
	for rows.Next() {
		var (
			sr                                    domain.Search
			keywords, exclude, locations, sources string
		)
		if err := rows.Scan(&sr.ID, &sr.Name, &keywords, &exclude, &locations, &sr.RemoteOnly, &sr.MaxAgeDays,
			&sources, &sr.Enabled); err != nil {
			return nil, err
		}
		lists := []struct {
			raw string
			dst *[]string
		}{{keywords, &sr.Keywords}, {exclude, &sr.Exclude}, {locations, &sr.Locations}, {sources, &sr.Sources}}
		for _, l := range lists {
			if *l.dst, err = decodeList(l.raw); err != nil {
				return nil, fmt.Errorf("search %d: %w", sr.ID, err)
			}
		}
		out = append(out, sr)
	}
	return out, rows.Err()
}

func (s *Store) SaveSearch(ctx context.Context, sr domain.Search) (int64, error) {
	if sr.ID == 0 {
		return insertSearch(ctx, s.writer, sr)
	}
	res, err := s.writer.ExecContext(ctx, `UPDATE searches SET name = ?, keywords = ?, exclude = ?, locations = ?,
		remote_only = ?, max_age_days = ?, sources = ?, enabled = ? WHERE id = ?`, append(searchArgs(sr), sr.ID)...)
	if err != nil {
		return 0, err
	}
	if err := expectOneRow(res); err != nil {
		return 0, err
	}
	return sr.ID, nil
}

func searchArgs(sr domain.Search) []any {
	return []any{sr.Name, encodeList(sr.Keywords), encodeList(sr.Exclude), encodeList(sr.Locations),
		boolInt(sr.RemoteOnly), sr.MaxAgeDays, encodeList(sr.Sources), boolInt(sr.Enabled)}
}

func insertSearch(ctx context.Context, db execer, sr domain.Search) (int64, error) {
	res, err := db.ExecContext(ctx, `INSERT INTO searches (name, keywords, exclude, locations, remote_only,
		max_age_days, sources, enabled) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, searchArgs(sr)...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DeleteSearch(ctx context.Context, id int64) error {
	_, err := s.writer.ExecContext(ctx, `DELETE FROM searches WHERE id = ?`, id)
	return err
}
