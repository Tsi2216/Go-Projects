package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"day58/internal/menu"
	"day58/internal/order"
	"day58/internal/validator"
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
func failedValidation(w http.ResponseWriter, v *validator.Validator) {
	writeJSON(w, 422, map[string]any{"error": map[string]any{"message": "validation failed", "fields": v.Fields}})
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
	v := validator.New()
	phone := validator.NormalizePhone(req.Phone)
	v.Check(validator.PhoneRx.MatchString(phone), "phone", "invalid phone number")
	v.Check(req.Area != "", "area", "area is required")
	v.Check(len(req.Items) > 0 && len(req.Items) <= 20, "items", "must contain 1 to 20 items")
	ids := make([]string, 0, len(req.Items))
	for _, it := range req.Items {
		ids = append(ids, it.DishID)
		v.Check(it.Quantity > 0, "items", "quantity must be positive")
	}
	v.Check(validator.Unique(ids), "items", "dish ids must be unique")
	if !v.Valid() {
		failedValidation(w, v)
		return
	}
	total := 0
	for _, it := range req.Items {
		d, e := a.dishes.ByID(it.DishID)
		if e != nil {
			v.AddError("items", "unknown dish: "+it.DishID)
			continue
		}
		total += d.PriceSantim * it.Quantity
	}
	if !v.Valid() {
		failedValidation(w, v)
		return
	}
	o := order.Order{ID: newID(), Items: req.Items, Area: req.Area, Phone: phone, TotalSantim: total, Status: order.Pending, CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	a.store.put(o)
	w.Header().Set("Location", "/v1/orders/"+o.ID)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 201, o)
}
func (a *app) menu(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"data": a.dishes.All()})
}
func (a *app) one(w http.ResponseWriter, r *http.Request) {
	d, e := a.dishes.ByID(r.PathValue("id"))
	if e != nil {
		writeError(w, 404, "dish not found")
		return
	}
	writeJSON(w, 200, d)
}
func (a *app) get(w http.ResponseWriter, r *http.Request) {
	o, e := a.store.get(r.PathValue("id"))
	if e != nil {
		writeError(w, 404, "order not found")
		return
	}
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
	writeJSON(w, 200, o)
}
func (a *app) routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]string{"status": "ok"}) })
	m.HandleFunc("GET /v1/dishes", a.menu)
	m.HandleFunc("GET /v1/dishes/{id}", a.one)
	m.HandleFunc("POST /v1/orders", a.create)
	m.HandleFunc("GET /v1/orders/{id}", a.get)
	m.HandleFunc("PATCH /v1/orders/{id}", a.patch)
	return m
}
func main() {
	_ = strconv.Itoa
	_ = sha256.Sum256
	_ = errors.Is
	log.Fatal(http.ListenAndServe(":8080", (&app{store: newStore(), dishes: menu.Memory{}}).routes()))
}
