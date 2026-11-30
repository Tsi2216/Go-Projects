package main

import (
	"encoding/json"
	"log"
	"log/slog"
	"net/http"
	"os"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func main() {
	var h slog.Handler = slog.NewTextHandler(os.Stdout, nil)
	if os.Getenv("APP_ENV") == "production" {
		h = slog.NewJSONHandler(os.Stdout, nil)
	}
	logger := slog.New(h)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /docs/openapi.json", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "docs/openapi.json") })
	mux.HandleFunc("GET /swagger", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/swagger.html", http.StatusFound) })
	mux.HandleFunc("GET /swagger.html", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "docs/swagger.html") })
	mux.HandleFunc("GET /menu", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "menu endpoint"})
	})
	mux.HandleFunc("GET /menu/{id}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"id": r.PathValue("id")})
	})
	mux.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 201, map[string]string{"status": "created"})
	})
	mux.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"id": r.PathValue("id")})
	})
	mux.HandleFunc("PATCH /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"id": r.PathValue("id")})
	})
	logger.Info("server_start", "addr", ":8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
