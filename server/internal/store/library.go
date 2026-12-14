package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/python2121/movie-stats/server/internal/tmdb"
)

type Collection struct {
	ID         int     `json:"id"`
	Name       string  `json:"name"`
	PosterPath *string `json:"posterPath"`
}

type Movie struct {
	TMDBID        int
	Title         string
	OriginalTitle *string
	ReleaseDate   *string
	Year          *int
	Runtime       *int
	Overview      *string
	Tagline       *string
	PosterPath    *string
	BackdropPath  *string
	VoteAverage   *float64
	VoteCount     *int
	IMDbID        *string
	Genres        []string
	Companies     []string
	Countries     []string
	Languages     []string
	Collection    *Collection
	FetchedAt     float64
}

func marshal(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (s *Store) UpsertTMDB(ctx context.Context, d *tmdb.Detail, at float64) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO tmdb_movies (tmdb_id, title, original_title, release_date, year, runtime,
		overview, tagline, poster_path, backdrop_path, vote_average, vote_count, imdb_id, genres_json, companies_json,
		countries_json, languages_json, collection_json, fetched_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(tmdb_id) DO UPDATE SET title = excluded.title, original_title = excluded.original_title,
		release_date = excluded.release_date, year = excluded.year, runtime = excluded.runtime,
		overview = excluded.overview, tagline = excluded.tagline, poster_path = excluded.poster_path,
		backdrop_path = excluded.backdrop_path, vote_average = excluded.vote_average, vote_count = excluded.vote_count,
		imdb_id = excluded.imdb_id, genres_json = excluded.genres_json, companies_json = excluded.companies_json,
		countries_json = excluded.countries_json, languages_json = excluded.languages_json,
		collection_json = excluded.collection_json, fetched_at = excluded.fetched_at`,
		d.ID, d.Title, d.OriginalTitle, d.PreferredReleaseDate(), d.Year(), d.Runtime, d.Overview, d.Tagline,
		d.PosterPath, d.BackdropPath, d.VoteAverage, d.VoteCount, emptyNil(d.IMDbID),
		marshal(d.Genres), marshal(d.ProductionCompanies), marshal(d.ProductionCountries), marshal(d.SpokenLanguages),
		nilIfNull(d.BelongsToCollection), at)
	s.bump()
	return err
}

func emptyNil(s *string) *string {
	if s == nil || *s == "" {
		return nil
	}
	return s
}

func nilIfNull(c *tmdb.Collection) any {
	if c == nil {
		return nil
	}
	return marshal(c)
}

// TMDBIDsNeedingDetails lists matched ids with no cached details, or details
// fetched before staleBefore.
func (s *Store) TMDBIDsNeedingDetails(ctx context.Context, staleBefore float64) ([]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT f.tmdb_id FROM files f
		LEFT JOIN tmdb_movies t ON t.tmdb_id = f.tmdb_id
		WHERE f.tmdb_id IS NOT NULL AND (t.tmdb_id IS NULL OR t.fetched_at < ?) ORDER BY f.tmdb_id`, staleBefore)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func names[T any](js sql.NullString, name func(T) string) []string {
	out := []string{}
	if !js.Valid {
		return out
	}
	var items []T
	if json.Unmarshal([]byte(js.String), &items) != nil {
		return out
	}
	for _, it := range items {
		out = append(out, name(it))
	}
	return out
}

func (s *Store) Movies(ctx context.Context) (map[int]*Movie, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT tmdb_id, title, original_title, release_date, year, runtime, overview,
		tagline, poster_path, backdrop_path, vote_average, vote_count, imdb_id, genres_json, companies_json,
		countries_json, languages_json, collection_json, fetched_at FROM tmdb_movies`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]*Movie{}
	for rows.Next() {
		var m Movie
		var g, c, co, l, col sql.NullString
		if err := rows.Scan(&m.TMDBID, &m.Title, &m.OriginalTitle, &m.ReleaseDate, &m.Year, &m.Runtime, &m.Overview,
			&m.Tagline, &m.PosterPath, &m.BackdropPath, &m.VoteAverage, &m.VoteCount, &m.IMDbID, &g, &c, &co, &l,
			&col, &m.FetchedAt); err != nil {
			return nil, err
		}
		m.Genres = names(g, func(n tmdb.Named) string { return n.Name })
		m.Companies = names(c, func(n tmdb.Named) string { return n.Name })
		m.Countries = names(co, func(n tmdb.Country) string { return n.Name })
		m.Languages = names(l, func(n tmdb.Language) string {
			if n.EnglishName != nil && *n.EnglishName != "" {
				return *n.EnglishName
			}
			return n.Name
		})
		if col.Valid {
			var tc tmdb.Collection
			if json.Unmarshal([]byte(col.String), &tc) == nil {
				m.Collection = &Collection{ID: tc.ID, Name: tc.Name, PosterPath: tc.PosterPath}
			}
		}
		out[m.TMDBID] = &m
	}
	return out, rows.Err()
}

type Subtitle struct {
	RelPath      string
	MovieRelPath *string
	Filename     string
	Language     *string
	Descriptor   *string
	SDH          bool
	Forced       bool
	Format       string
}

// existingPaths lists a table's rel_paths so a reconcile can sweep the ones
// the walk didn't report.
func existingPaths(ctx context.Context, tx *sql.Tx, table string) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, "SELECT rel_path FROM "+table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out[p] = true
	}
	return out, rows.Err()
}

func sweep(ctx context.Context, tx *sql.Tx, table string, existing, seen map[string]bool, keep Verify) error {
	for p := range existing {
		if seen[p] || keep.spares(p) {
			continue
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE rel_path = ?", p); err != nil {
			return err
		}
	}
	return nil
}

// ReconcileSubtitles upserts the walk's sidecar subtitles and sweeps rows the
// walk didn't report, unless keep says the file is still there.
func (s *Store) ReconcileSubtitles(ctx context.Context, subs []Subtitle, keep Verify) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		existing, err := existingPaths(ctx, tx, "subtitle_files")
		if err != nil {
			return err
		}
		up, err := tx.PrepareContext(ctx, `INSERT INTO subtitle_files (rel_path, movie_rel_path, filename, language,
			descriptor, is_sdh, is_forced, format) VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(rel_path) DO UPDATE SET
			movie_rel_path = excluded.movie_rel_path, filename = excluded.filename, language = excluded.language,
			descriptor = excluded.descriptor, is_sdh = excluded.is_sdh, is_forced = excluded.is_forced, format = excluded.format`)
		if err != nil {
			return err
		}
		defer up.Close()
		seen := make(map[string]bool, len(subs))
		for _, sub := range subs {
			seen[sub.RelPath] = true
			if _, err := up.ExecContext(ctx, sub.RelPath, sub.MovieRelPath, sub.Filename, sub.Language, sub.Descriptor,
				sub.SDH, sub.Forced, sub.Format); err != nil {
				return err
			}
		}
		return sweep(ctx, tx, "subtitle_files", existing, seen, keep)
	})
}

func (s *Store) Subtitles(ctx context.Context) ([]Subtitle, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT rel_path, movie_rel_path, filename, language, descriptor, is_sdh,
		is_forced, format FROM subtitle_files ORDER BY rel_path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Subtitle
	for rows.Next() {
		var sub Subtitle
		var format sql.NullString
		if err := rows.Scan(&sub.RelPath, &sub.MovieRelPath, &sub.Filename, &sub.Language, &sub.Descriptor,
			&sub.SDH, &sub.Forced, &format); err != nil {
			return nil, err
		}
		sub.Format = format.String
		out = append(out, sub)
	}
	return out, rows.Err()
}

type Extra struct {
	RelPath            string
	ParentMovieRelPath *string
	ParentTMDBID       *int
	Category           string
	Filename           string
	Size               int64
	AddedAt            float64
}

// ReconcileExtras upserts discovered extras (added_at survives
// re-discovery), resolves parent_tmdb_id from the attributed file (an
// unattributed extra keeps the caller's ParentTMDBID), and sweeps rows the
// walk didn't report, unless keep says the file is still there.
func (s *Store) ReconcileExtras(ctx context.Context, extras []Extra, now float64, keep Verify) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		existing, err := existingPaths(ctx, tx, "extras")
		if err != nil {
			return err
		}
		up, err := tx.PrepareContext(ctx, `INSERT INTO extras (rel_path, parent_movie_rel_path, parent_tmdb_id, category, filename, size, added_at)
			VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT(rel_path) DO UPDATE SET
			parent_movie_rel_path = excluded.parent_movie_rel_path, parent_tmdb_id = excluded.parent_tmdb_id, category = excluded.category,
			filename = excluded.filename, size = excluded.size`)
		if err != nil {
			return err
		}
		defer up.Close()
		seen := make(map[string]bool, len(extras))
		for _, e := range extras {
			seen[e.RelPath] = true
			if _, err := up.ExecContext(ctx, e.RelPath, e.ParentMovieRelPath, e.ParentTMDBID, e.Category, e.Filename, e.Size, now); err != nil {
				return err
			}
		}
		if err := sweep(ctx, tx, "extras", existing, seen, keep); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE extras SET parent_tmdb_id =
			(SELECT tmdb_id FROM files WHERE files.rel_path = extras.parent_movie_rel_path)
			WHERE parent_movie_rel_path IS NOT NULL`)
		return err
	})
}

