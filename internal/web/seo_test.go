package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A canonical link or an og:url given as a relative path is ignored, so the origin has
// to be reconstructed from whatever the proxy in front of the app reports.
func TestTheCanonicalURLFollowsTheProxyHeaders(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		host    string
		headers map[string]string
		want    string
	}{
		{"plain host", "ti.example.com", nil, "http://ti.example.com/"},
		{"behind TLS termination", "internal:8080", map[string]string{
			"X-Forwarded-Proto": "https",
			"X-Forwarded-Host":  "ti.example.com",
		}, "https://ti.example.com/"},
		{"first proxy in the chain wins", "internal:8080", map[string]string{
			"X-Forwarded-Proto": "https, http",
			"X-Forwarded-Host":  "ti.example.com, inner.local",
		}, "https://ti.example.com/"},
		{"port is kept", "localhost:8080", nil, "http://localhost:8080/"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.Host = testCase.host
			for key, value := range testCase.headers {
				request.Header.Set(key, value)
			}
			if got := canonicalURL(request); got != testCase.want {
				t.Errorf("canonicalURL = %q, want %q", got, testCase.want)
			}
		})
	}
}

// TI_BASE_URL is the escape hatch for a deployment whose public address the request
// headers do not describe, and it has to win over them.
func TestAConfiguredBaseURLOverridesTheRequest(t *testing.T) {
	t.Setenv("TI_BASE_URL", "https://battles.example.org/")

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Host = "something-else.internal"
	if got := canonicalURL(request); got != "https://battles.example.org/" {
		t.Errorf("canonicalURL = %q, want the configured base with one trailing slash", got)
	}
}

// The Host header comes from the client. Escaping keeps the markup safe, but a canonical
// link pointing wherever a crawler was told to send is still wrong, so a host that is not
// a hostname produces no canonical at all.
func TestAnImplausibleHostProducesNoCanonicalURL(t *testing.T) {
	for _, host := range []string{
		`evil.com"><script>alert(1)</script>`,
		"evil.com</loc></url><url><loc>x",
		"has space.com",
		"trailing.dot.",
		".leading.dot",
		"double..dot.com",
		"host:notaport",
		"host:",
		"",
	} {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Host = host
		if got := canonicalURL(request); got != "" {
			t.Errorf("host %q produced canonical %q, want none", host, got)
		}
	}

	for _, host := range []string{"ti.example.com", "localhost:8080", "a-b.c.co.uk", "127.0.0.1:80"} {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Host = host
		if canonicalURL(request) == "" {
			t.Errorf("host %q was refused but is a legitimate hostname", host)
		}
	}
}

// The head is what a crawler and a link preview actually read.
func TestThePageAdvertisesItselfToCrawlersAndLinkPreviews(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Host = "ti.example.com"
	recorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(recorder, request)

	body := recorder.Body.String()
	for _, want := range []string{
		`<link rel="canonical" href="http://ti.example.com/">`,
		`property="og:type" content="website"`,
		`property="og:title"`,
		`property="og:description"`,
		`property="og:url" content="http://ti.example.com/"`,
		`name="twitter:card"`,
		`name="description"`,
		"Twilight Imperium",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page head is missing %q", want)
		}
	}
}

// An og:image pointing at a file that does not exist is worse than none, because the
// platforms cache the failed fetch.
func TestNoSocialImageIsAdvertisedUnlessTheFileExists(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Host = "ti.example.com"
	recorder := httptest.NewRecorder()
	app := newTestApp(t)
	app.Handler().ServeHTTP(recorder, request)

	body := recorder.Body.String()
	_, present := app.staticAssets[socialImageName]

	if present && !strings.Contains(body, "og:image") {
		t.Error("a social card is bundled but the page does not advertise it")
	}
	if !present {
		if strings.Contains(body, "og:image") {
			t.Error("the page advertises an og:image that is not served")
		}
		// Without an image the large card would render as an empty box.
		if !strings.Contains(body, `name="twitter:card" content="summary"`) {
			t.Error("without an image the card should fall back to the small summary form")
		}
	}
}

// The battle routes answer fragments meant to be swapped into the page, so a crawler
// that indexed them would list bodiless partials as search results.
func TestRobotsKeepsCrawlersOffTheFragmentRoutes(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/robots.txt", nil)
	request.Host = "ti.example.com"
	recorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	body := recorder.Body.String()
	for _, want := range []string{
		"User-agent: *",
		"Disallow: /battle/",
		"Disallow: /healthz",
		"Sitemap: http://ti.example.com/sitemap.xml",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("robots.txt is missing %q:\n%s", want, body)
		}
	}
}

func TestTheSitemapListsTheCanonicalPage(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil)
	request.Host = "ti.example.com"
	recorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/xml") {
		t.Errorf("Content-Type = %q, want application/xml", got)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "<loc>http://ti.example.com/</loc>") {
		t.Errorf("the sitemap does not list the canonical page:\n%s", body)
	}

	// A host that cannot be trusted must not be written into the sitemap at all.
	bad := httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil)
	bad.Host = "evil.com</loc><loc>x"
	badRecorder := httptest.NewRecorder()
	newTestApp(t).Handler().ServeHTTP(badRecorder, bad)
	if badRecorder.Code != http.StatusNotFound {
		t.Errorf("an implausible host produced a sitemap with status %d", badRecorder.Code)
	}
}
