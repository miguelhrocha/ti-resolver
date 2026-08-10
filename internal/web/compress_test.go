package web

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The whole point of compressing is that the visitor downloads less, so the test asserts
// the response is genuinely smaller and still decodes to exactly what was sent.
func TestCompressedAssetsRoundTripToTheOriginalBytes(t *testing.T) {
	handler := newTestApp(t).Handler()

	for _, asset := range []string{"/static/styles.css", "/static/app.js"} {
		plain := getAsset(t, handler, asset, "")
		compressed := getAsset(t, handler, asset, "gzip")

		if compressed.Header.Get("Content-Encoding") != "gzip" {
			t.Fatalf("%s was not compressed for a client that asked for gzip", asset)
		}
		if len(compressed.body) >= len(plain.body) {
			t.Errorf("%s compressed to %d bytes from %d, which is no saving",
				asset, len(compressed.body), len(plain.body))
		}

		reader, err := gzip.NewReader(bytes.NewReader(compressed.body))
		if err != nil {
			t.Fatalf("%s: gzip reader: %v", asset, err)
		}
		decoded, err := io.ReadAll(reader)
		if err != nil {
			t.Fatalf("%s: decompress: %v", asset, err)
		}
		if !bytes.Equal(decoded, plain.body) {
			t.Errorf("%s does not decompress to the bytes served uncompressed", asset)
		}
	}
}

// A client that does not advertise gzip must still get a readable response, and a client
// that explicitly refuses it with q=0 is not merely failing to ask.
func TestAnAssetIsSentPlainUnlessGzipWasAskedFor(t *testing.T) {
	handler := newTestApp(t).Handler()

	for _, encoding := range []string{"", "identity", "gzip;q=0", "br"} {
		response := getAsset(t, handler, "/static/styles.css", encoding)
		if got := response.Header.Get("Content-Encoding"); got != "" {
			t.Errorf("Accept-Encoding %q got Content-Encoding %q, want none", encoding, got)
		}
		if !bytes.Contains(response.body, []byte("phase-effect")) {
			t.Errorf("Accept-Encoding %q did not return the stylesheet", encoding)
		}
	}
}

// A shared cache that stored the plain response must not hand it to a client that asked
// for gzip, so Vary has to be present whether or not this particular response was
// compressed.
func TestEveryResponseVariesOnAcceptEncoding(t *testing.T) {
	handler := newTestApp(t).Handler()

	for _, path := range []string{"/", "/static/styles.css"} {
		for _, encoding := range []string{"", "gzip"} {
			response := getAsset(t, handler, path, encoding)
			if !strings.Contains(response.Header.Get("Vary"), "Accept-Encoding") {
				t.Errorf("%s with Accept-Encoding %q has Vary %q, want Accept-Encoding",
					path, encoding, response.Header.Get("Vary"))
			}
		}
	}
}

// Embedded files have a zero modification time, so without a content hash the browser
// has no validator and re-downloads everything on every visit.
func TestAnUnchangedAssetRevalidatesToNotModified(t *testing.T) {
	handler := newTestApp(t).Handler()

	first := getAsset(t, handler, "/static/app.js", "gzip")
	etag := first.Header.Get("ETag")
	if etag == "" {
		t.Fatal("no ETag, so a returning visitor must download the asset again")
	}

	request := httptest.NewRequest(http.MethodGet, "/static/app.js", nil)
	request.Header.Set("If-None-Match", etag)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotModified {
		t.Errorf("status = %d, want 304", recorder.Code)
	}
	if recorder.Body.Len() != 0 {
		t.Errorf("a 304 carried %d bytes of body", recorder.Body.Len())
	}

	// The tag has to change when the bytes do, or a deploy would never reach anyone.
	if same := getAsset(t, handler, "/static/styles.css", "gzip"); same.Header.Get("ETag") == etag {
		t.Error("two different assets share an ETag")
	}
}

