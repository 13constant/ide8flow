package backend

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"time"
)

// Embedded files are immutable for the lifetime of a build. Compress text
// once and revalidate by content hash so upgrades never require a cache purge.
func serveAssets(web fs.FS) http.Handler {
	type asset struct {
		raw, compressed      []byte
		etag, encoding, mime string
	}
	files := make(map[string]asset)
	err := fs.WalkDir(web, "assets", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		b, err := fs.ReadFile(web, name)
		if err != nil {
			return err
		}
		file := asset{raw: b, etag: fmt.Sprintf(`"%x"`, sha256.Sum256(b))}
		switch path.Ext(name) {
		case ".js":
			file.mime = "text/javascript; charset=utf-8"
		case ".css":
			file.mime = "text/css; charset=utf-8"
		case ".svg":
			file.mime = "image/svg+xml"
		default:
			file.mime = http.DetectContentType(b)
		}
		if path.Ext(name) != ".jpg" && len(b) > 512 {
			file.compressed = gzipBytes(b)
			file.encoding = fmt.Sprintf(`"%x"`, sha256.Sum256(file.compressed))
		}
		files["/"+name] = file
		return nil
	})
	if err != nil {
		panic(err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, etag := file.raw, file.etag
		w.Header().Set("Cache-Control", "public, no-cache")
		w.Header().Set("Content-Type", file.mime)
		w.Header().Set("Vary", "Accept-Encoding")
		if file.compressed != nil && acceptsGzip(r) && r.Header.Get("Range") == "" {
			data, etag = file.compressed, file.encoding
			w.Header().Set("Content-Encoding", "gzip")
		}
		w.Header().Set("ETag", etag)
		http.ServeContent(w, r, path.Base(r.URL.Path), time.Time{}, bytes.NewReader(data))
	})
}
