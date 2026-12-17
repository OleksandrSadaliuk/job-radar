package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func userVersion(t *testing.T, s *Store) int {
	t.Helper()
	var v int
	if err := s.writer.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestMigrateTwiceAppliesNothing(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "m.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	migrations, err := loadMigrations(migrationFiles)
	if err != nil {
		t.Fatal(err)
	}
	want := migrations[len(migrations)-1].version
	if got := userVersion(t, s); got != want {
		t.Errorf("user_version = %d, want %d", got, want)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	applied, err := migrate(ctx, s.writer, migrationFiles)
	if err != nil || applied != 0 {
		t.Errorf("second migrate applied %d err=%v", applied, err)
	}
}

func TestMigrateAppliesInOrder(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	fsys := fstest.MapFS{
		"migrations/0010_b.sql": {Data: []byte("INSERT INTO probe VALUES ('ten');")},
		"migrations/0002_a.sql": {Data: []byte("CREATE TABLE probe (v TEXT);")},
	}
	if _, err := s.writer.ExecContext(ctx, "PRAGMA user_version = 1"); err != nil {
		t.Fatal(err)
	}
	applied, err := migrate(ctx, s.writer, fsys)
	if err != nil || applied != 2 {
		t.Fatalf("applied %d err=%v", applied, err)
	}
	if got := userVersion(t, s); got != 10 {
		t.Errorf("user_version = %d, want 10", got)
	}
}

func TestMigrateRollsBackFailure(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	if _, err := s.writer.ExecContext(ctx, "PRAGMA user_version = 0"); err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{
		"migrations/0001_ok.sql":  {Data: []byte("CREATE TABLE ok (v TEXT);")},
		"migrations/0002_bad.sql": {Data: []byte("CREATE TABLE half (v TEXT); NOT SQL;")},
	}
	if _, err := s.writer.ExecContext(ctx, "DROP TABLE jobs"); err != nil {
		t.Fatal(err)
	}
	if _, err := migrate(ctx, s.writer, fsys); err == nil {
		t.Fatal("bad migration succeeded")
	}
	if got := userVersion(t, s); got != 1 {
		t.Errorf("user_version = %d, want 1", got)
	}
	var n int
	if err := s.writer.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE name = 'half'").Scan(&n); err != nil || n != 0 {
		t.Errorf("half table left behind: n=%d err=%v", n, err)
	}
}

func TestLoadMigrationsRejectsBadNames(t *testing.T) {
	for name, fsys := range map[string]fstest.MapFS{
		"no number":    {"migrations/init.sql": {}},
		"zero":         {"migrations/0000_x.sql": {}},
		"duplicate":    {"migrations/0001_a.sql": {}, "migrations/01_b.sql": {}},
		"no separator": {"migrations/0001.sql": {}},
	} {
		if _, err := loadMigrations(fsys); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