func (s *Store) Extras(ctx context.Context) ([]Extra, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT rel_path, parent_movie_rel_path, parent_tmdb_id, category, filename,
		size, added_at FROM extras ORDER BY rel_path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Extra
	for rows.Next() {
		var e Extra
		if err := rows.Scan(&e.RelPath, &e.ParentMovieRelPath, &e.ParentTMDBID, &e.Category, &e.Filename, &e.Size,
			&e.AddedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// RefreshExtrasParents re-resolves parent_tmdb_id after matches change.
func (s *Store) RefreshExtrasParents(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE extras SET parent_tmdb_id =
		(SELECT tmdb_id FROM files WHERE files.rel_path = extras.parent_movie_rel_path)
		WHERE parent_movie_rel_path IS NOT NULL`)
	s.bump()
	return err
}

type Rating struct {
	Rating float64
	Votes  int
}

// ReferencedIMDbIDs returns the imdb ids of every cached TMDB movie.
func (s *Store) ReferencedIMDbIDs(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT DISTINCT imdb_id FROM tmdb_movies WHERE imdb_id IS NOT NULL AND imdb_id != ''")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *Store) MissingRatingsCount(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT t.imdb_id) FROM tmdb_movies t
		LEFT JOIN imdb_ratings r ON r.imdb_id = t.imdb_id
		WHERE t.imdb_id IS NOT NULL AND t.imdb_id != '' AND r.imdb_id IS NULL`).Scan(&n)
	return n, err
}

func (s *Store) ReplaceIMDbRatings(ctx context.Context, ratings map[string]Rating, at float64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM imdb_ratings"); err != nil {
			return err
		}
		st, err := tx.PrepareContext(ctx, "INSERT INTO imdb_ratings (imdb_id, rating, votes) VALUES (?, ?, ?)")
		if err != nil {
			return err
		}
		defer st.Close()
		for id, r := range ratings {
			if _, err := st.ExecContext(ctx, id, r.Rating, r.Votes); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO imdb_meta (id, last_downloaded_at, entry_count) VALUES (1, ?, ?)
			ON CONFLICT(id) DO UPDATE SET last_downloaded_at = excluded.last_downloaded_at, entry_count = excluded.entry_count`,
			at, len(ratings))
		return err
	})
}

// IMDbUpdatedAt is nil when the dataset has never been downloaded.
func (s *Store) IMDbUpdatedAt(ctx context.Context) (*float64, error) {
	var at sql.NullFloat64
	err := s.db.QueryRowContext(ctx, "SELECT last_downloaded_at FROM imdb_meta WHERE id = 1").Scan(&at)
	if err == sql.ErrNoRows || !at.Valid {
		return nil, nil
	}
	return &at.Float64, err
}

func (s *Store) Ratings(ctx context.Context) (map[string]Rating, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT imdb_id, rating, votes FROM imdb_ratings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Rating{}
	for rows.Next() {
		var id string
		var r Rating
		if err := rows.Scan(&id, &r.Rating, &r.Votes); err != nil {
			return nil, err
		}
		out[id] = r
	}
	return out, rows.Err()
}

type UserState struct {
	WatchedAt      *float64
	PersonalRating *int
}

func (s *Store) UserStates(ctx context.Context) (map[int]UserState, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT tmdb_id, watched_at, personal_rating FROM user_state")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]UserState{}
	for rows.Next() {
		var id int
		var u UserState
		if err := rows.Scan(&id, &u.WatchedAt, &u.PersonalRating); err != nil {
			return nil, err
		}
		out[id] = u
	}
	return out, rows.Err()
}

func (s *Store) SetWatched(ctx context.Context, tmdbID int, at *float64) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO user_state (tmdb_id, watched_at) VALUES (?, ?)
		ON CONFLICT(tmdb_id) DO UPDATE SET watched_at = excluded.watched_at`, tmdbID, at)
	s.bump()
	return err
}

// SetPersonalRating stores 1–5; nil clears.
func (s *Store) SetPersonalRating(ctx context.Context, tmdbID int, rating *int) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO user_state (tmdb_id, personal_rating) VALUES (?, ?)
		ON CONFLICT(tmdb_id) DO UPDATE SET personal_rating = excluded.personal_rating`, tmdbID, rating)
	s.bump()
	return err
}
