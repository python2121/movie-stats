package imdb

import (
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func gz(s string) []byte {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	w.Write([]byte(s))
	w.Close()
	return b.Bytes()
}

func TestFetchKeepsOnlyReferenced(t *testing.T) {
	data := gz("tconst\taverageRating\tnumVotes\ntt0000001\t5.7\t2100\ntt0107290\t8.2\t1100000\ntt0113277\t8.3\t750000\nbad line\n")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer srv.Close()
	l := New()
	l.URL = srv.URL
	got, err := l.Fetch(context.Background(), map[string]bool{"tt0107290": true, "tt0113277": true, "tt9999999": true})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["tt0107290"].Rating != 8.2 || got["tt0113277"].Votes != 750000 {
		t.Errorf("%+v", got)
	}
}
