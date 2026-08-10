package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

// The page ships about 110 KB of CSS and JavaScript, and gzip takes that to roughly
// 33 KB. That is the single largest saving available to a first-time visitor, and it
// costs nothing at request time because everything compressible is either embedded and
// immutable or rendered once per battle.
//
// Two paths exist for a reason. Static assets never change for the lifetime of the
// process, so they are compressed once at startup and the same bytes are written to
// every visitor. Rendered HTML is different on every request, so it is compressed as it
// is written.

// compressible reports whether a content type is worth compressing. Images and fonts are
// already compressed, and running them through gzip spends CPU to make them slightly
// larger.
func compressible(contentType string) bool {
	base, _, _ := strings.Cut(contentType, ";")
	switch strings.TrimSpace(base) {
	case "text/html", "text/css", "text/plain", "text/xml",
		"application/javascript", "text/javascript",
		"application/json", "image/svg+xml":
		return true
	}
	return false
}

// acceptsGzip reports whether the client asked for gzip. A bare substring test would
// also match "gzip;q=0", which is a client explicitly refusing it.
func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		return quality(params) > 0
	}
	return false
}

// quality reads the q value from an Accept-Encoding parameter list. Anything without an
// explicit q is fully acceptable, and only a q of exactly zero is a refusal.
func quality(params string) float64 {
	for param := range strings.SplitSeq(params, ";") {
		key, value, found := strings.Cut(param, "=")
		if !found || !strings.EqualFold(strings.TrimSpace(key), "q") {
			continue
		}
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return 1
		}
		return parsed
	}
	return 1
}

