// Package api serves the JSON API (PLAN.md §7) and the embedded web app.
package api

import (
	"context"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/python2121/movie-stats/server/internal/rows"
	"github.com/python2121/movie-stats/server/internal/scan"
	"github.com/python2121/movie-stats/server/internal/settings"
	"github.com/python2121/movie-stats/server/internal/store"
)

type Scanner interface {
	Trigger()
	Rearm()
	Status() scan.Status
}

type TMDBTester interface {
	Test(ctx context.Context, key string) error
}

type Options struct {
	LibraryRoot string
	Settings    *settings.Service // nil disables the settings endpoints
	TMDB        TMDBTester
	Version     string
	Web         fs.FS // nil disables static serving
	Log         *slog.Logger
}

type Server struct {
	st    *store.Store
	scan  Scanner
	opt   Options
	log   *slog.Logger
	cache libraryCache
	web   *staticFiles
}

func New(st *store.Store, sc Scanner, opt Options) *Server {
	if opt.Log == nil {
		opt.Log = slog.Default()
	}
	s := &Server{st: st, scan: sc, opt: opt, log: opt.Log}
	if opt.Web != nil {
		s.web = newStatic(opt.Web, opt.Version, opt.Log)
	}
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", s.status)
	mux.HandleFunc("GET /api/movies", s.listMovies)
	mux.HandleFunc("GET /api/movies/{id}", s.getMovie)
	mux.HandleFunc("POST /api/movies/{id}/watched", s.setWatched)
	mux.HandleFunc("POST /api/movies/{id}/rating", s.setRating)
	mux.HandleFunc("POST /api/scan", s.triggerScan)
	mux.HandleFunc("GET /api/insights", s.getInsights)
	mux.HandleFunc("GET /api/unmatched", s.getUnmatched)
	mux.HandleFunc("GET /api/settings", s.getSettings)
	mux.HandleFunc("PUT /api/settings", s.putSettings)
	mux.HandleFunc("POST /api/settings/tmdb/test", s.testTMDB)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "no such endpoint")
	})
	if s.web != nil {
		mux.Handle("/", s.web)
	}
	return securityHeaders(mux)
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		h.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) internal(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() != nil {
		return
	}
	s.log.Error("request failed", "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

func (s *Server) library(w http.ResponseWriter, r *http.Request) (*library, bool) {
	lib, err := s.cache.get(r.Context(), s.st)
	if err != nil {
		s.internal(w, r, err)
		return nil, false
	}
	return lib, true
}

func parseUnix(v string) *string {
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return nil
	}
	return isoTime(&f)
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	lib, ok := s.library(w, r)
	if !ok {
		return
	}
	probed, total, err := s.st.ProbeCounts(ctx)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	last, _, err := s.st.Meta(ctx, scan.MetaLastScanAt)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	imdbAt, err := s.st.IMDbUpdatedAt(ctx)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	st := scan.Status{}
	if s.scan != nil {
		st = s.scan.Status()
	}
	type probe struct {
		Done  int `json:"done"`
		Total int `json:"total"`
	}
	var lastErr *string
	if st.LastError != "" {
		lastErr = &st.LastError
	}
	writeJSON(w, http.StatusOK, struct {
		LibraryRoot    string  `json:"libraryRoot"`
		MovieCount     int     `json:"movieCount"`
		FileCount      int     `json:"fileCount"`
		UnmatchedCount int     `json:"unmatchedCount"`
		LastScanAt     *string `json:"lastScanAt"`
		Scanning       bool    `json:"scanning"`
		LastError      *string `json:"lastError"`
		Probe          probe   `json:"probe"`
		IMDbUpdatedAt  *string `json:"imdbUpdatedAt"`
		TMDBConfigured bool    `json:"tmdbConfigured"`
		Version        string  `json:"version"`
	}{
		LibraryRoot: s.opt.LibraryRoot, MovieCount: len(lib.build(rows.SortSize)), FileCount: len(lib.files),
		UnmatchedCount: len(lib.unmatched()), LastScanAt: parseUnix(last), Scanning: st.Scanning, LastError: lastErr,
		Probe: probe{probed, total}, IMDbUpdatedAt: isoTime(imdbAt), TMDBConfigured: s.tmdbConfigured(),
		Version: s.opt.Version,
	})
}

func (s *Server) listMovies(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	mode, ok := rows.ParseSortMode(q.Get("sort"))
	if !ok {
		writeError(w, http.StatusBadRequest, "unknown sort mode")
		return
	}
	watched := q.Get("watched")
	if watched != "" && watched != "all" && watched != "yes" && watched != "no" {
		writeError(w, http.StatusBadRequest, "watched must be all, yes or no")
		return
	}
	lib, ok := s.library(w, r)
	if !ok {
		return
	}
	text := strings.ToLower(strings.TrimSpace(q.Get("q")))
	typ := q.Get("type")
	out := []summary{}
	for _, row := range lib.build(mode) {
		rep := row.Representative
		if watched == "yes" && rep.WatchedAt == nil || watched == "no" && rep.WatchedAt != nil {
			continue
		}
		if typ != "" && !rowHasType(row, typ) {
			continue
		}
		if text != "" && !lib.matches(row, text) {
			continue
		}
		out = append(out, lib.summary(row))
	}
	writeJSON(w, http.StatusOK, out)
}

func rowHasType(r rows.Row, typ string) bool {
	types := r.MovieTypes()
	if typ == "Unknown" {
		return len(types) == 0
	}
	for _, t := range types {
		if t == typ {
			return true
		}
	}
	return false
}

func (l *library) matches(r rows.Row, text string) bool {
	if m := l.movie(r.Representative.TMDBID); m != nil {
		if strings.Contains(strings.ToLower(m.Title), text) ||
			m.OriginalTitle != nil && strings.Contains(strings.ToLower(*m.OriginalTitle), text) {
			return true
		}
	}
	for _, f := range r.AllFiles {
		if strings.Contains(strings.ToLower(f.Filename), text) ||
			strings.Contains(strings.ToLower(l.files[f.Index].ParsedTitle), text) {
			return true
		}
	}
	return false
}

func (s *Server) findRow(w http.ResponseWriter, r *http.Request) (*library, rows.Row, bool) {
	lib, ok := s.library(w, r)
	if !ok {
		return nil, rows.Row{}, false
	}
	row, found, err := lib.find(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return nil, rows.Row{}, false
	}
	if !found {
		writeError(w, http.StatusNotFound, "movie not found")
		return nil, rows.Row{}, false
	}
	return lib, row, true
}

func (s *Server) getMovie(w http.ResponseWriter, r *http.Request) {
	if lib, row, ok := s.findRow(w, r); ok {
		writeJSON(w, http.StatusOK, lib.detail(row))
	}
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

// mutate applies a user-state write to a matched row and answers with the
// fresh summary. Watch state and ratings are keyed by TMDB id, so unmatched
// files can't carry them.
func (s *Server) mutate(w http.ResponseWriter, r *http.Request, apply func(tmdbID int) error) {
	_, row, ok := s.findRow(w, r)
	if !ok {
		return
	}
	id := row.Representative.TMDBID
	if id == nil {
		writeError(w, http.StatusConflict, "unmatched files have no watch state or rating")
		return
	}
	if err := apply(*id); err != nil {
		s.internal(w, r, err)
		return
	}
	lib, row, ok := s.findRow(w, r)
	if ok {
		writeJSON(w, http.StatusOK, lib.summary(row))
	}
}

func (s *Server) setWatched(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Watched *bool `json:"watched"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Watched == nil {
		writeError(w, http.StatusBadRequest, "watched is required")
		return
	}
	s.mutate(w, r, func(id int) error {
		var at *float64
		if *body.Watched {
			now := float64(time.Now().UnixNano()) / 1e9
			at = &now
		}
		return s.st.SetWatched(r.Context(), id, at)
	})
}

func (s *Server) setRating(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Rating *int `json:"rating"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Rating == nil || *body.Rating < 0 || *body.Rating > 5 {
		writeError(w, http.StatusBadRequest, "rating must be 0–5")
		return
	}
	s.mutate(w, r, func(id int) error {
		var v *int
		if *body.Rating > 0 {
			v = body.Rating
		}
		return s.st.SetPersonalRating(r.Context(), id, v)
	})
}

func (s *Server) triggerScan(w http.ResponseWriter, r *http.Request) {
	if s.scan == nil {
		writeError(w, http.StatusServiceUnavailable, "scanner not running")
		return
	}
	s.scan.Trigger()
	writeJSON(w, http.StatusAccepted, map[string]bool{"scanning": true})
}

func (s *Server) getInsights(w http.ResponseWriter, r *http.Request) {
	if lib, ok := s.library(w, r); ok {
		writeJSON(w, http.StatusOK, lib.insights())
	}
}

func (s *Server) getUnmatched(w http.ResponseWriter, r *http.Request) {
	if lib, ok := s.library(w, r); ok {
		writeJSON(w, http.StatusOK, lib.unmatched())
	}
}
