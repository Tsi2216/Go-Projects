package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"day57/internal/menu"
	"day57/internal/order"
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
	store  *memoryStore
	dishes menu.Memory
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"message": msg}})
}
func etag(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return `"` + hex.EncodeToString(h[:8]) + `"`
}
func (a *app) dishesList(w http.ResponseWriter, r *http.Request) {
	page := 1
	limit := 20
	var e error
	if x := r.URL.Query().Get("page"); x != "" {
		page, e = strconv.Atoi(x)
		if e != nil || page < 1 {
			writeError(w, 400, "page must be >= 1")
			return
		}
	}
	if x := r.URL.Query().Get("limit"); x != "" {
		limit, e = strconv.Atoi(x)
		if e != nil || limit < 1 {
			writeError(w, 400, "limit must be >= 1")
			return
		}
		if limit > 100 {
			limit = 100
		}
	}
	items := a.dishes.All()
	start := (page - 1) * limit
	if start > len(items) {
		start = len(items)
	}
	end := start + limit
	if end > len(items) {
		end = len(items)
	}
	body := map[string]any{"data": items[start:end], "meta": map[string]int{"page": page, "limit": limit, "total": len(items)}}
	tag := etag(body)
	w.Header().Set("ETag", tag)
	w.Header().Set("Cache-Control", "max-age=60")
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(304)
		return
	}
	writeJSON(w, 200, body)
}
func (a *app) dish(w http.ResponseWriter, r *http.Request) {
	d, e := a.dishes.ByID(r.PathValue("id"))
	if e != nil {
		writeError(w, 404, "dish not found")
		return
	}
	tag := etag(d)
	w.Header().Set("ETag", tag)
	w.Header().Set("Cache-Control", "max-age=60")
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(304)
		return
	}
	writeJSON(w, 200, d)
}
func (a *app) create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var req struct {
		Items []order.Item `json:"items"`
		Area  string       `json:"area"`
		Phone string       `json:"phone"`
	}
	if e := dec.Decode(&req); e != nil {
		writeError(w, 400, "invalid JSON")
		return
	}
	if len(req.Items) == 0 {
		writeError(w, 422, "items is required")
		return
	}
	total := 0
	for _, it := range req.Items {
		d, e := a.dishes.ByID(it.DishID)
		if e != nil {
			writeError(w, 422, "unknown dish")
			return
		}
		if it.Quantity < 1 {
			writeError(w, 422, "invalid quantity")
			return
		}
		total += d.PriceSantim * it.Quantity
	}
	o := order.Order{ID: newID(), Items: req.Items, Area: req.Area, Phone: req.Phone, TotalSantim: total, Status: order.Pending, CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	a.store.put(o)
	w.Header().Set("Location", "/v1/orders/"+o.ID)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 201, o)
}
func (a *app) getOrder(w http.ResponseWriter, r *http.Request) {
	o, e := a.store.get(r.PathValue("id"))
	if e != nil {
		writeError(w, 404, "order not found")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}
func (a *app) patch(w http.ResponseWriter, r *http.Request) {
	o, e := a.store.get(r.PathValue("id"))
	if e != nil {
		writeError(w, 404, "order not found")
		return
	}
	var req struct {
		Status *order.Status `json:"status"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.Status == nil {
		writeError(w, 400, "status is required")
		return
	}
	allowed := map[order.Status]map[order.Status]bool{order.Pending: {order.Confirmed: true, order.Cancelled: true}, order.Confirmed: {order.Preparing: true, order.Cancelled: true}, order.Preparing: {order.Delivered: true}}
	if !allowed[o.Status][*req.Status] {
		writeError(w, 409, "illegal status transition")
		return
	}
	o.Status = *req.Status
	a.store.put(o)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, o)
}
func (a *app) routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	m.HandleFunc("GET /v1/dishes", a.dishesList)
	m.HandleFunc("GET /v1/dishes/{id}", a.dish)
	m.HandleFunc("POST /v1/orders", a.create)
	m.HandleFunc("GET /v1/orders/{id}", a.getOrder)
	m.HandleFunc("PATCH /v1/orders/{id}", a.patch)
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { writeError(w, 404, "route not found") })
	return m
}
func main() {
	addr := ":8080"
	if x := strings.TrimSpace("" + addr); x != "" {
		addr = x
	}
	log.Fatal(http.ListenAndServe(addr, (&app{store: newStore(), dishes: menu.Memory{}}).routes()))
}

var _ = errors.Is
var _ = fmt.Sprint
