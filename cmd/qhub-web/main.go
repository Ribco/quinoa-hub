package main

import (
	"embed"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Ribco/quinoa-hub/internal/installer"
	"github.com/Ribco/quinoa-hub/internal/registry"
)

//go:embed web/*
var webFiles embed.FS

type Response struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	Data  any    `json:"data,omitempty"`
}

func respond(w http.ResponseWriter, status int, data Response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func main() {
	port := os.Getenv("QHUB_WEB_PORT")
	if port == "" {
		port = "6060"
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		respond(w, http.StatusOK, Response{
			OK: true,
			Data: map[string]string{
				"name":    "Quinoa Hub",
				"version": "0.8.0",
				"status":  "online",
			},
		})
	})

	mux.HandleFunc("/api/packages", func(w http.ResponseWriter, r *http.Request) {
		packages, err := registry.Load(filepath.Join("packages", "manifests"))
		if err != nil {
			respond(w, http.StatusInternalServerError, Response{Error: err.Error()})
			return
		}
		respond(w, http.StatusOK, Response{OK: true, Data: packages})
	})

	mux.HandleFunc("/api/installed", func(w http.ResponseWriter, r *http.Request) {
		packages, err := installer.List()
		if err != nil {
			respond(w, http.StatusInternalServerError, Response{Error: err.Error()})
			return
		}
		respond(w, http.StatusOK, Response{OK: true, Data: packages})
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		content, err := webFiles.ReadFile("web/index.html")
		if err != nil {
			http.Error(w, "Dashboard unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(content)
	})

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("Quinoa Hub Web is running at http://localhost:%s", port)
	log.Fatal(server.ListenAndServe())
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'")
		next.ServeHTTP(w, r)
	})
}
