// Package store is the server's SQLite database (schema: PLAN.md §4).
// Column names follow the Mac's schema where the concept is the same.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"

	_ "modernc.org/sqlite"
)

type Store struct {
	db  *sql.DB
	gen atomic.Uint64
}

// Generation increments on every write, so readers can cache derived views.
func (s *Store) Generation() uint64 { return s.gen.Load() }
func (s *Store) bump()              { s.gen.Add(1) }

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(0)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	s := &Store{db: db}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate %s: %w", path, err)
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

const schema = `
CREATE TABLE IF NOT EXISTS files (rel_path TEXT PRIMARY KEY);
CREATE TABLE IF NOT EXISTS tmdb_movies (tmdb_id INTEGER PRIMARY KEY);
CREATE TABLE IF NOT EXISTS imdb_ratings (imdb_id TEXT PRIMARY KEY, rating REAL NOT NULL, votes INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS imdb_meta (id INTEGER PRIMARY KEY CHECK (id = 1), last_downloaded_at REAL, entry_count INTEGER);
CREATE TABLE IF NOT EXISTS subtitle_files (rel_path TEXT PRIMARY KEY);
CREATE TABLE IF NOT EXISTS extras (rel_path TEXT PRIMARY KEY);
CREATE TABLE IF NOT EXISTS user_state (tmdb_id INTEGER PRIMARY KEY, watched_at REAL, personal_rating INTEGER);
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT);
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
`

// columns is the additive migration list: a column missing from an existing
// database is ALTER TABLE ADDed. Never remove or rename an entry.
var columns = []struct{ table, name, decl string }{
	{"files", "filename", "TEXT NOT NULL DEFAULT ''"},
	{"files", "size", "INTEGER NOT NULL DEFAULT 0"},
	{"files", "mtime", "REAL NOT NULL DEFAULT 0"},
	{"files", "first_seen_at", "REAL"},
	{"files", "last_seen_at", "REAL"},
	{"files", "parsed_title", "TEXT NOT NULL DEFAULT ''"},
	{"files", "parsed_year", "INTEGER"},
	{"files", "tmdb_id", "INTEGER"},
	{"files", "match_source", "TEXT"},
	{"files", "edition", "TEXT"},
	{"files", "quality_tag", "TEXT"},
	{"files", "part_number", "INTEGER"},
	{"files", "width", "INTEGER"},
	{"files", "height", "INTEGER"},
	{"files", "duration", "REAL"},
	{"files", "bitrate", "INTEGER"},
	{"files", "video_codec", "TEXT"},
	{"files", "container", "TEXT"},
	{"files", "pix_fmt", "TEXT"},
	{"files", "is_10bit", "INTEGER NOT NULL DEFAULT 0"},
	{"files", "hdr_format", "TEXT"},
	{"files", "has_dolby_vision", "INTEGER NOT NULL DEFAULT 0"},
	{"files", "video_tracks", "INTEGER NOT NULL DEFAULT 0"},
	{"files", "audio_tracks", "INTEGER NOT NULL DEFAULT 0"},
	{"files", "subtitle_tracks", "INTEGER NOT NULL DEFAULT 0"},
	{"files", "audio_codecs", "TEXT"},
	{"files", "audio_channels", "TEXT"},
	{"files", "audio_languages", "TEXT"},
	{"files", "subtitle_codecs", "TEXT"},
	{"files", "subtitle_languages", "TEXT"},
	{"files", "movie_type", "TEXT"},
	{"files", "probed_at", "REAL"},
	{"files", "probe_error", "TEXT"},
	{"files", "search_attempted_at", "REAL"},

	{"tmdb_movies", "title", "TEXT NOT NULL DEFAULT ''"},
	{"tmdb_movies", "original_title", "TEXT"},
	{"tmdb_movies", "release_date", "TEXT"},
	{"tmdb_movies", "year", "INTEGER"},
	{"tmdb_movies", "runtime", "INTEGER"},
	{"tmdb_movies", "overview", "TEXT"},
	{"tmdb_movies", "tagline", "TEXT"},
	{"tmdb_movies", "poster_path", "TEXT"},
	{"tmdb_movies", "backdrop_path", "TEXT"},
	{"tmdb_movies", "vote_average", "REAL"},
	{"tmdb_movies", "vote_count", "INTEGER"},
	{"tmdb_movies", "imdb_id", "TEXT"},
	{"tmdb_movies", "genres_json", "TEXT"},
	{"tmdb_movies", "companies_json", "TEXT"},
	{"tmdb_movies", "countries_json", "TEXT"},
	{"tmdb_movies", "languages_json", "TEXT"},
	{"tmdb_movies", "collection_json", "TEXT"},
	{"tmdb_movies", "fetched_at", "REAL NOT NULL DEFAULT 0"},

	{"subtitle_files", "movie_rel_path", "TEXT"},
	{"subtitle_files", "filename", "TEXT NOT NULL DEFAULT ''"},
	{"subtitle_files", "language", "TEXT"},
	{"subtitle_files", "descriptor", "TEXT"},
	{"subtitle_files", "is_sdh", "INTEGER NOT NULL DEFAULT 0"},
	{"subtitle_files", "is_forced", "INTEGER NOT NULL DEFAULT 0"},
	{"subtitle_files", "format", "TEXT"},

	{"extras", "parent_movie_rel_path", "TEXT"},
	{"extras", "parent_tmdb_id", "INTEGER"},
	{"extras", "category", "TEXT NOT NULL DEFAULT 'Other'"},
	{"extras", "filename", "TEXT NOT NULL DEFAULT ''"},
	{"extras", "size", "INTEGER NOT NULL DEFAULT 0"},
	{"extras", "added_at", "REAL NOT NULL DEFAULT 0"},
}

