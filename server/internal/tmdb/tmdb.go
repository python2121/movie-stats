// Package tmdb is a small TMDB v3 client: search, details with
// release_dates, and the preferred-release-date rule from TMDBService.swift.
package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type SearchResult struct {
	ID            int      `json:"id"`
	Title         string   `json:"title"`
	OriginalTitle *string  `json:"original_title"`
	ReleaseDate   *string  `json:"release_date"`
	Overview      *string  `json:"overview"`
	VoteAverage   *float64 `json:"vote_average"`
	VoteCount     *int     `json:"vote_count"`
	PosterPath    *string  `json:"poster_path"`
}

// Year is the search endpoint's year (first four chars of release_date).
func (r SearchResult) Year() *string {
	if r.ReleaseDate == nil || len(*r.ReleaseDate) < 4 {
		return nil
	}
	y := (*r.ReleaseDate)[:4]
	return &y
}

type Named struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Country struct {
	ISO  string `json:"iso_3166_1"`
	Name string `json:"name"`
}

type Language struct {
	ISO         string  `json:"iso_639_1"`
	Name        string  `json:"name"`
	EnglishName *string `json:"english_name"`
}

type Collection struct {
	ID           int     `json:"id"`
	Name         string  `json:"name"`
	PosterPath   *string `json:"poster_path"`
	BackdropPath *string `json:"backdrop_path"`
}

type ReleaseDate struct {
	Certification *string `json:"certification"`
	Note          *string `json:"note"`
	ReleaseDate   *string `json:"release_date"`
	Type          *int    `json:"type"`
}

type ReleaseDateGroup struct {
	ISO          string        `json:"iso_3166_1"`
	ReleaseDates []ReleaseDate `json:"release_dates"`
}

type ReleaseDates struct {
	Results []ReleaseDateGroup `json:"results"`
}

type Detail struct {
	ID                  int           `json:"id"`
	IMDbID              *string       `json:"imdb_id"`
	Title               string        `json:"title"`
	OriginalTitle       *string       `json:"original_title"`
	Tagline             *string       `json:"tagline"`
	Overview            *string       `json:"overview"`
	ReleaseDate         *string       `json:"release_date"`
	Runtime             *int          `json:"runtime"`
	VoteAverage         *float64      `json:"vote_average"`
	VoteCount           *int          `json:"vote_count"`
	BackdropPath        *string       `json:"backdrop_path"`
	PosterPath          *string       `json:"poster_path"`
	Genres              []Named       `json:"genres"`
	ProductionCompanies []Named       `json:"production_companies"`
	ProductionCountries []Country     `json:"production_countries"`
	SpokenLanguages     []Language    `json:"spoken_languages"`
	BelongsToCollection *Collection   `json:"belongs_to_collection"`
	ReleaseDates        *ReleaseDates `json:"release_dates"`
}

// PreferredReleaseDate is the earliest premiere / theatrical-limited /
// theatrical date across all countries, falling back to release_date.
func PreferredReleaseDate(rd *ReleaseDates, releaseDate *string) *string {
	var earliest *string
	if rd != nil {
		for _, g := range rd.Results {
			for _, e := range g.ReleaseDates {
				if e.Type == nil || *e.Type < 1 || *e.Type > 3 || e.ReleaseDate == nil || *e.ReleaseDate == "" {
					continue
				}
				// ISO dates sort lexicographically the same as chronologically.
				if earliest == nil || *e.ReleaseDate < *earliest {
					d := *e.ReleaseDate
					earliest = &d
				}
			}
		}
	}
	if earliest != nil {
		return earliest
	}
	return releaseDate
}

func (d *Detail) PreferredReleaseDate() *string {
	return PreferredReleaseDate(d.ReleaseDates, d.ReleaseDate)
}

func (d *Detail) Year() *int {
	src := d.PreferredReleaseDate()
	if src == nil || len(*src) < 4 {
		return nil
	}
	y, err := strconv.Atoi((*src)[:4])
	if err != nil {
		return nil
	}
	return &y
}

var ErrNoKey = errors.New("no TMDB API key configured")

type HTTPError struct {
	Status int
	Body   string
}

func (e *HTTPError) Error() string { return fmt.Sprintf("TMDB HTTP %d: %s", e.Status, e.Body) }

// Client serialises requests (one in flight) and backs off on 429. The key
// is read per request, so a key saved in Settings applies without a restart.
type Client struct {
	key     func() string
	BaseURL string
	HTTP    *http.Client
	mu      sync.Mutex
}

func New(key string) *Client {
	key = strings.TrimSpace(key)
	return NewDynamic(func() string { return key })
}

func NewDynamic(key func() string) *Client {
	return &Client{
		key:     key,
		BaseURL: "https://api.themoviedb.org/3",
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) currentKey() string { return strings.TrimSpace(c.key()) }

func (c *Client) Configured() bool { return c != nil && c.currentKey() != "" }

// v4 bearer tokens are ~200-char JWTs; v3 keys are 32 hex chars.
func isBearer(key string) bool { return strings.Contains(key, ".") && len(key) > 100 }

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	return c.getWithKey(ctx, c.currentKey(), path, q, out)
}

