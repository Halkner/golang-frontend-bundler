package main

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"strings"
)

//go:embed dist
var web embed.FS

const defaultPort = "8080"

// main only orchestrates: load FS, derive base path, build handler, run server.
func main() {
	dist, err := loadEmbeddedBuildFS()
	if err != nil {
		log.Fatalf("failed to open embedded build dir: %v", err)
	}

	basePath := normalizeBasePath(os.Getenv("PUBLIC_URL"), os.Getenv("BASE_PATH"))
	handler := newSPAHandler(dist, basePath)
	port := resolvePort(defaultPort)

	fmt.Printf("App disponível em http://localhost:%s\n", port)
	log.Fatal(runServer(":"+port, handler))
}

// loadEmbeddedBuildFS returns the embedded filesystem rooted at the build/ directory.
func loadEmbeddedBuildFS() (fs.FS, error) {
	return fs.Sub(web, "dist")
}

// normalizeBasePath determines the base URL path prefix from env values (PUBLIC_URL or BASE_PATH).
// It returns a normalized prefix like "/simple-reactjs-app" or an empty string for root.
func normalizeBasePath(publicURL, baseEnv string) string {
	basePath := publicURL
	if basePath == "" {
		basePath = baseEnv
	}
	if basePath == "/" {
		basePath = ""
	} else if basePath != "" {
		if !strings.HasPrefix(basePath, "/") {
			basePath = "/" + basePath
		}
		basePath = strings.TrimRight(basePath, "/")
	}
	return basePath
}

// newSPAHandler builds an http.Handler that serves the embedded build/ assets
// and falls back to index.html for any non-file path (single-page application routing).
// If basePath is set, it will strip the prefix for static resolution and fallback.
func newSPAHandler(dist fs.FS, basePath string) http.Handler {
	distFS := http.FS(dist)
	fileServer := http.FileServer(distFS)
	basePrefix := basePath + "/"

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cleanPath := path.Clean(r.URL.Path)

		// Handle prefixed paths, e.g., /simple-reactjs-app/*
		if basePath != "" && (cleanPath == basePath || strings.HasPrefix(cleanPath, basePrefix)) {
			p := strings.TrimPrefix(strings.TrimPrefix(cleanPath, basePrefix), "/")
			if p == "" {
				if err := serveIndex(dist, w); err != nil {
					http.NotFound(w, r)
				}
				return
			}
			if f, err := dist.Open(p); err == nil {
				_ = f.Close()
				http.StripPrefix(basePath, fileServer).ServeHTTP(w, r)
				return
			}
			if err := serveIndex(dist, w); err != nil {
				http.NotFound(w, r)
			}
			return
		}

		// Root or non-prefixed paths
		p := strings.TrimPrefix(cleanPath, "/")
		if p == "" { // root
			if err := serveIndex(dist, w); err != nil {
				http.NotFound(w, r)
			}
			return
		}
		if f, err := dist.Open(p); err == nil {
			_ = f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}
		// SPA fallback
		if err := serveIndex(dist, w); err != nil {
			http.NotFound(w, r)
		}
	})
}

// resolvePort returns the port to listen on, defaulting when PORT is empty.
func resolvePort(def string) string {
	if p := os.Getenv("PORT"); p != "" {
		return p
	}
	return def
}

// runServer starts an HTTP server on addr using the provided handler.
func runServer(addr string, h http.Handler) error {
	return http.ListenAndServe(addr, h)
}

// serveIndex writes build/index.html to the response writer.
// It returns an error if the file cannot be opened or copied.
func serveIndex(dist fs.FS, w http.ResponseWriter) error {
	f, err := dist.Open("index.html")
	if err != nil {
		return err
	}
	defer f.Close()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err = io.Copy(w, f)
	return err
}