const indexes = `
CREATE INDEX IF NOT EXISTS idx_files_tmdb ON files(tmdb_id);
CREATE INDEX IF NOT EXISTS idx_files_probed ON files(probed_at);
CREATE INDEX IF NOT EXISTS idx_tmdb_imdb ON tmdb_movies(imdb_id);
CREATE INDEX IF NOT EXISTS idx_extras_tmdb ON extras(parent_tmdb_id);
CREATE INDEX IF NOT EXISTS idx_subs_movie ON subtitle_files(movie_rel_path);
`

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, schema); err != nil {
		return err
	}
	existing := map[string]map[string]bool{}
	for _, c := range columns {
		if existing[c.table] == nil {
			cols, err := s.tableColumns(ctx, c.table)
			if err != nil {
				return err
			}
			existing[c.table] = cols
		}
		if existing[c.table][c.name] {
			continue
		}
		if _, err := s.db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", c.table, c.name, c.decl)); err != nil {
			return fmt.Errorf("add %s.%s: %w", c.table, c.name, err)
		}
		existing[c.table][c.name] = true
	}
	if _, err := s.db.ExecContext(ctx, indexes); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO meta(key, value) VALUES ('schema_version', '1') ON CONFLICT(key) DO NOTHING`)
	return err
}

func (s *Store) tableColumns(ctx context.Context, table string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT name FROM pragma_table_info(?)", table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out[n] = true
	}
	return out, rows.Err()
}

func (s *Store) Meta(ctx context.Context, key string) (string, bool, error) {
	var v sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = ?", key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	return v.String, err == nil && v.Valid, err
}

func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO meta(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	s.bump()
	return err
}

// Settings returns every stored setting. A present key with an empty value
// was cleared on purpose and must not be re-seeded.
func (s *Store) Settings(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT key, value FROM settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (s *Store) SetSettings(ctx context.Context, kv map[string]string) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		for k, v := range kv {
			if _, err := tx.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, k, v); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) withTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.bump()
	return nil
}
