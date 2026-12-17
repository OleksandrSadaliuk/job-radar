package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const upsertJobSQL = `
INSERT INTO jobs (id, source, external_id, dedupe_key, url, title, company, location, remote, salary, tags,
	description, search_text, posted_at, fetched_at, state, state_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
	source = excluded.source, external_id = excluded.external_id, dedupe_key = excluded.dedupe_key,
	url = excluded.url, title = excluded.title, company = excluded.company, location = excluded.location,
	remote = excluded.remote, salary = excluded.salary, tags = excluded.tags, description = excluded.description,
	search_text = excluded.search_text, posted_at = excluded.posted_at, fetched_at = excluded.fetched_at`

const jobViewSelect = `
SELECT j.id, j.source, j.external_id, j.url, j.title, j.company, j.location, j.remote, j.salary, j.tags,
	j.description, j.posted_at, j.fetched_at, j.state,
	s.job_id, s.content_hash, s.profile_hash, s.model, s.prompt_version, s.value, s.verdict,
	s.reasons, s.matched, s.missing, s.tokens_in, s.tokens_out, s.scored_at
FROM jobs j
LEFT JOIN latest_scores ls ON ls.job_id = j.id
LEFT JOIN scores s ON s.id = ls.score_id`

func (s *Store) UpsertJobs(ctx context.Context, jobs []domain.Job) ([]domain.Job, error) {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	now := formatTime(time.Now())
	var fresh []domain.Job
	for _, j := range jobs {
		key := domain.DedupeKey(j)
		var known int
		err := tx.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM jobs WHERE id = ?) OR EXISTS (SELECT 1 FROM jobs WHERE dedupe_key = ?)`,
			j.ID, key).Scan(&known)
		if err != nil {
			return nil, fmt.Errorf("check job %s: %w", j.ID, err)
		}
		if known == 0 {
			fresh = append(fresh, j)
		}
		salary, err := encodeSalary(j.Salary)
		if err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, upsertJobSQL,
			j.ID, j.Source, j.ExternalID, key, j.URL, j.Title, j.Company, j.Location, string(j.Remote), salary,
			encodeList(j.Tags), j.Description, searchText(j), formatTime(j.PostedAt), formatTime(j.FetchedAt),
			string(domain.StateNew), now)
		if err != nil {
			return nil, fmt.Errorf("upsert job %s: %w", j.ID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return fresh, nil
}

func searchText(j domain.Job) string {
	return strings.ToLower(j.Title + "\n" + j.Company + "\n" + j.Description)
}

func encodeSalary(sal *domain.Salary) (any, error) {
	if sal == nil {
		return nil, nil
	}
	b, err := json.Marshal(sal)
	if err != nil {
		return nil, fmt.Errorf("encode salary: %w", err)
	}
	return string(b), nil
}

func (s *Store) GetJob(ctx context.Context, id string) (domain.JobView, error) {
	rows, err := s.reader.QueryContext(ctx, jobViewSelect+" WHERE j.id = ?", id)
	if err != nil {
		return domain.JobView{}, err
	}
	views, err := scanJobViews(rows)
	if err != nil {
		return domain.JobView{}, err
	}
	if len(views) == 0 {
		return domain.JobView{}, domain.ErrNotFound
	}
	return views[0], nil
}

func (s *Store) ListJobs(ctx context.Context, f domain.JobFilter) ([]domain.JobView, error) {
	var where []string
	var args []any
	if len(f.States) > 0 {
		where = append(where, "j.state IN ("+placeholders(len(f.States))+")")
		for _, st := range f.States {
			args = append(args, string(st))
		}
	}
	if f.MinScore > 0 {
		where = append(where, "ls.value >= ?")
		args = append(args, f.MinScore)
	}
	if f.Source != "" {
		where = append(where, "j.source = ? COLLATE NOCASE")
		args = append(args, f.Source)
	}
	if f.Text != "" {
		where = append(where, "instr(j.search_text, ?) > 0")
		args = append(args, strings.ToLower(f.Text))
	}
	var q strings.Builder
	q.WriteString(jobViewSelect)
	if len(where) > 0 {
		q.WriteString(" WHERE " + strings.Join(where, " AND "))
	}
	if f.Sort == domain.SortScore {
		q.WriteString(" ORDER BY coalesce(ls.value, -1) DESC, j.posted_at DESC, j.id")
	} else {
		q.WriteString(" ORDER BY j.posted_at DESC, j.id")
	}
	limit := -1
	if f.Limit > 0 {
		limit = f.Limit
	}
	q.WriteString(" LIMIT ? OFFSET ?")
	args = append(args, limit, max(f.Offset, 0))
	rows, err := s.reader.QueryContext(ctx, q.String(), args...)
	if err != nil {
		return nil, err
	}
	return scanJobViews(rows)
}

func (s *Store) SetState(ctx context.Context, id string, state domain.JobState) error {
	res, err := s.writer.ExecContext(ctx, `UPDATE jobs SET state = ?, state_at = ? WHERE id = ?`,
		string(state), formatTime(time.Now()), id)
	if err != nil {
		return err
	}
	return expectOneRow(res)
}

func expectOneRow(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

type nullableScore struct {
	jobID, contentHash, profileHash, model, promptVersion, verdict sql.NullString
	reasons, matched, missing, scoredAt                            sql.NullString
	value, tokensIn, tokensOut                                     sql.NullInt64
}

func (n nullableScore) score() (*domain.Score, error) {
	if !n.jobID.Valid {
		return nil, nil
	}
	sc := domain.Score{
		JobID: n.jobID.String,
		Key: domain.ScoreKey{
			ContentHash: n.contentHash.String, ProfileHash: n.profileHash.String,
			Model: n.model.String, PromptVersion: n.promptVersion.String,
		},
		Value:     int(n.value.Int64),
		Verdict:   domain.Verdict(n.verdict.String),
		TokensIn:  int(n.tokensIn.Int64),
		TokensOut: int(n.tokensOut.Int64),
	}
	var err error
	if sc.Reasons, err = decodeList(n.reasons.String); err != nil {
		return nil, err
	}
	if sc.Matched, err = decodeList(n.matched.String); err != nil {
		return nil, err
	}
	if sc.Missing, err = decodeList(n.missing.String); err != nil {
		return nil, err
	}
	if sc.ScoredAt, err = parseTime(n.scoredAt.String); err != nil {
		return nil, err
	}
	return &sc, nil
}

func scanJobViews(rows *sql.Rows) ([]domain.JobView, error) {
	defer func() { _ = rows.Close() }()
	var out []domain.JobView
	for rows.Next() {
		var (
			v                             domain.JobView
			remote, tags, posted, fetched string
			state                         string
			salary                        sql.NullString
			ns                            nullableScore
		)
		err := rows.Scan(&v.Job.ID, &v.Job.Source, &v.Job.ExternalID, &v.Job.URL, &v.Job.Title, &v.Job.Company,
			&v.Job.Location, &remote, &salary, &tags, &v.Job.Description, &posted, &fetched, &state,
			&ns.jobID, &ns.contentHash, &ns.profileHash, &ns.model, &ns.promptVersion, &ns.value, &ns.verdict,
			&ns.reasons, &ns.matched, &ns.missing, &ns.tokensIn, &ns.tokensOut, &ns.scoredAt)
		if err != nil {
			return nil, err
		}
		v.Job.Remote = domain.RemoteMode(remote)
		v.State = domain.JobState(state)
		if salary.Valid {
			var sal domain.Salary
			if err := json.Unmarshal([]byte(salary.String), &sal); err != nil {
				return nil, fmt.Errorf("decode salary of %s: %w", v.Job.ID, err)
			}
			v.Job.Salary = &sal
		}
		if v.Job.Tags, err = decodeList(tags); err != nil {
			return nil, err
		}
		if v.Job.PostedAt, err = parseTime(posted); err != nil {
			return nil, err
		}
		if v.Job.FetchedAt, err = parseTime(fetched); err != nil {
			return nil, err
		}
		if v.Score, err = ns.score(); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
