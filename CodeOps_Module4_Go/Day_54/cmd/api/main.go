package main

import (
	"day54/internal/menu"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type app struct {
	logger *log.Logger
	store  menu.DishReader
}

func (a *app) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func (a *app) writeError(w http.ResponseWriter, status int, msg string) {
	a.writeJSON(w, status, map[string]any{"error": msg})
}
func (a *app) routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { a.writeJSON(w, 200, map[string]string{"status": "ok"}) })
	m.HandleFunc("GET /menu", a.menu)
	m.HandleFunc("GET /menu/{id}", a.one)
	return m
}
func (a *app) menu(w http.ResponseWriter, r *http.Request) { a.writeJSON(w, 200, a.store.All()) }
func (a *app) one(w http.ResponseWriter, r *http.Request) {
	d, e := a.store.ByID(r.PathValue("id"))
	if e != nil {
		if errors.Is(e, menu.ErrNotFound) {
			a.writeError(w, 404, "not found")
			return
		}
		a.writeError(w, 500, "internal server error")
		return
	}
	a.writeJSON(w, 200, d)
}
func main() {
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	srv := &http.Server{Addr: addr, Handler: (&app{logger: log.Default(), store: menu.Memory{}}).routes(), ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

var _ = strings.TrimSpace
