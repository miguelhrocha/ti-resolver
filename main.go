package main

import (
	"context"
	"crypto/tls"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/miguelhrocha/ti-resolver/internal/web"
)

// The all: prefix matters: without it //go:embed skips files whose names begin with an
// underscore or a dot, so a vendored asset named that way would be silently dropped
// from the binary, leaving the deployed page without its interactive behaviour.
//
//go:embed templates/*.html all:static
var assets embed.FS

func main() {
	staticFS, err := fs.Sub(assets, "static")
	if err != nil {
		log.Fatal(err)
	}
	app, err := web.New(assets, staticFS, iconsFS())
	if err != nil {
		log.Fatal(err)
	}

	address := ":" + envOrDefault("PORT", "8080")
	server := &http.Server{
		Addr:              address,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	certificate, key := os.Getenv("TLS_CERT"), os.Getenv("TLS_KEY")
	if (certificate == "") != (key == "") {
		log.Fatal("TLS_CERT and TLS_KEY must be set together")
	}
	serve := server.ListenAndServe
	scheme := "http"
	if certificate != "" {
		server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		serve = func() error { return server.ListenAndServeTLS(certificate, key) }
		scheme = "https"
		startRedirector()
	}

	// A platform that terminates TLS for you, such as Railway, needs no certificate
	// here: it forwards plain HTTP and sets X-Forwarded-Proto, which the handler reads.
	log.Printf("TI Battle Resolver listening on %s://localhost%s", scheme, address)

	shutdown := gracefulShutdown(server)
	if err := serve(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-shutdown
	log.Print("shutdown complete")
}

// gracefulShutdown drains in-flight requests when the platform sends SIGTERM, which
// Railway and most container hosts do on every redeploy.
func gracefulShutdown(server *http.Server) <-chan struct{} {
	done := make(chan struct{})
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		defer close(done)
		<-signals
		log.Print("shutting down")
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("graceful shutdown failed: %v", err)
		}
	}()
	return done
}

// startRedirector optionally serves plain HTTP that redirects to HTTPS, for deployments
// that expose this binary directly on ports 80 and 443.
func startRedirector() {
	address := os.Getenv("HTTP_REDIRECT_ADDR")
	if address == "" {
		return
	}
	redirect := &http.Server{
		Addr:              address,
		ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			target := "https://" + hostWithoutPort(r.Host) + r.URL.RequestURI()
			http.Redirect(w, r, target, http.StatusMovedPermanently)
		}),
	}
	go func() {
		log.Printf("redirecting HTTP on %s to HTTPS", address)
		if err := redirect.ListenAndServe(); err != nil {
			log.Printf("HTTP redirect listener stopped: %v", err)
		}
	}()
}

func hostWithoutPort(host string) string {
	if stripped, _, err := net.SplitHostPort(host); err == nil {
		return stripped
	}
	return host
}

// iconsFS exposes an optional directory of artwork supplied by whoever runs the server.
// Images placed in <dir>/factions and <dir>/units replace the built-in glyphs, so no
// third party artwork needs to be distributed with this repository.
func iconsFS() fs.FS {
	directory := os.Getenv("TI_ICON_DIR")
	if directory == "" {
		return nil
	}
	if _, err := os.Stat(directory); err != nil {
		log.Printf("TI_ICON_DIR %q is not readable, using built-in artwork: %v", directory, err)
		return nil
	}
	log.Printf("serving custom artwork from %s", directory)
	return os.DirFS(directory)
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
