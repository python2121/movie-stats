package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	server "github.com/python2121/movie-stats/server"
	"github.com/python2121/movie-stats/server/internal/api"
	"github.com/python2121/movie-stats/server/internal/config"
	"github.com/python2121/movie-stats/server/internal/imdb"
	"github.com/python2121/movie-stats/server/internal/probe"
	"github.com/python2121/movie-stats/server/internal/scan"
	"github.com/python2121/movie-stats/server/internal/settings"
	"github.com/python2121/movie-stats/server/internal/store"
	"github.com/python2121/movie-stats/server/internal/tmdb"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "moviestats:", err)
		os.Exit(1)
	}
}

func run() error {
	web := server.Web()
	if version == "dev" {
		version = "dev-" + server.WebHash(web)
	}
	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(filepath.Join(cfg.DataPath, "moviestats.sqlite"))
	if err != nil {
		return err
	}
	defer st.Close()

	prefs, err := settings.Open(ctx, st, cfg.Seeds, log)
	if err != nil {
		return err
	}
	tm := tmdb.NewDynamic(prefs.TMDBKey)
	if !tm.Configured() {
		log.Warn("no TMDB key yet (add it in Settings): files matched by {tmdb-N} only, no metadata")
	}
	sc := scan.New(st, probe.FFprobe{Path: cfg.FFprobePath}, tm, imdb.New(), scan.Options{
		Root: cfg.LibraryPath,
		Tunables: func() scan.Tunables {
			p := prefs.Get()
			return scan.Tunables{Interval: p.ScanInterval, ProbeConcurrency: p.ProbeConcurrency, IMDbRefresh: p.IMDbRefresh}
		},
		Log: log,
	})

	srv := &http.Server{
		Addr: ":" + strconv.Itoa(cfg.Port),
		Handler: api.New(st, sc, api.Options{
			LibraryRoot: cfg.LibraryPath,
			Settings:    prefs,
			TMDB:        tm,
			Version:     version,
			Web:         web,
			Log:         log,
		}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	scanDone := make(chan struct{})
	go func() {
		sc.Run(ctx)
		close(scanDone)
	}()

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", srv.Addr, "library", cfg.LibraryPath, "version", version)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		stop()
		<-scanDone
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = srv.Shutdown(shutCtx)
	<-scanDone
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return err
}