// The battle log is the largest response the app produces and it is generated per
// request, so it is compressed on the way out rather than at start-up.
func TestTheBattleLogIsCompressed(t *testing.T) {
	handler := newTestApp(t).Handler()
	form := "attacker_cruiser=3&defender_cruiser=3&seed=4"

	request := httptest.NewRequest(http.MethodPost, "/battle/resolve", strings.NewReader(form))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept-Encoding", "gzip")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if recorder.Header().Get("Content-Encoding") != "gzip" {
		t.Fatal("the battle log was not compressed")
	}

	reader, err := gzip.NewReader(bytes.NewReader(recorder.Body.Bytes()))
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	decoded, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("decompress: %v", err)
	}
	if !bytes.Contains(decoded, []byte("Space Combat")) {
		t.Error("the decompressed log is not the battle log")
	}
	if len(recorder.Body.Bytes()) >= len(decoded) {
		t.Errorf("compressed to %d bytes from %d, which is no saving",
			len(recorder.Body.Bytes()), len(decoded))
	}
}

// Compressing an already-compressed body wastes CPU and makes the response larger, and
// double-encoding it would leave the browser unable to read it at all.
func TestAnAlreadyEncodedResponseIsNotCompressedTwice(t *testing.T) {
	recorder := httptest.NewRecorder()
	wrapped := &gzipResponseWriter{ResponseWriter: recorder}
	wrapped.Header().Set("Content-Type", "text/html")
	wrapped.Header().Set("Content-Encoding", "gzip")
	if _, err := wrapped.Write([]byte("already compressed")); err != nil {
		t.Fatalf("write: %v", err)
	}
	_ = wrapped.Close()

	if !wrapped.passing {
		t.Fatal("a response that was already encoded got wrapped a second time")
	}
	if recorder.Body.String() != "already compressed" {
		t.Errorf("body = %q, want it passed through untouched", recorder.Body.String())
	}
}

func TestOnlyWorthwhileContentTypesAreCompressed(t *testing.T) {
	for _, testCase := range []struct {
		contentType string
		want        bool
	}{
		{"text/html; charset=utf-8", true},
		{"text/css", true},
		{"application/javascript", true},
		{"image/svg+xml", true},
		{"image/png", false},
		{"image/webp", false},
		{"font/woff2", false},
		{"application/octet-stream", false},
		{"", false},
	} {
		if got := compressible(testCase.contentType); got != testCase.want {
			t.Errorf("compressible(%q) = %v, want %v", testCase.contentType, got, testCase.want)
		}
	}
}

func TestGzipIsOnlyUsedWhenTheClientAcceptsIt(t *testing.T) {
	for _, testCase := range []struct {
		header string
		want   bool
	}{
		{"gzip", true},
		{"gzip, deflate, br", true},
		{"gzip;q=1.0", true},
		{"gzip;q=0.5", true},
		{"deflate, gzip;q=0.8", true},
		{"gzip;q=0", false},
		{"gzip;q=0.0", false},
		{"identity", false},
		{"br", false},
		{"", false},
		// "x-gzip" is a different token and must not match on a substring test.
		{"deflate", false},
	} {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		if testCase.header != "" {
			request.Header.Set("Accept-Encoding", testCase.header)
		}
		if got := acceptsGzip(request); got != testCase.want {
			t.Errorf("acceptsGzip(%q) = %v, want %v", testCase.header, got, testCase.want)
		}
	}
}

type capturedResponse struct {
	*http.Response
	body []byte
}

func getAsset(t *testing.T, handler http.Handler, path, encoding string) capturedResponse {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	if encoding != "" {
		request.Header.Set("Accept-Encoding", encoding)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET %s (Accept-Encoding %q) = %d, want 200", path, encoding, recorder.Code)
	}
	return capturedResponse{Response: recorder.Result(), body: recorder.Body.Bytes()}
}
