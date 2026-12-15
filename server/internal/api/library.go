package api

import (
	"context"
	"encoding/base64"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/python2121/movie-stats/server/internal/media"
	"github.com/python2121/movie-stats/server/internal/rows"
	"github.com/python2121/movie-stats/server/internal/store"
)

// library is a read snapshot of the database, rebuilt when the store's
// generation moves. A few thousand rows; cheap to hold.
type library struct {
	gen       uint64
	files     []store.File
	movies    map[int]*store.Movie
	ratings   map[string]store.Rating
	users     map[int]store.UserState
	subtitles []store.Subtitle
	extras    []store.Extra
	rowFiles  []rows.File
	rowExtras []rows.Extra
}

type libraryCache struct {
	mu  sync.Mutex
	lib *library
}

func (c *libraryCache) get(ctx context.Context, st *store.Store) (*library, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	gen := st.Generation()
	if c.lib != nil && c.lib.gen == gen {
		return c.lib, nil
	}
	lib, err := loadLibrary(ctx, st)
	if err != nil {
		return nil, err
	}
	lib.gen = gen
	c.lib = lib
	return lib, nil
}

func loadLibrary(ctx context.Context, st *store.Store) (*library, error) {
	l := &library{}
	var err error
	if l.files, err = st.Files(ctx); err != nil {
		return nil, err
	}
	if l.movies, err = st.Movies(ctx); err != nil {
		return nil, err
	}
	if l.ratings, err = st.Ratings(ctx); err != nil {
		return nil, err
	}
	if l.users, err = st.UserStates(ctx); err != nil {
		return nil, err
	}
	if l.subtitles, err = st.Subtitles(ctx); err != nil {
		return nil, err
	}
	if l.extras, err = st.Extras(ctx); err != nil {
		return nil, err
	}
	for i, f := range l.files {
		rf := rows.File{
			Index: i, Path: f.RelPath, Filename: f.Filename, Size: f.Size, TMDBID: f.TMDBID,
			MovieType: f.MovieType, PartNumber: f.PartNumber, HDRFormat: f.HDRFormat,
			DolbyVision: f.DolbyVision, Is10Bit: f.Is10Bit, Bitrate: f.Bitrate, EffectiveYear: f.ParsedYear,
		}
		if f.Edition != nil {
			rf.Edition = *f.Edition
		}
		first := f.FirstSeenAt
		rf.FirstSeenAt = &first
		title := f.ParsedTitle
		if title == "" {
			title = f.Filename
		}
		year := f.ParsedYear
		if m := l.movie(f.TMDBID); m != nil {
			if m.Title != "" {
				title, year = m.Title, m.Year
			}
			if m.Year != nil {
				rf.EffectiveYear = m.Year
			}
			rf.RuntimeMinutes = m.Runtime
			if r, ok := l.rating(m); ok {
				v := r.Rating
				rf.IMDbRating = &v
			}
		}
		if f.ParsedTitle == "" && (f.TMDBID == nil || l.movie(f.TMDBID) == nil) {
			year = nil
		}
		rf.DisplayTitle = media.ParsedTitle{Title: title, Year: year}.DisplayName()
		if f.TMDBID != nil {
			rf.PersonalRating = l.users[*f.TMDBID].PersonalRating
		}
		l.rowFiles = append(l.rowFiles, rf)
	}
	for i, e := range l.extras {
		l.rowExtras = append(l.rowExtras, rows.Extra{Index: i, Filename: e.Filename, ParentTMDBID: e.ParentTMDBID})
	}
	return l, nil
}

func (l *library) movie(id *int) *store.Movie {
	if id == nil {
		return nil
	}
	return l.movies[*id]
}

func (l *library) rating(m *store.Movie) (store.Rating, bool) {
	if m == nil || m.IMDbID == nil {
		return store.Rating{}, false
	}
	r, ok := l.ratings[*m.IMDbID]
	return r, ok
}

func (l *library) build(mode rows.SortMode) []rows.Row {
	return rows.Build(l.rowFiles, l.rowExtras, mode)
}

