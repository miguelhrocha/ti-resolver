package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"github.com/miguelhrocha/ti-resolver/internal/web"
)

//go:embed templates/*.html static/*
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
	log.Printf("TI Battle Resolver listening on http://localhost%s", address)
	if err := http.ListenAndServe(address, app.Handler()); err != nil {
		log.Fatal(err)
	}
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