// gzipBytes compresses a payload at the highest level. Static assets are compressed once
// at startup, so the extra time buys a smaller download on every request afterwards.
func gzipBytes(payload []byte) ([]byte, error) {
	var buffer bytes.Buffer
	writer, err := gzip.NewWriterLevel(&buffer, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(payload); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// gzipResponseWriter compresses a handler's output as it is written. It defers the
// decision until the first write, because the content type is only known once the
// handler has set it, and a handler that turns out to produce an image or a 304 should
// not be compressed at all.
type gzipResponseWriter struct {
	http.ResponseWriter
	writer  *gzip.Writer
	decided bool
	passing bool
}

func (g *gzipResponseWriter) WriteHeader(status int) {
	g.decide(status)
	g.ResponseWriter.WriteHeader(status)
}

// decide picks compression or pass-through exactly once, and must run before the status
// line is written because it sets headers.
func (g *gzipResponseWriter) decide(status int) {
	if g.decided {
		return
	}
	g.decided = true
	header := g.Header()

	// A 204 or a 304 carries no body, and a handler that already encoded its output
	// must not be wrapped a second time.
	bodyless := status == http.StatusNoContent || status == http.StatusNotModified
	if bodyless || header.Get("Content-Encoding") != "" || !compressible(header.Get("Content-Type")) {
		g.passing = true
		return
	}

	header.Set("Content-Encoding", "gzip")
	// The length of the uncompressed body is wrong once it is compressed, and a wrong
	// Content-Length truncates the response.
	header.Del("Content-Length")
	// Ranges over a compressed body are not meaningful here.
	header.Del("Accept-Ranges")
	g.writer = gzip.NewWriter(g.ResponseWriter)
}

func (g *gzipResponseWriter) Write(payload []byte) (int, error) {
	if !g.decided {
		// net/http infers the content type from the first write, so it has to be
		// settled before the decision is made.
		if g.Header().Get("Content-Type") == "" {
			g.Header().Set("Content-Type", http.DetectContentType(payload))
		}
		g.decide(http.StatusOK)
	}
	if g.passing {
		return g.ResponseWriter.Write(payload)
	}
	return g.writer.Write(payload)
}

// Flush lets htmx receive a response promptly rather than waiting for the gzip window to
// fill, and keeps the wrapper honest for any handler that streams.
func (g *gzipResponseWriter) Flush() {
	if g.writer != nil {
		_ = g.writer.Flush()
	}
	if flusher, ok := g.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (g *gzipResponseWriter) Close() error {
	if g.writer != nil {
		return g.writer.Close()
	}
	return nil
}

var _ io.Writer = (*gzipResponseWriter)(nil)

// compressResponses compresses rendered HTML on the way out. The static assets are
// served pre-compressed by their own handler, so this covers the battle log, which is
// the largest single response the app produces.
func compressResponses(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Vary matters even when this request is not compressed: a shared cache that
		// stored the plain response must not serve it to a client that asked for gzip,
		// or the reverse.
		w.Header().Add("Vary", "Accept-Encoding")
		if !acceptsGzip(r) {
			next.ServeHTTP(w, r)
			return
		}
		wrapped := &gzipResponseWriter{ResponseWriter: w}
		defer func() { _ = wrapped.Close() }()
		next.ServeHTTP(wrapped, r)
	})
}

// staticAsset is one embedded file held in memory in both forms, so a request never
// waits on compression and never re-reads the embedded filesystem.
type staticAsset struct {
	contentType string
	plain       []byte
	gzipped     []byte
	etag        string
}

// precompress reads every embedded asset once and gzips the ones worth gzipping.
// Embedded files carry a zero modification time, so net/http can offer neither
// Last-Modified nor an ETag of its own and every visitor would re-download the whole
// bundle on every visit. Hashing the content here gives a real validator, which turns
// repeat visits into 304s.
func precompress(files fs.FS) (map[string]staticAsset, error) {
	assets := map[string]staticAsset{}
	err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		payload, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		contentType := mime.TypeByExtension(path.Ext(name))
		if contentType == "" {
			contentType = http.DetectContentType(payload)
		}
		asset := staticAsset{
			contentType: contentType,
			plain:       payload,
			etag:        etagFor(payload),
		}
		if compressible(contentType) {
			compressed, err := gzipBytes(payload)
			if err != nil {
				return err
			}
			// A tiny file can come out larger than it went in, and there is no point
			// paying the decompression cost to send more bytes.
			if len(compressed) < len(payload) {
				asset.gzipped = compressed
			}
		}
		assets[name] = asset
		return nil
	})
	return assets, err
}

// etagFor derives a strong validator from the bytes themselves, so it changes exactly
// when the asset does and stays identical across restarts and across replicas.
func etagFor(payload []byte) string {
	sum := sha256.Sum256(payload)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// serveStatic writes an embedded asset, preferring the copy that was compressed at
// startup. It replaces http.FileServerFS, which cannot do either half of this: it has no
// validator to offer for embedded files, and it has no compressed copy to serve.
func serveStatic(assets map[string]staticAsset) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asset, ok := assets[strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}

		header := w.Header()
		header.Set("Content-Type", asset.contentType)
		header.Set("ETag", asset.etag)

		// A returning visitor sends the ETag back and gets an empty 304 instead of the
		// asset, which is a bigger saving than any amount of compression.
		if match := r.Header.Get("If-None-Match"); match != "" && etagMatches(match, asset.etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}

		body := asset.plain
		if asset.gzipped != nil && acceptsGzip(r) {
			header.Set("Content-Encoding", "gzip")
			body = asset.gzipped
		}
		header.Set("Content-Length", strconv.Itoa(len(body)))
		// A zero time tells ServeContent not to send Last-Modified and not to try its
		// own range handling against a body it cannot re-derive.
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
	})
}

// etagMatches honours the comma-separated list and the * wildcard that If-None-Match
// allows, rather than comparing the header to a single tag.
func etagMatches(header, etag string) bool {
	for candidate := range strings.SplitSeq(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || candidate == etag ||
			strings.TrimPrefix(candidate, "W/") == etag {
			return true
		}
	}
	return false
}
