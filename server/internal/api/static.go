package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

type asset struct {
	body  []byte
	etag  string
	ctype string
}

// staticFiles serves the embedded web app from memory. index.html has every
// `__VERSION__` replaced with the build version so its `?v=` asset URLs bust
// the year-long cache on upgrade.
type staticFiles struct {
	assets map[string]asset
}

func newStatic(fsys fs.FS, version string, log *slog.Logger) *staticFiles {
	s := &staticFiles{assets: map[string]asset{}}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		if p == "index.html" {
			b = bytes.ReplaceAll(b, []byte("__VERSION__"), []byte(version))
		}
		sum := sha256.Sum256(b)
		s.assets["/"+p] = asset{body: b, etag: `"` + hex.EncodeToString(sum[:8]) + `"`, ctype: contentType(p)}
		return nil
	})
	if err != nil {
		log.Error("loading web assets", "err", err)
	}
	return s
}

func contentType(p string) string {
	switch path.Ext(p) {
	case ".webmanifest":
		return "application/manifest+json"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	case ".json":
		return "application/json"
	case ".svg":
		return "image/svg+xml"
	}
	if t := mime.TypeByExtension(path.Ext(p)); t != "" {
		return t
	}
	return "application/octet-stream"
}

func (s *staticFiles) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := path.Clean("/" + r.URL.Path)
	if p == "/" || p == "/index.html" {
		p = "/index.html"
	}
	a, ok := s.assets[p]
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	switch {
	case p == "/index.html" || p == "/manifest.webmanifest":
		w.Header().Set("Cache-Control", "no-cache")
	case r.URL.Query().Get("v") != "":
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	default:
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.Header().Set("Content-Type", a.ctype)
	w.Header().Set("ETag", a.etag)
	if strings.HasSuffix(p, ".html") {
		w.Header().Set("X-Frame-Options", "DENY")
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(a.body))
}
