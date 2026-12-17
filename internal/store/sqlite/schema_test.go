package sqlite

import (
	"context"
	"slices"
	"testing"
)

func columns(t *testing.T, s *Store, table string) []string {
	t.Helper()
	rows, err := s.reader.QueryContext(context.Background(), "SELECT name FROM pragma_table_info(?)", table)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		out = append(out, name)
	}
	return out
}

func TestSchemaColumns(t *testing.T) {
	s := openTemp(t)
	want := map[string][]string{
		"jobs": {"id", "source", "external_id", "dedupe_key", "url", "title", "company", "location", "remote", "salary",
			"tags", "description", "search_text", "posted_at", "fetched_at", "state", "state_at"},
		"scores": {"id", "job_id", "content_hash", "profile_hash", "model", "prompt_version", "value", "verdict",
			"reasons", "matched", "missing", "tokens_in", "tokens_out", "scored_at"},
		"latest_scores": {"job_id", "score_id", "value"},
		"searches":      {"id", "name", "keywords", "exclude", "locations", "remote_only", "max_age_days", "sources", "enabled"},
		"profile":       {"id", "data"},
		"settings":      {"id", "data"},
		"runs":          {"id", "trigger", "started_at", "finished_at", "fetched", "fresh", "filtered", "scored", "alerted", "errors"},
		"source_runs":   {"source", "last_at"},
	}
	for table, cols := range want {
		if got := columns(t, s, table); !slices.Equal(got, cols) {
			t.Errorf("%s columns = %v, want %v", table, got, cols)
		}
	}
}

func TestSchemaConstraints(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	insertJob := `INSERT INTO jobs VALUES ('a','s','1','k','u','t','c','l','remote',NULL,'[]','d','t','x','x','new','x')`
	if _, err := s.writer.ExecContext(ctx, insertJob); err != nil {
		t.Fatal(err)
	}
	insertScore := `INSERT INTO scores (job_id, content_hash, profile_hash, model, prompt_version, value, verdict, reasons, matched, missing, tokens_in, tokens_out, scored_at)
		VALUES (?, 'c', 'p', 'm', 'v', 1, 'skip', '[]', '[]', '[]', 0, 0, 'x')`
	if _, err := s.writer.ExecContext(ctx, insertScore, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.writer.ExecContext(ctx, insertScore, "a"); err == nil {
		t.Error("duplicate score key for one job accepted")
	}
	if _, err := s.writer.ExecContext(ctx, insertScore, "missing"); err == nil {
		t.Error("score for unknown job accepted")
	}
	if _, err := s.writer.ExecContext(ctx, "INSERT INTO profile VALUES (2, '{}')"); err == nil {
		t.Error("second profile row accepted")
	}
}
