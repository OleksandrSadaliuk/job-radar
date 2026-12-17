package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const saveScoreSQL = `
INSERT INTO scores (job_id, content_hash, profile_hash, model, prompt_version, value, verdict,
	reasons, matched, missing, tokens_in, tokens_out, scored_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (job_id, content_hash, profile_hash, model, prompt_version) DO UPDATE SET
	value = excluded.value, verdict = excluded.verdict, reasons = excluded.reasons, matched = excluded.matched,
	missing = excluded.missing, tokens_in = excluded.tokens_in, tokens_out = excluded.tokens_out,
	scored_at = excluded.scored_at`

const refreshLatestSQL = `
INSERT INTO latest_scores (job_id, score_id, value)
SELECT job_id, id, value FROM scores WHERE job_id = ? ORDER BY scored_at DESC, id DESC LIMIT 1
ON CONFLICT (job_id) DO UPDATE SET score_id = excluded.score_id, value = excluded.value`

const cachedScoreSQL = `
SELECT job_id, content_hash, profile_hash, model, prompt_version, value, verdict,
	reasons, matched, missing, tokens_in, tokens_out, scored_at
FROM scores
WHERE content_hash = ? AND profile_hash = ? AND model = ? AND prompt_version = ?
ORDER BY scored_at DESC, id DESC LIMIT 1`

func (s *Store) SaveScore(ctx context.Context, sc domain.Score) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, saveScoreSQL,
		sc.JobID, sc.Key.ContentHash, sc.Key.ProfileHash, sc.Key.Model, sc.Key.PromptVersion, sc.Value,
		string(sc.Verdict), encodeList(sc.Reasons), encodeList(sc.Matched), encodeList(sc.Missing),
		sc.TokensIn, sc.TokensOut, formatTime(sc.ScoredAt))
	if err != nil {
		return fmt.Errorf("save score for %s: %w", sc.JobID, err)
	}
	if _, err := tx.ExecContext(ctx, refreshLatestSQL, sc.JobID); err != nil {
		return fmt.Errorf("refresh latest score for %s: %w", sc.JobID, err)
	}
	return tx.Commit()
}

func (s *Store) CachedScore(ctx context.Context, k domain.ScoreKey) (domain.Score, bool, error) {
	var ns nullableScore
	err := s.reader.QueryRowContext(ctx, cachedScoreSQL, k.ContentHash, k.ProfileHash, k.Model, k.PromptVersion).Scan(
		&ns.jobID, &ns.contentHash, &ns.profileHash, &ns.model, &ns.promptVersion, &ns.value, &ns.verdict,
		&ns.reasons, &ns.matched, &ns.missing, &ns.tokensIn, &ns.tokensOut, &ns.scoredAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Score{}, false, nil
	}
	if err != nil {
		return domain.Score{}, false, err
	}
	sc, err := ns.score()
	if err != nil {
		return domain.Score{}, false, err
	}
	return *sc, true, nil
}

func (s *Store) ScoresSince(ctx context.Context, t time.Time) (int, error) {
	var n int
	err := s.reader.QueryRowContext(ctx, `SELECT count(*) FROM scores WHERE scored_at >= ? AND model <> ?`,
		formatTime(t), domain.PrefilterModel).Scan(&n)
	return n, err
}
