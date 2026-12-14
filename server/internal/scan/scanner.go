// Package scan runs the library pipeline (PLAN.md §6): walk → reconcile →
// identify → TMDB details → probe → IMDb, on a timer and on demand.
package scan

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/python2121/movie-stats/server/internal/media"
	"github.com/python2121/movie-stats/server/internal/probe"
	"github.com/python2121/movie-stats/server/internal/store"
	"github.com/python2121/movie-stats/server/internal/tmdb"
)

type Prober interface {
	Probe(ctx context.Context, path string) (*probe.Info, error)
}

type TMDB interface {
	Configured() bool
	Search(ctx context.Context, title string, year *int) ([]tmdb.SearchResult, error)
	Details(ctx context.Context, id int) (*tmdb.Detail, error)
}

type IMDb interface {
	Fetch(ctx context.Context, keep map[string]bool) (map[string]store.Rating, error)
}

type Options struct {
	Root             string
	Interval         time.Duration
	ProbeConcurrency int
	IMDbRefresh      time.Duration
	Log              *slog.Logger
	Now              func() time.Time
}

const (
	detailsMaxAge = 30 * 24 * time.Hour
	searchRetry   = 7 * 24 * time.Hour
	imdbMinGap    = 24 * time.Hour
)

const MetaLastScanAt = "last_scan_at"

type Status struct {
	Scanning  bool
	LastError string
}

type Scanner struct {
	st    *store.Store
	probe Prober
	tmdb  TMDB
	imdb  IMDb
	opt   Options
	log   *slog.Logger

	trigger chan struct{}
	mu      sync.Mutex
	running bool
	pending bool
	lastErr string
}

func New(st *store.Store, p Prober, t TMDB, i IMDb, opt Options) *Scanner {
	if opt.Log == nil {
		opt.Log = slog.Default()
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if opt.ProbeConcurrency < 1 {
		opt.ProbeConcurrency = 1
	}
	return &Scanner{st: st, probe: p, tmdb: t, imdb: i, opt: opt, log: opt.Log, trigger: make(chan struct{}, 1)}
}

// Trigger requests a scan. A request made while one runs is folded into a
// single follow-up pass; it never starts a second concurrent walk.
func (s *Scanner) Trigger() {
	s.mu.Lock()
	s.pending = true
	s.mu.Unlock()
	select {
	case s.trigger <- struct{}{}:
	default:
	}
}

func (s *Scanner) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{Scanning: s.running || s.pending, LastError: s.lastErr}
}

// Run scans at start, every Interval, and on Trigger, until ctx ends.
func (s *Scanner) Run(ctx context.Context) {
	s.Trigger()
	timer := time.NewTimer(s.opt.Interval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.trigger:
		case <-timer.C:
		}
		s.mu.Lock()
		s.running, s.pending = true, false
		s.mu.Unlock()
		start := time.Now()
		err := s.ScanOnce(ctx)
		s.mu.Lock()
		s.running = false
		if err != nil {
			s.lastErr = err.Error()
		} else {
			s.lastErr = ""
		}
		s.mu.Unlock()
		switch {
		case errors.Is(err, context.Canceled):
			return
		case err != nil:
			s.log.Error("scan failed", "err", err)
		default:
			s.log.Info("scan finished", "took", time.Since(start).Round(time.Millisecond))
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(s.opt.Interval)
	}
}

func (s *Scanner) now() float64 { return float64(s.opt.Now().UnixNano()) / 1e9 }

