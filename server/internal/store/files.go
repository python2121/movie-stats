package store

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"github.com/python2121/movie-stats/server/internal/media"
	"github.com/python2121/movie-stats/server/internal/probe"
)

// Scanned is one movie video found by the walk.
type Scanned struct {
	RelPath  string
	Filename string
	Size     int64
	MTime    float64
}

type File struct {
	RelPath           string
	Filename          string
	Size              int64
	MTime             float64
	FirstSeenAt       float64
	LastSeenAt        float64
	ParsedTitle       string
	ParsedYear        *int
	TMDBID            *int
	MatchSource       *string
	Edition           *string
	QualityTag        *string
	PartNumber        *int
	Width, Height     *int
	Duration          *float64
	Bitrate           *int64
	VideoCodec        *string
	Container         *string
	PixFmt            *string
	Is10Bit           bool
	HDRFormat         *string
	DolbyVision       bool
	VideoTracks       int
	AudioTracks       int
	SubtitleTracks    int
	AudioCodecs       []string
	AudioChannels     []int
	AudioLanguages    []string
	SubtitleCodecs    []string
	SubtitleLanguages []string
	MovieType         *string
	ProbedAt          *float64
	ProbeError        *string
	SearchAttemptedAt *float64
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Verify is asked, for a row the walk didn't report, whether its file is in
// fact still on disk; a true answer spares the row. nil never spares.
type Verify func(relPath string) bool

func (keep Verify) spares(relPath string) bool { return keep != nil && keep(relPath) }

// ReconcileFiles upserts the walk's movie videos and deletes rows whose file
// is gone. first_seen_at is set once; a size or mtime change clears
// probed_at so the file is re-probed.
func (s *Store) ReconcileFiles(ctx context.Context, scanned []Scanned, now float64, keep Verify) (added, removed int, err error) {
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		existing := map[string][2]float64{}
		rows, err := tx.QueryContext(ctx, "SELECT rel_path, size, mtime FROM files")
		if err != nil {
			return err
		}
		for rows.Next() {
			var p string
			var size int64
			var mtime float64
			if err := rows.Scan(&p, &size, &mtime); err != nil {
				rows.Close()
				return err
			}
			existing[p] = [2]float64{float64(size), mtime}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		ins, err := tx.PrepareContext(ctx, `INSERT INTO files
			(rel_path, filename, size, mtime, first_seen_at, last_seen_at, parsed_title, parsed_year, edition, quality_tag, part_number)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return err
		}
		defer ins.Close()
		changed, err := tx.PrepareContext(ctx, `UPDATE files SET size = ?, mtime = ?, last_seen_at = ?, probed_at = NULL, probe_error = NULL WHERE rel_path = ?`)
		if err != nil {
			return err
		}
		defer changed.Close()
		seen, err := tx.PrepareContext(ctx, `UPDATE files SET last_seen_at = ? WHERE rel_path = ?`)
		if err != nil {
			return err
		}
		defer seen.Close()

		seenNow := make(map[string]bool, len(scanned))
		for _, f := range scanned {
			seenNow[f.RelPath] = true
			old, ok := existing[f.RelPath]
			switch {
			case !ok:
				p := media.ParseTitle(f.Filename)
				var part any
				if p.PartNumber != nil {
					part = *p.PartNumber
				}
				var year any
				if p.Year != nil {
					year = *p.Year
				}
				if _, err := ins.ExecContext(ctx, f.RelPath, f.Filename, f.Size, f.MTime, now, now, p.Title, year,
					nullStr(media.Edition(f.Filename)), nullStr(media.QualityTag(f.Filename)), part); err != nil {
					return err
				}
				added++
			case int64(old[0]) != f.Size || old[1] != f.MTime:
				if _, err := changed.ExecContext(ctx, f.Size, f.MTime, now, f.RelPath); err != nil {
					return err
				}
			default:
				if _, err := seen.ExecContext(ctx, now, f.RelPath); err != nil {
					return err
				}
			}
		}
		for p := range existing {
			if seenNow[p] || keep.spares(p) {
				continue
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM files WHERE rel_path = ?", p); err != nil {
				return err
			}
			removed++
		}
		return nil
	})
	return added, removed, err
}

func (s *Store) FileCount(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM files").Scan(&n)
	return n, err
}

const fileColumns = `rel_path, filename, size, mtime, first_seen_at, last_seen_at, parsed_title, parsed_year,
	tmdb_id, match_source, edition, quality_tag, part_number, width, height, duration, bitrate, video_codec,
	container, pix_fmt, is_10bit, hdr_format, has_dolby_vision, video_tracks, audio_tracks, subtitle_tracks,
	audio_codecs, audio_channels, audio_languages, subtitle_codecs, subtitle_languages, movie_type, probed_at,
	probe_error, search_attempted_at`

func scanFile(sc interface{ Scan(...any) error }) (File, error) {
	var f File
	var first, last sql.NullFloat64
	var ac, ach, al, sc2, sl sql.NullString
	err := sc.Scan(&f.RelPath, &f.Filename, &f.Size, &f.MTime, &first, &last, &f.ParsedTitle, &f.ParsedYear,
		&f.TMDBID, &f.MatchSource, &f.Edition, &f.QualityTag, &f.PartNumber, &f.Width, &f.Height, &f.Duration,
		&f.Bitrate, &f.VideoCodec, &f.Container, &f.PixFmt, &f.Is10Bit, &f.HDRFormat, &f.DolbyVision,
		&f.VideoTracks, &f.AudioTracks, &f.SubtitleTracks, &ac, &ach, &al, &sc2, &sl, &f.MovieType,
		&f.ProbedAt, &f.ProbeError, &f.SearchAttemptedAt)
	f.FirstSeenAt, f.LastSeenAt = first.Float64, last.Float64
	f.AudioCodecs, f.AudioLanguages = splitList(ac), splitList(al)
	f.SubtitleCodecs, f.SubtitleLanguages = splitList(sc2), splitList(sl)
	for _, c := range splitList(ach) {
		n, _ := strconv.Atoi(c)
		f.AudioChannels = append(f.AudioChannels, n)
	}
	if f.AudioChannels == nil {
		f.AudioChannels = []int{}
	}
	return f, err
}

func splitList(s sql.NullString) []string {
	if !s.Valid || s.String == "" {
		return []string{}
	}
	return strings.Split(s.String, ",")
}

func (s *Store) Files(ctx context.Context) ([]File, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+fileColumns+" FROM files ORDER BY rel_path")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []File
	for rows.Next() {
		f, err := scanFile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) PendingProbe(ctx context.Context) ([]File, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+fileColumns+" FROM files WHERE probed_at IS NULL ORDER BY rel_path")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []File
	for rows.Next() {
		f, err := scanFile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) SetMatch(ctx context.Context, relPath string, tmdbID *int, source string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE files SET tmdb_id = ?, match_source = ? WHERE rel_path = ?`, tmdbID, nullStr(source), relPath)
	if err == nil {
		_, err = s.db.ExecContext(ctx, `UPDATE extras SET parent_tmdb_id = ? WHERE parent_movie_rel_path = ?`, tmdbID, relPath)
	}
	s.bump()
	return err
}

func (s *Store) MarkSearchAttempted(ctx context.Context, relPath string, at float64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE files SET search_attempted_at = ? WHERE rel_path = ?`, at, relPath)
	return err
}

func joinInts(v []int) string {
	parts := make([]string, len(v))
	for i, n := range v {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ",")
}

// SetProbe stores a successful probe and its classification. The size guard
// skips the write if the file changed while ffprobe ran.
func (s *Store) SetProbe(ctx context.Context, relPath string, size int64, info *probe.Info, at float64) error {
	mt := string(media.Classify(info.Width, info.Height, info.VideoCodec, size))
	_, err := s.db.ExecContext(ctx, `UPDATE files SET width = ?, height = ?, duration = ?, bitrate = ?, video_codec = ?,
		container = ?, pix_fmt = ?, is_10bit = ?, hdr_format = ?, has_dolby_vision = ?, video_tracks = ?,
		audio_tracks = ?, subtitle_tracks = ?, audio_codecs = ?, audio_channels = ?, audio_languages = ?,
		subtitle_codecs = ?, subtitle_languages = ?, movie_type = ?, probed_at = ?, probe_error = NULL
		WHERE rel_path = ? AND size = ?`,
		info.Width, info.Height, info.Duration, info.Bitrate, info.VideoCodec, info.Container, info.PixFmt,
		info.Is10Bit, info.HDRFormat, info.DolbyVision, info.VideoTracks, info.AudioTracks, info.SubtitleTracks,
		strings.Join(info.AudioCodecs, ","), joinInts(info.AudioChannels), strings.Join(info.AudioLanguages, ","),
		strings.Join(info.SubtitleCodecs, ","), strings.Join(info.SubtitleLanguages, ","), mt, at, relPath, size)
	s.bump()
	return err
}

// SetProbeError stamps probed_at anyway so a broken file isn't retried every
// pass; a size/mtime change clears it.
func (s *Store) SetProbeError(ctx context.Context, relPath string, msg string, at float64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE files SET probed_at = ?, probe_error = ?, movie_type = ? WHERE rel_path = ?`,
		at, msg, string(media.Unknown), relPath)
	s.bump()
	return err
}

// ProbeCounts is (probed, total) over every file.
func (s *Store) ProbeCounts(ctx context.Context) (probed, total int, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT COUNT(probed_at), COUNT(*) FROM files").Scan(&probed, &total)
	return
}
