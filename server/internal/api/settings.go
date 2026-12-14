package api

import (
	"errors"
	"net/http"

	"github.com/python2121/movie-stats/server/internal/settings"
	"github.com/python2121/movie-stats/server/internal/tmdb"
)

type settingsView struct {
	TMDBKeySet       bool    `json:"tmdbKeySet"`
	TMDBKeyHint      *string `json:"tmdbKeyHint"`
	ScanInterval     string  `json:"scanInterval"`
	ProbeConcurrency int     `json:"probeConcurrency"`
	IMDbRefresh      string  `json:"imdbRefresh"`
}

func viewOf(c settings.Settings) settingsView {
	return settingsView{
		TMDBKeySet:       c.TMDBAPIKey != "",
		TMDBKeyHint:      settings.KeyHint(c.TMDBAPIKey),
		ScanInterval:     settings.FormatDuration(c.ScanInterval),
		ProbeConcurrency: c.ProbeConcurrency,
		IMDbRefresh:      settings.FormatDuration(c.IMDbRefresh),
	}
}

func (s *Server) tmdbConfigured() bool {
	return s.opt.Settings != nil && s.opt.Settings.Get().TMDBAPIKey != ""
}

func (s *Server) settingsService(w http.ResponseWriter) *settings.Service {
	if s.opt.Settings == nil {
		writeError(w, http.StatusServiceUnavailable, "settings unavailable")
	}
	return s.opt.Settings
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	if svc := s.settingsService(w); svc != nil {
		writeJSON(w, http.StatusOK, viewOf(svc.Get()))
	}
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	svc := s.settingsService(w)
	if svc == nil {
		return
	}
	var body struct {
		TMDBAPIKey       *string `json:"tmdbApiKey"`
		ScanInterval     *string `json:"scanInterval"`
		ProbeConcurrency *int    `json:"probeConcurrency"`
		IMDbRefresh      *string `json:"imdbRefresh"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	before, after, err := svc.Update(r.Context(), settings.Patch{
		TMDBAPIKey: body.TMDBAPIKey, ScanInterval: body.ScanInterval,
		ProbeConcurrency: body.ProbeConcurrency, IMDbRefresh: body.IMDbRefresh,
	})
	var ve *settings.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, ve.Error())
		return
	case err != nil:
		s.internal(w, r, err)
		return
	}
	if before.TMDBAPIKey != after.TMDBAPIKey {
		s.log.Info("tmdb key updated", "set", after.TMDBAPIKey != "")
	}
	if s.scan != nil {
		if after.ScanInterval != before.ScanInterval {
			s.scan.Rearm()
		}
		// The first key unlocks title search and metadata for the whole
		// library; don't make the user wait for the next interval.
		if before.TMDBAPIKey == "" && after.TMDBAPIKey != "" {
			s.scan.Trigger()
		}
	}
	writeJSON(w, http.StatusOK, viewOf(after))
}

func (s *Server) testTMDB(w http.ResponseWriter, r *http.Request) {
	if s.opt.TMDB == nil {
		writeError(w, http.StatusServiceUnavailable, "TMDB client unavailable")
		return
	}
	var body struct {
		TMDBAPIKey string `json:"tmdbApiKey"`
	}
	if r.ContentLength != 0 && !decodeBody(w, r, &body) {
		return
	}
	type result struct {
		OK    bool    `json:"ok"`
		Error *string `json:"error"`
	}
	err := s.opt.TMDB.Test(r.Context(), body.TMDBAPIKey)
	if err == nil {
		writeJSON(w, http.StatusOK, result{OK: true})
		return
	}
	msg := err.Error()
	var he *tmdb.HTTPError
	switch {
	case errors.Is(err, tmdb.ErrNoKey):
		msg = "No key entered and none is saved."
	case errors.As(err, &he) && (he.Status == http.StatusUnauthorized || he.Status == http.StatusForbidden):
		msg = "TMDB rejected the key."
	}
	writeJSON(w, http.StatusOK, result{Error: &msg})
}
