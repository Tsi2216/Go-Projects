package main

import (
	"encoding/json"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func serverError(w http.ResponseWriter) {
	writeJSON(w, 500, map[string]any{"error": map[string]string{"message": "internal server error"}})
}
func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) { serverError(w) })
	handler := chain(mux, recoverPanic, secureHeaders, enableCORS, requestID, logRequest)
	logger.Info("server_start", "addr", ":8080")
	_ = logger
	log.Fatal((&http.Server{Addr: ":8080", Handler: handler, ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}).ListenAndServe())
}
