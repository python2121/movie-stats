// Package server embeds the web app; the binary lives in cmd/moviestats.
package server

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
)

// web/dev and web/test are deliberately not embedded.
//
//go:embed web/index.html web/app.css web/js web/icons web/manifest.webmanifest
var embedded embed.FS

// Web is the embedded web/ directory, rooted so "index.html" is at the top.
func Web() fs.FS {
	sub, err := fs.Sub(embedded, "web")
	if err != nil {
		return embedded
	}
	return sub
}

// WebHash fingerprints the embedded assets. Builds without a stamped version
// use it so the `?v=` cache-buster still changes whenever the assets do.
func WebHash(fsys fs.FS) string {
	h := sha256.New()
	fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		h.Write([]byte(p))
		h.Write(b)
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))[:10]
}