// Row ids: "t<tmdbId>" for a matched movie's standard edition,
// "t<tmdbId>.<base64url(edition)>" for other editions (the row key is
// (tmdb id, edition), so the id must carry both), "f<base64url(rel_path)>"
// for unmatched files. base64url is unpadded.
func rowID(r rows.Row) string {
	rep := r.Representative
	if rep.TMDBID == nil {
		return fileID(rep.Path)
	}
	id := "t" + strconv.Itoa(*rep.TMDBID)
	if ed := editionKey(rep.Edition); ed != "" {
		id += "." + base64.RawURLEncoding.EncodeToString([]byte(ed))
	}
	return id
}

func fileID(relPath string) string {
	return "f" + base64.RawURLEncoding.EncodeToString([]byte(relPath))
}

func editionKey(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

var errBadID = errors.New("malformed movie id")

func decodeB64(s string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.URLEncoding.DecodeString(s)
}

// parsedID is a decoded row id.
type parsedID struct {
	tmdbID  int
	edition string
	relPath string
}

func parseID(id string) (parsedID, error) {
	switch {
	case strings.HasPrefix(id, "t"):
		num, ed, hasEd := strings.Cut(id[1:], ".")
		n, err := strconv.Atoi(num)
		if err != nil || n <= 0 {
			return parsedID{}, errBadID
		}
		p := parsedID{tmdbID: n}
		if hasEd {
			b, err := decodeB64(ed)
			if err != nil || len(b) == 0 {
				return parsedID{}, errBadID
			}
			p.edition = string(b)
		}
		return p, nil
	case strings.HasPrefix(id, "f"):
		b, err := decodeB64(id[1:])
		if err != nil || len(b) == 0 {
			return parsedID{}, errBadID
		}
		return parsedID{relPath: string(b)}, nil
	}
	return parsedID{}, errBadID
}

func (l *library) find(id string) (rows.Row, bool, error) {
	p, err := parseID(id)
	if err != nil {
		return rows.Row{}, false, err
	}
	for _, r := range l.build(rows.SortSize) {
		rep := r.Representative
		if p.relPath != "" {
			if rep.TMDBID == nil && rep.Path == p.relPath {
				return r, true, nil
			}
			continue
		}
		if rep.TMDBID != nil && *rep.TMDBID == p.tmdbID && editionKey(rep.Edition) == editionKey(p.edition) {
			return r, true, nil
		}
	}
	return rows.Row{}, false, nil
}

func isoTime(t *float64) *string {
	if t == nil || *t == 0 {
		return nil
	}
	s := time.Unix(0, int64(*t*1e9)).UTC().Format(time.RFC3339)
	return &s
}

type summary struct {
	ID                  string   `json:"id"`
	TMDBID              *int     `json:"tmdbId"`
	Title               string   `json:"title"`
	Year                *int     `json:"year"`
	PosterPath          *string  `json:"posterPath"`
	IMDbRating          *float64 `json:"imdbRating"`
	IMDbVotes           *int     `json:"imdbVotes"`
	TMDBRating          *float64 `json:"tmdbRating"`
	Runtime             *int     `json:"runtime"`
	Genres              []string `json:"genres"`
	BestType            *string  `json:"bestType"`
	MovieTypes          []string `json:"movieTypes"`
	HDRFormats          []string `json:"hdrFormats"`
	DolbyVision         bool     `json:"dolbyVision"`
	Is10Bit             bool     `json:"is10Bit"`
	Resolution          *string  `json:"resolution"`
	VideoCodec          *string  `json:"videoCodec"`
	TotalSize           int64    `json:"totalSize"`
	FileCount           int      `json:"fileCount"`
	PartCount           int      `json:"partCount"`
	QualityVariantCount int      `json:"qualityVariantCount"`
	IsMultiPart         bool     `json:"isMultiPart"`
	Edition             *string  `json:"edition"`
	FirstRelPath        string   `json:"firstRelPath"`
	AddedAt             *string  `json:"addedAt"`
	PersonalRating      *int     `json:"personalRating"`
	Bitrate             *int64   `json:"bitrate"`
	SearchText          string   `json:"searchText"`
}

func optStr(s string, ok bool) *string {
	if !ok || s == "" {
		return nil
	}
	return &s
}

func (l *library) summary(r rows.Row) summary {
	rep := r.Representative
	f := l.files[rep.Index]
	m := l.movie(rep.TMDBID)
	s := summary{
		ID: rowID(r), TMDBID: rep.TMDBID, Year: rep.EffectiveYear, Genres: []string{},
		BestType: r.BestMovieType(), MovieTypes: r.MovieTypes(), HDRFormats: r.HDRFormats(),
		DolbyVision: r.AnyDolbyVision(), Is10Bit: r.Any10Bit(), TotalSize: r.TotalSize(),
		FileCount: r.FileCount(), PartCount: len(r.PartNumbers()), QualityVariantCount: r.QualityVariantCount(),
		IsMultiPart: r.IsMultiPart(), Edition: optStr(strings.TrimSpace(rep.Edition), true),
		FirstRelPath: r.AllFiles[0].Path, AddedAt: isoTime(rep.FirstSeenAt),
		PersonalRating: rep.PersonalRating, Bitrate: rep.Bitrate, Runtime: rep.RuntimeMinutes,
		SearchText: l.searchText(r),
	}
	s.Title = f.ParsedTitle
	if s.Title == "" {
		s.Title = f.Filename
	}
	if m != nil {
		if m.Title != "" {
			s.Title = m.Title
		}
		s.PosterPath, s.TMDBRating, s.Genres = m.PosterPath, m.VoteAverage, m.Genres
		if r, ok := l.rating(m); ok {
			v, n := r.Rating, r.Votes
			s.IMDbRating, s.IMDbVotes = &v, &n
		}
	}
	s.Resolution = optStr(media.ResolutionLabel(f.Width, f.Height))
	if f.VideoCodec != nil {
		v := media.VideoCodecLabel(*f.VideoCodec)
		s.VideoCodec = &v
	}
	return s
}

// searchText is everything `q` matches, lowercased and newline-joined so
// the web UI can filter the cached list without a round trip; no query term
// holds whitespace, so a term can't match across two fields.
func (l *library) searchText(r rows.Row) string {
	var parts []string
	seen := map[string]bool{}
	add := func(s string) {
		if s = strings.ToLower(s); s != "" && !seen[s] {
			seen[s] = true
			parts = append(parts, s)
		}
	}
	if m := l.movie(r.Representative.TMDBID); m != nil {
		add(m.Title)
		if m.OriginalTitle != nil {
			add(*m.OriginalTitle)
		}
	}
	for _, f := range r.AllFiles {
		add(f.Filename)
		add(l.files[f.Index].ParsedTitle)
	}
	return strings.Join(parts, "\n")
}

type track struct {
	Codec    string  `json:"codec"`
	Channels *string `json:"channels,omitempty"`
	Language string  `json:"language"`
}

type fileInfo struct {
	RelPath         string  `json:"relPath"`
	Filename        string  `json:"filename"`
	Size            int64   `json:"size"`
	MovieType       *string `json:"movieType"`
	Resolution      *string `json:"resolution"`
	Width           *int    `json:"width"`
	Height          *int    `json:"height"`
	DurationLabel   *string `json:"durationLabel"`
	BitrateLabel    *string `json:"bitrateLabel"`
	VideoCodec      *string `json:"videoCodec"`
	Container       *string `json:"container"`
	PixFmt          *string `json:"pixFmt"`
	Is10Bit         bool    `json:"is10Bit"`
	HDRFormat       *string `json:"hdrFormat"`
	DolbyVision     bool    `json:"dolbyVision"`
	AudioSummary    *string `json:"audioSummary"`
	SubtitleSummary *string `json:"subtitleSummary"`
	AudioTracks     []track `json:"audioTracks"`
	SubtitleTracks  []track `json:"subtitleTracks"`
	Edition         *string `json:"edition"`
	QualityTag      *string `json:"qualityTag"`
	PartNumber      *int    `json:"partNumber"`
	ProbedAt        *string `json:"probedAt"`
	ProbeError      *string `json:"probeError"`
}

func at[T any](s []T, i int, def T) T {
	if i < len(s) {
		return s[i]
	}
	return def
}

func newFileInfo(f store.File) fileInfo {
	fi := fileInfo{
		RelPath: f.RelPath, Filename: f.Filename, Size: f.Size, MovieType: f.MovieType,
		Width: f.Width, Height: f.Height, Container: f.Container, PixFmt: f.PixFmt, Is10Bit: f.Is10Bit,
		HDRFormat: f.HDRFormat, DolbyVision: f.DolbyVision, Edition: f.Edition, QualityTag: f.QualityTag,
		PartNumber: f.PartNumber, ProbedAt: isoTime(f.ProbedAt), ProbeError: f.ProbeError,
		AudioTracks: []track{}, SubtitleTracks: []track{},
	}
	fi.Resolution = optStr(media.ResolutionLabel(f.Width, f.Height))
	fi.DurationLabel = optStr(media.DurationLabel(f.Duration))
	fi.BitrateLabel = optStr(media.BitrateLabel(f.Bitrate))
	if f.VideoCodec != nil {
		v := media.VideoCodecLabel(*f.VideoCodec)
		fi.VideoCodec = &v
	}
	if f.ProbedAt != nil && f.ProbeError == nil {
		t := media.Tracks{
			AudioTracks: f.AudioTracks, AudioCodecs: f.AudioCodecs, AudioChannels: f.AudioChannels,
			AudioLanguages: f.AudioLanguages, SubtitleTracks: f.SubtitleTracks,
			SubtitleCodecs: f.SubtitleCodecs, SubtitleLanguages: f.SubtitleLanguages,
		}
		a, s := media.AudioTracksSummary(t), media.SubtitleTracksSummary(t)
		fi.AudioSummary, fi.SubtitleSummary = &a, &s
	}
	for i, c := range f.AudioCodecs {
		tr := track{Codec: media.AudioCodecLabel(c), Language: at(f.AudioLanguages, i, "und")}
		tr.Channels = optStr(media.ChannelLabel(at(f.AudioChannels, i, 0)), true)
		fi.AudioTracks = append(fi.AudioTracks, tr)
	}
	for i, c := range f.SubtitleCodecs {
		fi.SubtitleTracks = append(fi.SubtitleTracks, track{Codec: media.SubtitleCodecLabel(c), Language: at(f.SubtitleLanguages, i, "und")})
	}
	return fi
}

type subtitleInfo struct {
	RelPath    string  `json:"relPath"`
	Filename   string  `json:"filename"`
	Language   *string `json:"language"`
	Descriptor *string `json:"descriptor"`
	SDH        bool    `json:"sdh"`
	Forced     bool    `json:"forced"`
	Format     string  `json:"format"`
}

type extraInfo struct {
	RelPath  string `json:"relPath"`
	Filename string `json:"filename"`
	Category string `json:"category"`
	Size     int64  `json:"size"`
}

type detail struct {
	summary
	Overview      *string           `json:"overview"`
	Tagline       *string           `json:"tagline"`
	OriginalTitle *string           `json:"originalTitle"`
	ReleaseDate   *string           `json:"releaseDate"`
	BackdropPath  *string           `json:"backdropPath"`
	Companies     []string          `json:"companies"`
	Countries     []string          `json:"countries"`
	Collection    *store.Collection `json:"collection"`
	IMDbID        *string           `json:"imdbId"`
	Files         []fileInfo        `json:"files"`
	Subtitles     []subtitleInfo    `json:"subtitles"`
	Extras        []extraInfo       `json:"extras"`
}

func (l *library) detail(r rows.Row) detail {
	d := detail{summary: l.summary(r), Companies: []string{}, Countries: []string{},
		Files: []fileInfo{}, Subtitles: []subtitleInfo{}, Extras: []extraInfo{}}
	if m := l.movie(r.Representative.TMDBID); m != nil {
		d.Overview, d.Tagline, d.OriginalTitle, d.ReleaseDate = m.Overview, m.Tagline, m.OriginalTitle, m.ReleaseDate
		d.BackdropPath, d.Companies, d.Countries, d.Collection, d.IMDbID = m.BackdropPath, m.Companies, m.Countries, m.Collection, m.IMDbID
	}
	inRow := map[string]bool{}
	for _, f := range r.AllFiles {
		inRow[f.Path] = true
		d.Files = append(d.Files, newFileInfo(l.files[f.Index]))
	}
	for _, s := range l.subtitles {
		if s.MovieRelPath != nil && inRow[*s.MovieRelPath] {
			d.Subtitles = append(d.Subtitles, subtitleInfo{RelPath: s.RelPath, Filename: s.Filename, Language: s.Language,
				Descriptor: s.Descriptor, SDH: s.SDH, Forced: s.Forced, Format: s.Format})
		}
	}
	// Matched rows take every extra for the TMDB id (rows.Build); unmatched
	// rows take extras attributed to the file itself.
	seen := map[int]bool{}
	for _, e := range r.Extras {
		seen[e.Index] = true
	}
	for i, e := range l.extras {
		if !seen[i] && r.Representative.TMDBID == nil && e.ParentMovieRelPath != nil && inRow[*e.ParentMovieRelPath] {
			seen[i] = true
			r.Extras = append(r.Extras, rows.Extra{Index: i, Filename: e.Filename})
		}
	}
	for _, x := range r.Extras {
		e := l.extras[x.Index]
		d.Extras = append(d.Extras, extraInfo{RelPath: e.RelPath, Filename: e.Filename, Category: e.Category, Size: e.Size})
	}
	return d
}

type bucket struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

type insights struct {
	Decades          []bucket `json:"decades"`
	Genres           []bucket `json:"genres"`
	Types            []bucket `json:"types"`
	IMDbHistogram    []bucket `json:"imdbHistogram"`
	TotalSize        int64    `json:"totalSize"`
	HDRCount         int      `json:"hdrCount"`
	DolbyVisionCount int      `json:"dolbyVisionCount"`
}

var histogramLabels = []string{"<5", "5–6", "6–7", "7–8", "8–9", "9+"}

func histogramIndex(r float64) int {
	switch {
	case r < 5:
		return 0
	case r >= 9:
		return 5
	}
	return int(r) - 4
}

func (l *library) insights() insights {
	var in insights
	decades, genres, types := map[int]int{}, map[string]int{}, map[string]int{}
	hist := make([]int, len(histogramLabels))
	for _, r := range l.build(rows.SortSize) {
		rep := r.Representative
		if rep.EffectiveYear != nil {
			decades[*rep.EffectiveYear/10*10]++
		}
		if m := l.movie(rep.TMDBID); m != nil {
			for _, g := range m.Genres {
				genres[g]++
			}
		}
		t := string(media.Unknown)
		if b := r.BestMovieType(); b != nil {
			t = *b
		}
		types[t]++
		if rep.IMDbRating != nil {
			hist[histogramIndex(*rep.IMDbRating)]++
		}
		if len(r.HDRFormats()) > 0 {
			in.HDRCount++
		}
		if r.AnyDolbyVision() {
			in.DolbyVisionCount++
		}
	}
	for _, f := range l.files {
		in.TotalSize += f.Size
	}
	keys := make([]int, 0, len(decades))
	for k := range decades {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	in.Decades = []bucket{}
	for _, k := range keys {
		in.Decades = append(in.Decades, bucket{strconv.Itoa(k) + "s", decades[k]})
	}
	in.Genres = []bucket{}
	for g, n := range genres {
		in.Genres = append(in.Genres, bucket{g, n})
	}
	sort.Slice(in.Genres, func(i, j int) bool {
		if in.Genres[i].Count != in.Genres[j].Count {
			return in.Genres[i].Count > in.Genres[j].Count
		}
		return in.Genres[i].Label < in.Genres[j].Label
	})
	in.Types = []bucket{}
	for _, t := range media.AllMovieTypes {
		if n := types[string(t)]; n > 0 {
			in.Types = append(in.Types, bucket{string(t), n})
		}
	}
	for i, lbl := range histogramLabels {
		in.IMDbHistogram = append(in.IMDbHistogram, bucket{lbl, hist[i]})
	}
	return in
}

type unmatched struct {
	ID          string `json:"id"`
	RelPath     string `json:"relPath"`
	Filename    string `json:"filename"`
	ParsedTitle string `json:"parsedTitle"`
	ParsedYear  *int   `json:"parsedYear"`
	Size        int64  `json:"size"`
}

func (l *library) unmatched() []unmatched {
	out := []unmatched{}
	for _, f := range l.files {
		if f.TMDBID != nil {
			continue
		}
		out = append(out, unmatched{ID: fileID(f.RelPath), RelPath: f.RelPath, Filename: f.Filename,
			ParsedTitle: f.ParsedTitle, ParsedYear: f.ParsedYear, Size: f.Size})
	}
	return out
}
