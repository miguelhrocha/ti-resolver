package web

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// Search engines and social platforms need absolute URLs: a canonical link or an
// og:image given as a relative path is either ignored or resolved against the crawler's
// own idea of the origin. The app has to work when self-hosted on any hostname, so the
// origin is derived from the request, with an override for deployments whose public
// address does not match the Host they receive.

// socialImageName is the optional 1200x630 share card. A screenshot of a resolved battle
// makes a far better card than any generated artwork, so the file is left for the
// deployment to supply rather than being produced here.
const socialImageName = "social-card.png"

// baseURL reports the public origin of this deployment, without a trailing slash.
func baseURL(r *http.Request) string {
	if configured := strings.TrimRight(os.Getenv("TI_BASE_URL"), "/"); configured != "" {
		return configured
	}
	scheme := "http"
	if servedOverTLS(r) {
		scheme = "https"
	}
	host := r.Host
	// X-Forwarded-Host is what a proxy sets when the public name differs from the
	// address the app is actually listening on, which is the normal case on a PaaS.
	if forwarded := r.Header.Get("X-Forwarded-Host"); forwarded != "" {
		host, _, _ = strings.Cut(forwarded, ",")
		host = strings.TrimSpace(host)
	}
	// The Host header is supplied by the client. Escaping keeps the markup safe, but a
	// canonical link pointing at whatever a crawler was told to send is still wrong, so
	// anything that is not a plausible hostname is refused outright. Set TI_BASE_URL to
	// pin the origin when the deployment sits behind something unusual.
	if !plausibleHost(host) {
		return ""
	}
	return scheme + "://" + host
}

// plausibleHost accepts a hostname with an optional port and nothing else. It is a
// deliberate allowlist: every character that could carry meaning in a URL, in markup or
// in XML is absent from the permitted set.
func plausibleHost(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	name := host
	// A port is allowed, but only as digits.
	if colon := strings.LastIndexByte(host, ':'); colon >= 0 {
		name = host[:colon]
		port := host[colon+1:]
		if port == "" || len(port) > 5 {
			return false
		}
		for _, char := range port {
			if char < '0' || char > '9' {
				return false
			}
		}
	}
	if name == "" || strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") ||
		strings.Contains(name, "..") {
		return false
	}
	for _, char := range name {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z',
			char >= '0' && char <= '9', char == '-', char == '.':
		default:
			return false
		}
	}
	return true
}

// canonicalURL is the address this page should be indexed under. Only the site root is
// indexable, so query strings and stray paths all collapse to one canonical address and
// cannot split the page's ranking across near-duplicate URLs.
func canonicalURL(r *http.Request) string {
	base := baseURL(r)
	if base == "" {
		return ""
	}
	if _, err := url.Parse(base); err != nil {
		return ""
	}
	return base + "/"
}

// robots allows the whole site except the endpoints that are not pages. The battle
// routes answer HTML fragments meant to be swapped into the page rather than read on
// their own, so a crawler that indexed them would list bodiless partials as results.
func robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")

	_, _ = io.WriteString(w, "User-agent: *\nAllow: /\nDisallow: /healthz\nDisallow: /battle/\n")
	if base := baseURL(r); base != "" {
		_, _ = io.WriteString(w, "\nSitemap: ")
		_, _ = io.WriteString(w, base)
		_, _ = io.WriteString(w, "/sitemap.xml\n")
	}
}

// sitemap lists the one indexable page. A single-page site hardly needs a sitemap, but
// it is what tells a search engine the canonical address without waiting for it to
// discover the page by some other route.
func sitemap(w http.ResponseWriter, r *http.Request) {
	canonical := canonicalURL(r)
	if canonical == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")

	_, _ = io.WriteString(w, xmlHeader)
	// The URL is built from a request header, so it is escaped rather than trusted.
	_, _ = xmlEscaper.WriteString(w, canonical)
	_, _ = io.WriteString(w, xmlFooter)
}

const (
	xmlHeader = `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n" +
		"  <url>\n    <loc>"
	xmlFooter = "</loc>\n    <changefreq>monthly</changefreq>\n  </url>\n</urlset>\n"
)

// A Replacer builds a lookup structure when it is created, so it is built once rather
// than on every request.
var xmlEscaper = strings.NewReplacer(
	"&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;",
)
