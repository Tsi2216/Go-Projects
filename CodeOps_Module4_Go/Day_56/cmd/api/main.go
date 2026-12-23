package main

import (
	"crypto/rand"
	"day56/internal/menu"
	"day56/internal/order"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type memoryStore struct {
	mu     sync.RWMutex
	orders map[string]order.Order
}

func newStore() *memoryStore { return &memoryStore{orders: map[string]order.Order{}} }
func newID() string {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		return ""
	}
	return hex.EncodeToString(b)
}
func (s *memoryStore) put(o order.Order) { s.mu.Lock(); defer s.mu.Unlock(); s.orders[o.ID] = o }
func (s *memoryStore) get(id string) (order.Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.orders[id]
	if !ok {
		return order.Order{}, order.ErrNotFound
	}
	return o, nil
}

type app struct {
	logger *slog.Logger
	dishes menu.Memory
	orders *memoryStore
}

func (a *app) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func (a *app) writeError(w http.ResponseWriter, status int, msg string) {
	a.writeJSON(w, status, map[string]any{"error": map[string]any{"message": msg}})
}
func (a *app) menu(w http.ResponseWriter, r *http.Request) {
	items := a.dishes.All()
	a.writeJSON(w, 200, map[string]any{"data": items})
}
func (a *app) one(w http.ResponseWriter, r *http.Request) {
	d, e := a.dishes.ByID(r.PathValue("id"))
	if e != nil {
		a.writeError(w, 404, "dish not found")
		return
	}
	a.writeJSON(w, 200, d)
}
func (a *app) createOrder(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var req struct {
		Items []order.Item `json:"items"`
		Area  string       `json:"area"`
		Phone string       `json:"phone"`
	}
	if e := dec.Decode(&req); e != nil {
		a.writeError(w, 400, "invalid JSON")
		return
	}
	if len(req.Items) == 0 {
		a.writeError(w, 422, "items is required")
		return
	}
	total := 0
	for _, it := range req.Items {
		d, e := a.dishes.ByID(it.DishID)
		if e != nil {
			a.writeError(w, 422, "unknown dish")
			return
		}
		if it.Quantity < 1 {
			a.writeError(w, 422, "invalid quantity")
			return
		}
		total += d.PriceSantim * it.Quantity
	}
	o := order.Order{ID: newID(), Items: req.Items, Area: req.Area, Phone: req.Phone, TotalSantim: total, Status: order.Pending, CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	a.orders.put(o)
	w.Header().Set("Location", "/orders/"+o.ID)
	a.writeJSON(w, 201, o)
}
func (a *app) getOrder(w http.ResponseWriter, r *http.Request) {
	o, e := a.orders.get(r.PathValue("id"))
	if e != nil {
		a.writeError(w, 404, "order not found")
		return
	}
	a.writeJSON(w, 200, o)
}
func (a *app) patchOrder(w http.ResponseWriter, r *http.Request) {
	o, e := a.orders.get(r.PathValue("id"))
	if e != nil {
		a.writeError(w, 404, "order not found")
		return
	}
	var req struct {
		Status *order.Status `json:"status"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.Status == nil {
		a.writeError(w, 400, "status is required")
		return
	}
	allowed := map[order.Status]map[order.Status]bool{order.Pending: {order.Confirmed: true, order.Cancelled: true}, order.Confirmed: {order.Preparing: true, order.Cancelled: true}, order.Preparing: {order.Delivered: true}, order.Delivered: {}, order.Cancelled: {}}
	if !allowed[o.Status][*req.Status] {
		a.writeError(w, 409, "illegal status transition")
		return
	}
	o.Status = *req.Status
	a.orders.put(o)
	a.writeJSON(w, 200, o)
}
func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { a.writeJSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /menu", a.menu)
	mux.HandleFunc("GET /menu/<built-in function id>", a.one)
	mux.HandleFunc("POST /orders", a.createOrder)
	mux.HandleFunc("GET /orders/<built-in function id>", a.getOrder)
	mux.HandleFunc("PATCH /orders/<built-in function id>", a.patchOrder)
	return mux
}
func main() {
	level := new(slog.LevelVar)
	var h slog.Handler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	if os.Getenv("APP_ENV") == "production" {
		h = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	}
	a := &app{logger: slog.New(h), dishes: menu.Memory{}, orders: newStore()}
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Fatal(http.ListenAndServe(addr, a.routes()))
}
func _helpers() {
	fmt.Sprint()
	strconv.Itoa(1)
	strings.TrimSpace("")
	sort.Strings(nil)
	errors.New("")
}
