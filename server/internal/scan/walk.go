package scan

import (
	"context"
	"io/fs"
	"log/slog"
	"path"
	"path/filepath"
	"strings"

	"github.com/python2121/movie-stats/server/internal/media"
	"github.com/python2121/movie-stats/server/internal/store"
)

// Walked is one file the walk kept, path relative to the library root.
type Walked struct {
	RelPath  string
	Filename string
	Size     int64
	MTime    float64
}

type WalkResult struct {
	Movies    []Walked
	Extras    []Walked
	Subtitles []Walked
}

type kind int

const (
	kindOther kind = iota
	kindMovie
	kindExtra
	kindSubtitle
)

// classify is the walk's cataloguing rule for a regular file at a
// root-relative path; the reconcile's keep-if-still-on-disk check reuses it.
func classify(relPath, name string) kind {
	ext := media.Ext(name)
	switch {
	case media.MovieExtensions[ext] && (media.IsUnderExtrasFolder(relPath) || media.IsSampleName(name)):
		return kindExtra
	case media.MovieExtensions[ext]:
		return kindMovie
	case media.SubtitleExtensions[ext]:
		return kindSubtitle
	}
	return kindOther
}

// NAS housekeeping folders: Synology's @eaDir holds per-file thumbnails and
// metadata next to every video, #recycle / #snapshot are share-level.
var skipDirs = map[string]bool{"@eadir": true, "#recycle": true, "#snapshot": true, "lost+found": true}

// Walk lists the library without following symlinks. Hidden entries and NAS
// housekeeping folders are skipped; unreadable subfolders are logged and
// skipped, but an unreadable root is an error.
func Walk(ctx context.Context, root string, log *slog.Logger) (WalkResult, error) {
	var res WalkResult
	n := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if n++; n%512 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if p == root {
				return err
			}
			log.Warn("walk: skipping unreadable entry", "path", p, "err", err)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if p == root {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") || (d.IsDir() && skipDirs[strings.ToLower(name)]) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		k := classify(rel, name)
		if k == kindOther {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			log.Warn("walk: stat failed", "path", p, "err", err)
			return nil
		}
		w := Walked{RelPath: rel, Filename: name, Size: info.Size(), MTime: float64(info.ModTime().UnixNano()) / 1e9}
		switch k {
		case kindExtra:
			res.Extras = append(res.Extras, w)
		case kindMovie:
			res.Movies = append(res.Movies, w)
		default:
			res.Subtitles = append(res.Subtitles, w)
		}
		return nil
	})
	return res, err
}

// owningVideo ports SubtitleScanner/ExtrasScanner.owningVideo: walk up to
// the first directory directly containing main videos, then basename-prefix
// match → sole video → unattributed.
func owningVideo(relPath, filename string, videosByDir map[string][]Walked) *string {
	lower := strings.ToLower(filename)
	dir := path.Dir(relPath)
	for {
		if cands, ok := videosByDir[dir]; ok {
			for _, v := range cands {
				base := strings.ToLower(media.TrimExt(v.Filename))
				if base != "" && strings.HasPrefix(lower, base) {
					p := v.RelPath
					return &p
				}
			}
			if len(cands) == 1 {
				p := cands[0].RelPath
				return &p
			}
			return nil
		}
		if dir == "." || dir == "/" {
			return nil
		}
		dir = path.Dir(dir)
	}
}

func byDir(videos []Walked) map[string][]Walked {
	m := map[string][]Walked{}
	for _, v := range videos {
		d := path.Dir(v.RelPath)
		m[d] = append(m[d], v)
	}
	return m
}

func attributeSubtitles(subs, movies []Walked) []store.Subtitle {
	idx := byDir(movies)
	out := make([]store.Subtitle, 0, len(subs))
	for _, s := range subs {
		p := media.ParseSubtitle(s.Filename)
		out = append(out, store.Subtitle{
			RelPath:      s.RelPath,
			MovieRelPath: owningVideo(s.RelPath, s.Filename, idx),
			Filename:     s.Filename,
			Language:     optional(p.Lang),
			Descriptor:   optional(p.Descriptor),
			SDH:          p.SDH,
			Forced:       p.Forced,
			Format:       media.Ext(s.Filename),
		})
	}
	return out
}

func attributeExtras(extras, movies []Walked) []store.Extra {
	idx := byDir(movies)
	out := make([]store.Extra, 0, len(extras))
	for _, e := range extras {
		cat := media.ExtrasCategory(e.RelPath)
		if !media.IsUnderExtrasFolder(e.RelPath) {
			cat = "Sample"
		}
		x := store.Extra{
			RelPath:            e.RelPath,
			ParentMovieRelPath: owningVideo(e.RelPath, e.Filename, idx),
			Category:           cat,
			Filename:           e.Filename,
			Size:               e.Size,
		}
		// Quality variants sharing a wrapper leave its Featurettes/ etc.
		// unattributed; the wrapper's {tmdb-N} still says whose they are.
		if x.ParentMovieRelPath == nil {
			x.ParentTMDBID = media.TMDBIDFromRelPath(e.RelPath)
		}
		out = append(out, x)
	}
	return out
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
