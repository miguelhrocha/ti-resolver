package main

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/miguelhrocha/ti-resolver/internal/web"
)

// The package tests read templates and assets from disk, so they cannot see what the
// embedded filesystem actually contains. //go:embed silently omits files whose names
// begin with an underscore or a dot unless the pattern carries the all: prefix, which
// once dropped _hyperscript.min.js from the binary while every other test still passed.
func TestEmbeddedAssetsAreServedByTheRealBinary(t *testing.T) {
	staticFS, err := fs.Sub(assets, "static")
	if err != nil {
		t.Fatal(err)
	}
	app, err := web.New(assets, staticFS, nil)
	if err != nil {
		t.Fatal(err)
	}
	handler := app.Handler()

	for _, path := range []string{
		"/",
		"/static/styles.css",
		"/static/icon.svg",
		"/static/vendor/htmx.min.js",
		"/static/vendor/_hyperscript.min.js",
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200: the asset is missing from the embedded filesystem", path, recorder.Code)
		}
		if recorder.Body.Len() == 0 {
			t.Errorf("GET %s served an empty body", path)
		}
	}
}
