package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"
)

// Small static web server used for local playback validation, with no-cache
// headers so stream URL switches are reflected immediately.
func main() {
	var addr string
	var dir string

	flag.StringVar(&addr, "addr", ":8000", "HTTP listen address")
	flag.StringVar(&dir, "dir", ".", "Directory to serve")
	flag.Parse()

	absDir, err := filepath.Abs(dir)
	if err != nil {
		log.Fatalf("resolve dir: %v", err)
	}

	info, err := os.Stat(absDir)
	if err != nil {
		log.Fatalf("stat dir: %v", err)
	}

	if !info.IsDir() {
		log.Fatalf("not a directory: %s", absDir)
	}

	mux := http.NewServeMux()
	mux.Handle(
		"/web/",
		noCache(http.StripPrefix("/web/", http.FileServer(http.Dir(filepath.Join(absDir, "web"))))),
	)
	// Keep "/" fixed to the player page so generated links stay predictable.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}

		setNoCacheHeaders(w)
		http.ServeFile(w, r, filepath.Join(absDir, "web", "index.html"))
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok\n"))
	})

	server := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	log.Printf("serving %s on http://localhost%s", absDir, addr)
	log.Printf("player: http://localhost%s/", addr)
	log.Printf("player (direct): http://localhost%s/web/index.html", addr)
	log.Printf("health: http://localhost%s/healthz", addr)

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Prevent stale player assets or URLs from hiding backend state changes.
		setNoCacheHeaders(w)
		next.ServeHTTP(w, r)
	})
}

func setNoCacheHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
}
