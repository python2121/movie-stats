package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/python2121/movie-stats/server/internal/probe"
	"github.com/python2121/movie-stats/server/internal/tmdb"
)

func open(t *testing.T) (*Store, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "db", "moviestats.sqlite")
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, p
}

func TestMigrateAddsMissingColumns(t *testing.T) {
	p := filepath.Join(t.TempDir(), "old.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE files (rel_path TEXT PRIMARY KEY, filename TEXT NOT NULL DEFAULT '', size INTEGER NOT NULL DEFAULT 0);
		INSERT INTO files (rel_path, filename, size) VALUES ('a.mkv', 'a.mkv', 5)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	files, err := s.Files(context.Background())
	if err != nil || len(files) != 1 || files[0].Size != 5 || files[0].ProbedAt != nil {
		t.Fatalf("%+v %v", files, err)
	}
	s.Close()
	if s2, err := Open(p); err != nil {
		t.Fatalf("reopen: %v", err)
	} else {
		s2.Close()
	}
}

func TestReconcileFiles(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	a := Scanned{RelPath: "Heat (1995) {tmdb-949} {edition-Director's Cut} [Remux]/x - pt2.mkv", Filename: "Heat (1995) {tmdb-949} {edition-Director's Cut} [Remux] - pt2.mkv", Size: 10, MTime: 1}
	b := Scanned{RelPath: "b.2001.mkv", Filename: "b.2001.mkv", Size: 20, MTime: 1}
	if added, removed, err := s.ReconcileFiles(ctx, []Scanned{a, b}, 100, nil); err != nil || added != 2 || removed != 0 {
		t.Fatalf("%d %d %v", added, removed, err)
	}
	w := 1920
	if err := s.SetProbe(ctx, b.RelPath, 20, &probe.Info{Width: &w, Height: &w, AudioChannels: []int{6, 2}, AudioCodecs: []string{"dts", "aac"}}, 101); err != nil {
		t.Fatal(err)
	}
	files, _ := s.Files(ctx)
	f := files[0]
	if f.ParsedTitle != "Heat" || *f.ParsedYear != 1995 || *f.Edition != "Director's Cut" || *f.QualityTag != "Remux" || *f.PartNumber != 2 {
		t.Errorf("parsed: %+v", f)
	}
	if files[1].AudioChannels[0] != 6 || files[1].AudioCodecs[1] != "aac" || *files[1].MovieType != "1080p Encode" {
		t.Errorf("probe: %+v", files[1])
	}
	b.Size = 21
	if added, removed, err := s.ReconcileFiles(ctx, []Scanned{b}, 200, nil); err != nil || added != 0 || removed != 1 {
		t.Fatalf("%d %d %v", added, removed, err)
	}
	files, _ = s.Files(ctx)
	if len(files) != 1 || files[0].FirstSeenAt != 100 || files[0].LastSeenAt != 200 || files[0].ProbedAt != nil {
		t.Errorf("after change: %+v", files)
	}
}

func TestTMDBAndUserState(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	s.ReconcileFiles(ctx, []Scanned{{RelPath: "a.mkv", Filename: "a.mkv", Size: 1}}, 1, nil)
	id := 10494
	if err := s.SetMatch(ctx, "a.mkv", &id, "search"); err != nil {
		t.Fatal(err)
	}
	if ids, _ := s.TMDBIDsNeedingDetails(ctx, 0); len(ids) != 1 || ids[0] != id {
		t.Fatalf("needing: %v", ids)
	}
	one, typ, d1, d2, imdb := 1, 3, "1997-08-15", "1998-02-28", "tt0156887"
	detail := &tmdb.Detail{ID: id, Title: "Perfect Blue", ReleaseDate: &d2, IMDbID: &imdb,
		Genres:              []tmdb.Named{{ID: 16, Name: "Animation"}},
		BelongsToCollection: &tmdb.Collection{ID: 5, Name: "Coll"},
		ReleaseDates:        &tmdb.ReleaseDates{Results: []tmdb.ReleaseDateGroup{{ISO: "US", ReleaseDates: []tmdb.ReleaseDate{{Type: &one, ReleaseDate: &d1}, {Type: &typ, ReleaseDate: &d2}}}}}}
	if err := s.UpsertTMDB(ctx, detail, 50); err != nil {
		t.Fatal(err)
	}
	m, _ := s.Movies(ctx)
	if pb := m[id]; pb == nil || *pb.Year != 1997 || *pb.ReleaseDate != d1 || pb.Genres[0] != "Animation" || pb.Collection.Name != "Coll" {
		t.Errorf("movie: %+v", m[id])
	}
	if ids, _ := s.TMDBIDsNeedingDetails(ctx, 10); len(ids) != 0 {
		t.Errorf("still needing: %v", ids)
	}
	if n, _ := s.MissingRatingsCount(ctx); n != 1 {
		t.Errorf("missing %d", n)
	}
	s.ReplaceIMDbRatings(ctx, map[string]Rating{imdb: {Rating: 7.9, Votes: 3}}, 60)
	if at, _ := s.IMDbUpdatedAt(ctx); at == nil || *at != 60 {
		t.Errorf("imdb at %v", at)
	}
	at, r := 70.0, 4
	s.SetWatched(ctx, id, &at)
	s.SetPersonalRating(ctx, id, &r)
	s.SetWatched(ctx, id, nil)
	u, _ := s.UserStates(ctx)
	if u[id].WatchedAt != nil || *u[id].PersonalRating != 4 {
		t.Errorf("user state %+v", u[id])
	}
}

func TestExtrasPreserveAddedAt(t *testing.T) {
	s, _ := open(t)
	ctx := context.Background()
	s.ReconcileFiles(ctx, []Scanned{{RelPath: "M/m.mkv", Filename: "m.mkv", Size: 1}}, 1, nil)
	id := 7
	s.SetMatch(ctx, "M/m.mkv", &id, "path")
	parent := "M/m.mkv"
	e := Extra{RelPath: "M/Other/x.mkv", ParentMovieRelPath: &parent, Category: "Other", Filename: "x.mkv", Size: 2}
	s.ReconcileExtras(ctx, []Extra{e}, 10, nil)
	s.ReconcileExtras(ctx, []Extra{e}, 20, nil)
	got, _ := s.Extras(ctx)
	if len(got) != 1 || got[0].AddedAt != 10 || *got[0].ParentTMDBID != 7 {
		t.Errorf("%+v", got)
	}
	s.ReconcileExtras(ctx, nil, 30, nil)
	if got, _ := s.Extras(ctx); len(got) != 0 {
		t.Errorf("not swept: %+v", got)
	}
}
