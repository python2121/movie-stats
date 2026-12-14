// Package imdb streams IMDb's title.ratings.tsv.gz, keeping only the ids the
// library references (the full set is ~1.5M rows; the library needs a few
// thousand).
package imdb

import (
	"bufio"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/python2121/movie-stats/server/internal/store"
)

const DatasetURL = "https://datasets.imdbws.com/title.ratings.tsv.gz"

type Loader struct {
	URL  string
	HTTP *http.Client
}

func New() *Loader {
	return &Loader{URL: DatasetURL, HTTP: &http.Client{Timeout: 10 * time.Minute}}
}

func (l *Loader) Fetch(ctx context.Context, keep map[string]bool) (map[string]store.Rating, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.URL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := l.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("IMDb dataset: HTTP %d", resp.StatusCode)
	}
	return Parse(resp.Body, keep)
}

// Parse reads the gzipped TSV (tconst, averageRating, numVotes).
func Parse(r io.Reader, keep map[string]bool) (map[string]store.Rating, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("IMDb dataset: %w", err)
	}
	defer gz.Close()
	out := map[string]store.Rating{}
	sc := bufio.NewScanner(gz)
	header := true
	for sc.Scan() {
		if header {
			header = false
			continue
		}
		line := sc.Text()
		tab := strings.IndexByte(line, '\t')
		if tab < 0 || !keep[line[:tab]] {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 3 {
			continue
		}
		rating, err1 := strconv.ParseFloat(fields[1], 64)
		votes, err2 := strconv.Atoi(fields[2])
		if err1 != nil || err2 != nil {
			continue
		}
		out[fields[0]] = store.Rating{Rating: rating, Votes: votes}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("IMDb dataset: %w", err)
	}
	return out, nil
}
