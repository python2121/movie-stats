// Package settings holds the server's user-editable configuration, persisted
// in the database so a deploy needs no environment variables.
package settings

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/python2121/movie-stats/server/internal/store"
)

const (
	KeyTMDBAPIKey       = "tmdb_api_key"
	KeyScanInterval     = "scan_interval"
	KeyProbeConcurrency = "probe_concurrency"
	KeyIMDbRefresh      = "imdb_refresh"

	MaxProbeConcurrency = 8
)

type Settings struct {
	TMDBAPIKey       string
	ScanInterval     time.Duration
	ProbeConcurrency int
	IMDbRefresh      time.Duration
}

var Defaults = Settings{ScanInterval: 24 * time.Hour, ProbeConcurrency: 2, IMDbRefresh: 720 * time.Hour}

// Seeds are raw values (normally from the environment) used only for keys the
// database has never stored.
type Seeds map[string]string

// Patch is a partial update; nil fields are left alone. An empty TMDBAPIKey
// clears the key.
type Patch struct {
	TMDBAPIKey       *string
	ScanInterval     *string
	ProbeConcurrency *int
	IMDbRefresh      *string
}

type ValidationError struct{ msg string }

func (e *ValidationError) Error() string { return e.msg }

func invalid(format string, a ...any) error { return &ValidationError{fmt.Sprintf(format, a...)} }

func ParseScanInterval(v string) (time.Duration, error) {
	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil || d < time.Minute {
		return 0, invalid("scanInterval: want a duration ≥ 1m, got %q", v)
	}
	return d, nil
}

func ParseIMDbRefresh(v string) (time.Duration, error) {
	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil || d < time.Hour {
		return 0, invalid("imdbRefresh: want a duration ≥ 1h, got %q", v)
	}
	return d, nil
}

func CheckProbeConcurrency(n int) error {
	if n < 1 || n > MaxProbeConcurrency {
		return invalid("probeConcurrency: want 1–%d, got %d", MaxProbeConcurrency, n)
	}
	return nil
}

// FormatDuration renders whole hours as "3h" and whole minutes as "30m"
// rather than Go's "3h0m0s".
func FormatDuration(d time.Duration) string {
	switch {
	case d > 0 && d%time.Hour == 0:
		return strconv.FormatInt(int64(d/time.Hour), 10) + "h"
	case d > 0 && d%time.Minute == 0:
		return strconv.FormatInt(int64(d/time.Minute), 10) + "m"
	}
	return d.String()
}

type Service struct {
	st  *store.Store
	log *slog.Logger
	mu  sync.Mutex
	cur Settings
}

// Open loads the stored settings, persisting any valid seed for a key the
// database doesn't have yet. Bad seeds or stored values fall back to the
// defaults with a warning; nothing here is fatal.
func Open(ctx context.Context, st *store.Store, seeds Seeds, log *slog.Logger) (*Service, error) {
	if log == nil {
		log = slog.Default()
	}
	stored, err := st.Settings(ctx)
	if err != nil {
		return nil, err
	}
	seeded := map[string]string{}
	for k, v := range seeds {
		v = strings.TrimSpace(v)
		if _, ok := stored[k]; ok || v == "" {
			continue
		}
		if _, err := apply(Defaults, k, v); err != nil {
			log.Warn("ignoring invalid setting seed", "key", k, "err", err)
			continue
		}
		seeded[k] = v
		stored[k] = v
	}
	if len(seeded) > 0 {
		if err := st.SetSettings(ctx, seeded); err != nil {
			return nil, err
		}
		keys := make([]string, 0, len(seeded))
		for k := range seeded {
			keys = append(keys, k)
		}
		log.Info("seeded settings from the environment", "keys", strings.Join(keys, ","))
	}
	cur := Defaults
	for k, v := range stored {
		next, err := apply(cur, k, v)
		if err != nil {
			log.Warn("ignoring invalid stored setting", "key", k, "err", err)
			continue
		}
		cur = next
	}
	return &Service{st: st, log: log, cur: cur}, nil
}

func apply(s Settings, key, v string) (Settings, error) {
	var err error
	switch key {
	case KeyTMDBAPIKey:
		s.TMDBAPIKey = strings.TrimSpace(v)
	case KeyScanInterval:
		s.ScanInterval, err = ParseScanInterval(v)
	case KeyIMDbRefresh:
		s.IMDbRefresh, err = ParseIMDbRefresh(v)
	case KeyProbeConcurrency:
		n, perr := strconv.Atoi(strings.TrimSpace(v))
		if perr != nil {
			return s, invalid("probeConcurrency: want a number, got %q", v)
		}
		s.ProbeConcurrency, err = n, CheckProbeConcurrency(n)
	}
	return s, err
}

func (s *Service) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cur
}

func (s *Service) TMDBKey() string { return s.Get().TMDBAPIKey }

// Update validates and persists a patch. It returns the settings before and
// after so callers can react to what changed; a *ValidationError means bad
// input and nothing was written.
func (s *Service) Update(ctx context.Context, p Patch) (before, after Settings, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	before, after = s.cur, s.cur
	kv := map[string]string{}
	if p.TMDBAPIKey != nil {
		after.TMDBAPIKey = strings.TrimSpace(*p.TMDBAPIKey)
		kv[KeyTMDBAPIKey] = after.TMDBAPIKey
	}
	if p.ScanInterval != nil {
		if after.ScanInterval, err = ParseScanInterval(*p.ScanInterval); err != nil {
			return before, before, err
		}
		kv[KeyScanInterval] = FormatDuration(after.ScanInterval)
	}
	if p.IMDbRefresh != nil {
		if after.IMDbRefresh, err = ParseIMDbRefresh(*p.IMDbRefresh); err != nil {
			return before, before, err
		}
		kv[KeyIMDbRefresh] = FormatDuration(after.IMDbRefresh)
	}
	if p.ProbeConcurrency != nil {
		if err = CheckProbeConcurrency(*p.ProbeConcurrency); err != nil {
			return before, before, err
		}
		after.ProbeConcurrency = *p.ProbeConcurrency
		kv[KeyProbeConcurrency] = strconv.Itoa(after.ProbeConcurrency)
	}
	if len(kv) == 0 {
		return before, after, nil
	}
	if err = s.st.SetSettings(ctx, kv); err != nil {
		return before, before, err
	}
	s.cur = after
	return before, after, nil
}

// KeyHint is the last four characters of a stored key, enough to recognise
// it without exposing it.
func KeyHint(key string) *string {
	if len(key) < 8 {
		if key == "" {
			return nil
		}
		h := "…"
		return &h
	}
	h := "…" + key[len(key)-4:]
	return &h
}