// Test checks a key against /configuration without touching the stored one;
// an empty key tests the current key.
func (c *Client) Test(ctx context.Context, key string) error {
	if key = strings.TrimSpace(key); key == "" {
		key = c.currentKey()
	}
	var out struct {
		Images json.RawMessage `json:"images"`
	}
	return c.getWithKey(ctx, key, "/configuration", url.Values{}, &out)
}

func (c *Client) getWithKey(ctx context.Context, key, path string, q url.Values, out any) error {
	if key == "" {
		return ErrNoKey
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	bearer := isBearer(key)
	if !bearer {
		q.Set("api_key", key)
	}
	u := c.BaseURL + path + "?" + q.Encode()
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return redact(err, key)
		}
		req.Header.Set("Accept", "application/json")
		if bearer {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return redact(err, key)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if err != nil {
			return redact(err, key)
		}
		if resp.StatusCode == http.StatusTooManyRequests && attempt < 5 {
			wait := time.Duration(1<<attempt) * time.Second
			if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
				wait = time.Duration(s) * time.Second
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			if len(body) > 400 {
				body = body[:400]
			}
			return &HTTPError{Status: resp.StatusCode, Body: strings.ReplaceAll(string(body), key, "<key>")}
		}
		return json.Unmarshal(body, out)
	}
}

// redact strips the key from a transport error: *url.Error quotes the full
// request URL, query string (and so a v3 api_key) included, and these errors
// end up in logs and API responses.
func redact(err error, key string) error {
	if err == nil || !strings.Contains(err.Error(), key) {
		return err
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return &url.Error{Op: ue.Op, URL: strings.ReplaceAll(ue.URL, key, "<key>"), Err: redact(ue.Err, key)}
	}
	return errors.New(strings.ReplaceAll(err.Error(), key, "<key>"))
}

// Search mirrors TMDBService.searchMovies: one query, retried once with
// diacritics stripped when the first returns nothing (TMDB's search misses
// "Le Samouraï" but finds "Le Samourai").
func (c *Client) Search(ctx context.Context, title string, year *int) ([]SearchResult, error) {
	res, err := c.rawSearch(ctx, title, year)
	if err != nil || len(res) > 0 {
		return res, err
	}
	stripped := StripDiacritics(title)
	if stripped == title {
		return res, nil
	}
	return c.rawSearch(ctx, stripped, year)
}

func (c *Client) rawSearch(ctx context.Context, title string, year *int) ([]SearchResult, error) {
	q := url.Values{"query": {title}, "include_adult": {"false"}, "language": {"en-US"}}
	if year != nil {
		q.Set("year", strconv.Itoa(*year))
	}
	var out struct {
		Results []SearchResult `json:"results"`
	}
	if err := c.get(ctx, "/search/movie", q, &out); err != nil {
		return nil, err
	}
	return out.Results, nil
}

func (c *Client) Details(ctx context.Context, id int) (*Detail, error) {
	q := url.Values{"language": {"en-US"}, "append_to_response": {"release_dates"}}
	var d Detail
	if err := c.get(ctx, "/movie/"+strconv.Itoa(id), q, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

var diacritics = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ã", "a", "ä", "a", "å", "a", "ā", "a", "ă", "a", "ą", "a",
	"À", "A", "Á", "A", "Â", "A", "Ã", "A", "Ä", "A", "Å", "A", "Ā", "A",
	"ç", "c", "ć", "c", "č", "c", "Ç", "C", "Ć", "C", "Č", "C",
	"ď", "d", "Ď", "D",
	"è", "e", "é", "e", "ê", "e", "ë", "e", "ē", "e", "ė", "e", "ę", "e", "ě", "e",
	"È", "E", "É", "E", "Ê", "E", "Ë", "E", "Ē", "E", "Ě", "E",
	"ì", "i", "í", "i", "î", "i", "ï", "i", "ī", "i", "Ì", "I", "Í", "I", "Î", "I", "Ï", "I",
	"ñ", "n", "ń", "n", "ň", "n", "Ñ", "N", "Ń", "N", "Ň", "N",
	"ò", "o", "ó", "o", "ô", "o", "õ", "o", "ö", "o", "ō", "o", "ő", "o",
	"Ò", "O", "Ó", "O", "Ô", "O", "Õ", "O", "Ö", "O", "Ő", "O",
	"ř", "r", "Ř", "R", "ś", "s", "š", "s", "ş", "s", "Ś", "S", "Š", "S", "Ş", "S",
	"ť", "t", "ţ", "t", "Ť", "T",
	"ù", "u", "ú", "u", "û", "u", "ü", "u", "ū", "u", "ů", "u", "ű", "u",
	"Ù", "U", "Ú", "U", "Û", "U", "Ü", "U", "Ů", "U", "Ű", "U",
	"ý", "y", "ÿ", "y", "Ý", "Y", "ž", "z", "ź", "z", "ż", "z", "Ž", "Z", "Ź", "Z", "Ż", "Z",
)

// StripDiacritics folds common Latin accents; a stand-in for
// String.folding(options: .diacriticInsensitive).
func StripDiacritics(s string) string { return diacritics.Replace(s) }