// ScanOnce runs the full pipeline once.
func (s *Scanner) ScanOnce(ctx context.Context) error {
	walked, err := Walk(ctx, s.opt.Root, s.log)
	if err != nil {
		return fmt.Errorf("walk %s: %w", s.opt.Root, err)
	}
	if len(walked.Movies)+len(walked.Extras) == 0 {
		n, err := s.st.FileCount(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("walk of %s found no videos but the library has %d; refusing to reconcile (is the share mounted?)", s.opt.Root, n)
		}
	}

	now := s.now()
	scanned := make([]store.Scanned, len(walked.Movies))
	for i, m := range walked.Movies {
		scanned[i] = store.Scanned{RelPath: m.RelPath, Filename: m.Filename, Size: m.Size, MTime: m.MTime}
	}
	added, removed, err := s.st.ReconcileFiles(ctx, scanned, now, s.stillOnDisk(kindMovie))
	if err != nil {
		return fmt.Errorf("reconcile: %w", err)
	}
	if err := s.st.ReconcileSubtitles(ctx, attributeSubtitles(walked.Subtitles, walked.Movies), s.stillOnDisk(kindSubtitle)); err != nil {
		return fmt.Errorf("subtitles: %w", err)
	}
	if err := s.st.ReconcileExtras(ctx, attributeExtras(walked.Extras, walked.Movies), now, s.stillOnDisk(kindExtra)); err != nil {
		return fmt.Errorf("extras: %w", err)
	}
	s.log.Info("walk reconciled", "movies", len(walked.Movies), "extras", len(walked.Extras),
		"subtitles", len(walked.Subtitles), "added", added, "removed", removed)

	if err := s.identify(ctx); err != nil {
		return err
	}
	if err := s.fetchDetails(ctx); err != nil {
		return err
	}
	if err := s.probeAll(ctx); err != nil {
		return err
	}
	if err := s.refreshIMDb(ctx); err != nil {
		return err
	}
	return s.st.SetMeta(ctx, MetaLastScanAt, strconv.FormatFloat(s.now(), 'f', 3, 64))
}

// stillOnDisk is the Mac's replaceAll(_:verifyingRemovalsUnder:) rule: a row
// the walk didn't report is deleted only when its file is really gone. A file
// that is still there and would still be catalogued as the same kind was
// skipped by the walk (unreadable subfolder) and keeps its row — and with it
// first_seen_at and the probe. Permission errors mean "can't tell", which
// counts as still there: a chmod 000 folder fails stat on everything beneath
// it, and that is exactly the case this guards.
func (s *Scanner) stillOnDisk(want kind) store.Verify {
	return func(rel string) bool {
		info, err := os.Lstat(filepath.Join(s.opt.Root, filepath.FromSlash(rel)))
		switch {
		case err == nil:
			return info.Mode().IsRegular() && classify(rel, path.Base(rel)) == want
		case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
			return false
		default:
			s.log.Warn("reconcile: keeping row whose file can't be checked", "path", rel, "err", err)
			return true
		}
	}
}

func (s *Scanner) identify(ctx context.Context) error {
	files, err := s.st.Files(ctx)
	if err != nil {
		return err
	}
	canSearch := s.tmdb != nil && s.tmdb.Configured()
	retryBefore := s.now() - searchRetry.Seconds()
	failures := 0
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if id := media.TMDBIDFromRelPath(f.RelPath); id != nil {
			if f.TMDBID == nil || *f.TMDBID != *id || f.MatchSource == nil || *f.MatchSource != "path" {
				if err := s.st.SetMatch(ctx, f.RelPath, id, "path"); err != nil {
					return err
				}
			}
			continue
		}
		if f.MatchSource != nil && *f.MatchSource == "path" {
			// Unreachable for a fixed rel_path, but never leave a stale tag match.
			if err := s.st.SetMatch(ctx, f.RelPath, nil, ""); err != nil {
				return err
			}
		}
		if f.TMDBID != nil || !canSearch || f.ParsedYear == nil || f.ParsedTitle == "" || media.IsSampleName(f.Filename) {
			continue
		}
		if f.SearchAttemptedAt != nil && *f.SearchAttemptedAt > retryBefore {
			continue
		}
		results, err := s.tmdb.Search(ctx, f.ParsedTitle, f.ParsedYear)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			// Network / rate-limit failures don't count as an attempt.
			failures++
			s.log.Warn("tmdb search failed", "file", f.RelPath, "err", err)
			continue
		}
		if err := s.st.MarkSearchAttempted(ctx, f.RelPath, s.now()); err != nil {
			return err
		}
		if len(results) == 0 {
			continue
		}
		first := results[0]
		display := media.ParsedTitle{Title: f.ParsedTitle, Year: f.ParsedYear}.DisplayName()
		if media.IsConfidentMatch(f.Filename, f.ParsedTitle, f.ParsedYear, display, first.Title, first.Year()) {
			id := first.ID
			if err := s.st.SetMatch(ctx, f.RelPath, &id, "search"); err != nil {
				return err
			}
		}
	}
	if failures > 0 {
		s.log.Warn("tmdb searches failed this pass", "count", failures)
	}
	return nil
}

func (s *Scanner) fetchDetails(ctx context.Context) error {
	if s.tmdb == nil || !s.tmdb.Configured() {
		return nil
	}
	ids, err := s.st.TMDBIDsNeedingDetails(ctx, s.now()-detailsMaxAge.Seconds())
	if err != nil {
		return err
	}
	for _, id := range ids {
		d, err := s.tmdb.Details(ctx, id)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.log.Warn("tmdb details failed", "tmdb_id", id, "err", err)
			continue
		}
		if err := s.st.UpsertTMDB(ctx, d, s.now()); err != nil {
			return err
		}
	}
	return nil
}

func (s *Scanner) probeAll(ctx context.Context) error {
	if s.probe == nil {
		return nil
	}
	pending, err := s.st.PendingProbe(ctx)
	if err != nil || len(pending) == 0 {
		return err
	}
	s.log.Info("probing", "files", len(pending), "workers", s.opt.ProbeConcurrency)
	jobs := make(chan store.File)
	errs := make(chan error, s.opt.ProbeConcurrency)
	var wg sync.WaitGroup
	for range s.opt.ProbeConcurrency {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range jobs {
				info, err := s.probe.Probe(ctx, filepath.Join(s.opt.Root, filepath.FromSlash(f.RelPath)))
				if ctx.Err() != nil {
					return
				}
				// A missing binary isn't the file's fault: stop without
				// stamping, so every file is retried once it's fixed.
				if errors.Is(err, probe.ErrUnavailable) {
					errs <- err
					return
				}
				if err != nil {
					s.log.Warn("probe failed", "file", f.RelPath, "err", err)
					err = s.st.SetProbeError(ctx, f.RelPath, err.Error(), s.now())
				} else {
					err = s.st.SetProbe(ctx, f.RelPath, f.Size, info, s.now())
				}
				if err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	var sendErr error
feed:
	for _, f := range pending {
		select {
		case jobs <- f:
		case <-ctx.Done():
			sendErr = ctx.Err()
			break feed
		case sendErr = <-errs:
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	if sendErr != nil {
		return sendErr
	}
	select {
	case err := <-errs:
		return err
	default:
	}
	return ctx.Err()
}

func (s *Scanner) refreshIMDb(ctx context.Context) error {
	if s.imdb == nil {
		return nil
	}
	keep, err := s.st.ReferencedIMDbIDs(ctx)
	if err != nil || len(keep) == 0 {
		return err
	}
	last, err := s.st.IMDbUpdatedAt(ctx)
	if err != nil {
		return err
	}
	now := s.now()
	due := last == nil || now-*last > s.opt.IMDbRefresh.Seconds()
	if !due && now-*last > imdbMinGap.Seconds() {
		missing, err := s.st.MissingRatingsCount(ctx)
		if err != nil {
			return err
		}
		due = missing > 0
	}
	if !due {
		return nil
	}
	ratings, err := s.imdb.Fetch(ctx, keep)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s.log.Warn("imdb refresh failed", "err", err)
		return nil
	}
	s.log.Info("imdb ratings refreshed", "kept", len(ratings))
	return s.st.ReplaceIMDbRatings(ctx, ratings, now)
}
