package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"addiseats/internal/auth"
	"addiseats/internal/jobs"
	"addiseats/internal/menu"
	"addiseats/internal/order"
)

type user struct{ ID, Phone, Password, Role, RestaurantID string }
type complaint struct {
	ID        string    `json:"id"`
	OrderID   string    `json:"order_id"`
	UserID    string    `json:"user_id"`
	Text      string    `json:"text"`
	Category  string    `json:"category"`
	CreatedAt time.Time `json:"created_at"`
}
type claimsKey struct{}
type idKey struct{}
type config struct {
	Addr, Secret, UploadDir, CORS string
	AIEnabled                     bool
	Workers, Queue                int
	Shutdown                      time.Duration
}
type app struct {
	cfg           config
	log           *slog.Logger
	dishes        menu.Store
	orders        order.Store
	pool          *jobs.Pool
	scheduler     *jobs.Scheduler
	users         map[string]user
	limiter       *rateLimiter
	files         string
	refreshMu     sync.Mutex
	refreshTokens map[string]time.Time
	complaintMu   sync.Mutex
	complaints    []complaint
}
type memoryOrders struct {
	mu   sync.RWMutex
	rows map[string]order.Order
}

var _ order.Store = (*memoryOrders)(nil)

func newOrderStore() *memoryOrders { return &memoryOrders{rows: map[string]order.Order{}} }
func (s *memoryOrders) ByID(_ context.Context, id string) (order.Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.rows[id]
	if !ok {
		return order.Order{}, order.ErrNotFound
	}
	return o, nil
}
func (s *memoryOrders) Page(_ context.Context, f order.Filter, page, limit int) ([]order.Order, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	all := make([]order.Order, 0)
	for _, o := range s.rows {
		if f.UserID != "" && o.UserID != f.UserID {
			continue
		}
		if f.CourierID != "" && o.CourierID != f.CourierID && !(o.CourierID == "" && o.Status == order.Preparing) {
			continue
		}
		if f.RestaurantID != "" && o.RestaurantID != f.RestaurantID {
			continue
		}
		if f.Status != "" && o.Status != f.Status {
			continue
		}
		all = append(all, o)
	}
	total := len(all)
	start := (page - 1) * limit
	if start >= total {
		return []order.Order{}, total, nil
	}
	end := start + limit
	if end > total {
		end = total
	}
	return all[start:end], total, nil
}
func (s *memoryOrders) Create(_ context.Context, o order.Order) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rows[o.ID]; ok {
		return errors.New("duplicate order")
	}
	s.rows[o.ID] = o
	return nil
}
func (s *memoryOrders) SetStatus(_ context.Context, id string, st order.Status, courier string) (order.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.rows[id]
	if !ok {
		return order.Order{}, order.ErrNotFound
	}
	o.Status = st
	if courier != "" {
		o.CourierID = courier
	}
	o.UpdatedAt = time.Now().UTC()
	s.rows[id] = o
	return o, nil
}

var _ menu.Store = (*menu.Memory)(nil)

type rateLimiter struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	max    int
	window time.Duration
}

func newLimiter() *rateLimiter {
	return &rateLimiter{hits: map[string][]time.Time{}, max: 120, window: time.Minute}
}
func (l *rateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	old := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.window {
			old = append(old, t)
		}
	}
	if len(old) >= l.max {
		l.hits[key] = old
		return false
	}
	l.hits[key] = append(old, now)
	return true
}
func loadConfig() (config, error) {
	c := config{Addr: env("ADDR", ":8080"), Secret: os.Getenv("JWT_SECRET"), UploadDir: env("UPLOAD_DIR", "./uploads"), CORS: os.Getenv("CORS_ORIGINS"), AIEnabled: strings.EqualFold(os.Getenv("AI_ENABLED"), "true"), Workers: intEnv("WORKERS", 8), Queue: intEnv("QUEUE_SIZE", 100), Shutdown: 20 * time.Second}
	if len(c.Secret) < 32 {
		return c, errors.New("JWT_SECRET is required and must contain at least 32 characters")
	}
	if c.Workers < 1 || c.Queue < 1 {
		return c, errors.New("WORKERS and QUEUE_SIZE must be positive")
	}
	return c, nil
}
func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func intEnv(k string, d int) int {
	v, e := strconv.Atoi(os.Getenv(k))
	if e != nil || v < 1 {
		return d
	}
	return v
}
func newApp(c config, l *slog.Logger) *app {
	a := &app{cfg: c, log: l, dishes: menu.NewMemory(), orders: newOrderStore(), pool: jobs.New(c.Workers, c.Queue, l), users: map[string]user{}, limiter: newLimiter(), files: c.UploadDir, refreshTokens: make(map[string]time.Time)}
	a.scheduler = jobs.NewScheduler(a.pool, l)
	a.scheduler.Every(time.Hour, "sweep.expired_refresh_tokens", func(context.Context) error {
		a.sweepRefreshTokens()
		return nil
	})
	a.scheduler.Every(5*time.Minute, "sweep.expired_stream_tickets", func(context.Context) error {
		l.Debug("stream ticket sweep skipped: tickets are not persisted in memory mode")
		return nil
	})
	a.scheduler.Every(time.Minute, "sweep.idle_rate_limiter_clients", func(context.Context) error { a.limiter.cleanup(); return nil })
	a.scheduler.Every(24*time.Hour, "sweep.orphaned_upload_files", func(context.Context) error { return a.sweepOrphanFiles() })
	a.scheduler.Every(30*time.Second, "sweep.pending_outbox", func(context.Context) error {
		l.Debug("outbox sweep skipped: durable outbox is a Module 5 database task")
		return nil
	})
	a.users["+251911111111"] = user{ID: "u-customer", Phone: "+251911111111", Password: "customer123", Role: "customer"}
	a.users["+251922222222"] = user{ID: "u-restaurant", Phone: "+251922222222", Password: "restaurant123", Role: "restaurant", RestaurantID: "r1"}
	a.users["+251933333333"] = user{ID: "u-courier", Phone: "+251933333333", Password: "courier123", Role: "courier"}
	return a
}
func (a *app) routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /v1/healthcheck", a.health)
	m.HandleFunc("POST /v1/auth/login", a.login)
	m.HandleFunc("POST /v1/auth/refresh", a.refresh)
	m.HandleFunc("GET /v1/dishes", a.listDishes)
	m.HandleFunc("GET /v1/dishes/{id}", a.getDish)
	m.HandleFunc("POST /v1/dishes", a.requireRole("restaurant", a.createDish))
	m.HandleFunc("PATCH /v1/dishes/{id}", a.requireRole("restaurant", a.updateDish))
	m.HandleFunc("POST /v1/dishes/{id}/image", a.requireRole("restaurant", a.uploadDishImage))
	m.HandleFunc("POST /v1/orders", a.requireRole("customer", a.createOrder))
	m.HandleFunc("GET /v1/orders", a.requireAuth(a.listOrders))
	m.HandleFunc("GET /v1/orders/{id}", a.requireAuth(a.getOrder))
	m.HandleFunc("PATCH /v1/orders/{id}", a.requireAuth(a.changeOrder))
	m.HandleFunc("GET /v1/orders/{id}/stream", a.requireAuth(a.orderStream))
	m.HandleFunc("POST /v1/complaints", a.requireRole("customer", a.createComplaint))
	return chain(m, a.recoverPanic, a.requestID, a.logRequest, a.secureHeaders, a.cors, a.rateLimit)
}
func chain(h http.Handler, mw ...func(http.Handler) http.Handler) http.Handler {
	for i := len(mw) - 1; i >= 0; i-- {
		h = mw[i](h)
	}
	return h
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return false
	}
	var extra any
	if e := d.Decode(&extra); e != io.EOF {
		return false
	}
	return true
}
func (a *app) health(w http.ResponseWriter, r *http.Request) {
	a.write(w, 200, map[string]any{"status": "ok", "queue_depth": a.pool.Depth()})
}
func (a *app) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Phone    string `json:"phone"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		a.fail(w, 400, "BAD_JSON", "Request body is invalid", nil)
		return
	}
	u, ok := a.users[in.Phone]
	if !ok || u.Password != in.Password {
		a.fail(w, 401, "INVALID_CREDENTIALS", "Phone or password is incorrect", nil)
		return
	}
	access, refresh := a.issueTokenPair(u.ID, u.Role, u.RestaurantID)
	a.write(w, 200, map[string]any{"access_token": access, "refresh_token": refresh, "token_type": "Bearer", "expires_in": 900, "role": u.Role})
}
func (a *app) refresh(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RefreshToken string `json:"refresh_token"`
	}
	if !decode(w, r, &in) {
		a.fail(w, 400, "BAD_JSON", "Request body is invalid", nil)
		return
	}
	c, e := auth.Verify([]byte(a.cfg.Secret), in.RefreshToken)
	if e != nil || c.TokenUse != "refresh" {
		a.fail(w, 401, "INVALID_TOKEN", "Refresh token is invalid or expired", nil)
		return
	}
	a.refreshMu.Lock()
	expires, ok := a.refreshTokens[c.TokenID]
	if !ok || time.Now().After(expires) {
		a.refreshMu.Unlock()
		a.fail(w, 401, "INVALID_TOKEN", "Refresh token has already been used or expired", nil)
		return
	}
	delete(a.refreshTokens, c.TokenID)
	a.refreshMu.Unlock()
	access, refresh := a.issueTokenPair(c.UserID, c.Role, c.RestaurantID)
	a.write(w, 200, map[string]any{"access_token": access, "refresh_token": refresh, "token_type": "Bearer", "expires_in": 900})
}
func (a *app) issueTokenPair(userID, role, restaurantID string) (string, string) {
	now := time.Now()
	access := auth.Issue([]byte(a.cfg.Secret), auth.Claims{UserID: userID, Role: role, RestaurantID: restaurantID, Expires: now.Add(15 * time.Minute).Unix(), TokenUse: "access"})
	jti := randomID()
	refresh := auth.Issue([]byte(a.cfg.Secret), auth.Claims{UserID: userID, Role: role, RestaurantID: restaurantID, Expires: now.Add(24 * time.Hour).Unix(), TokenUse: "refresh", TokenID: jti})
	a.refreshMu.Lock()
	a.refreshTokens[jti] = now.Add(24 * time.Hour)
	a.refreshMu.Unlock()
	return access, refresh
}

func (a *app) sweepRefreshTokens() {
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()
	now := time.Now()
	for id, expiry := range a.refreshTokens {
		if now.After(expiry) {
			delete(a.refreshTokens, id)
		}
	}
}

func (a *app) claims(r *http.Request) auth.Claims {
	c, _ := r.Context().Value(claimsKey{}).(auth.Claims)
	return c
}
func (a *app) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		c, e := auth.Verify([]byte(a.cfg.Secret), h)
		if e != nil {
			a.fail(w, 401, "UNAUTHENTICATED", "A valid bearer token is required", nil)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), claimsKey{}, c)))
	}
}
func (a *app) requireRole(role string, next http.HandlerFunc) http.HandlerFunc {
	return a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if a.claims(r).Role != role {
			a.fail(w, 403, "FORBIDDEN", "This role cannot use this endpoint", nil)
			return
		}
		next(w, r)
	})
}
func (a *app) listDishes(w http.ResponseWriter, r *http.Request) {
	items, err := a.dishes.All(r.Context())
	if err != nil {
		a.fail(w, 500, "INTERNAL", "Could not read dishes", nil)
		return
	}
	if f := r.URL.Query().Get("fasting"); f != "" {
		want := f == "true"
		filtered := items[:0]
		for _, d := range items {
			if d.IsFasting == want {
				filtered = append(filtered, d)
			}
		}
		items = filtered
	}
	page, limit := pageArgs(r)
	start := (page - 1) * limit
	if start > len(items) {
		start = len(items)
	}
	end := start + limit
	if end > len(items) {
		end = len(items)
	}
	a.write(w, 200, map[string]any{"items": items[start:end], "meta": map[string]int{"page": page, "limit": limit, "total": len(items)}})
}
func (a *app) getDish(w http.ResponseWriter, r *http.Request) {
	d, e := a.dishes.ByID(r.Context(), r.PathValue("id"))
	if e != nil || !d.IsAvailable {
		a.fail(w, 404, "NOT_FOUND", "Dish not found", nil)
		return
	}
	a.write(w, 200, d)
}
func (a *app) createDish(w http.ResponseWriter, r *http.Request) {
	c := a.claims(r)
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Price       int64  `json:"price_santim"`
		Fasting     bool   `json:"is_fasting"`
	}
	if !decode(w, r, &in) {
		a.fail(w, 400, "BAD_JSON", "Request body is invalid", nil)
		return
	}
	fields := map[string]string{}
	if strings.TrimSpace(in.Name) == "" {
		fields["name"] = "is required"
	}
	if in.Price <= 0 {
		fields["price_santim"] = "must be greater than zero"
	}
	if len(fields) > 0 {
		a.fail(w, 422, "VALIDATION_FAILED", "Dish is invalid", fields)
		return
	}
	id := randomID()
	d := menu.Dish{ID: id, RestaurantID: c.RestaurantID, Name: in.Name, Description: in.Description, PriceSantim: in.Price, IsFasting: in.Fasting, IsAvailable: true}
	_ = a.dishes.Save(r.Context(), d)
	a.write(w, 201, d)
}
func (a *app) updateDish(w http.ResponseWriter, r *http.Request) {
	c := a.claims(r)
	d, e := a.dishes.ByID(r.Context(), r.PathValue("id"))
	if e != nil || d.RestaurantID != c.RestaurantID {
		a.fail(w, 404, "NOT_FOUND", "Dish not found", nil)
		return
	}
	var in struct {
		Name      *string `json:"name"`
		Price     *int64  `json:"price_santim"`
		Available *bool   `json:"is_available"`
	}
	if !decode(w, r, &in) {
		a.fail(w, 400, "BAD_JSON", "Request body is invalid", nil)
		return
	}
	if in.Name != nil {
		d.Name = strings.TrimSpace(*in.Name)
	}
	if in.Price != nil {
		if *in.Price <= 0 {
			a.fail(w, 422, "VALIDATION_FAILED", "Price must be positive", map[string]string{"price_santim": "must be positive"})
			return
		}
		d.PriceSantim = *in.Price
	}
	if in.Available != nil {
		d.IsAvailable = *in.Available
	}
	_ = a.dishes.Save(r.Context(), d)
	a.write(w, 200, d)
}
func (a *app) uploadDishImage(w http.ResponseWriter, r *http.Request) {
	c := a.claims(r)
	d, e := a.dishes.ByID(r.Context(), r.PathValue("id"))
	if e != nil || d.RestaurantID != c.RestaurantID {
		a.fail(w, 404, "NOT_FOUND", "Dish not found", nil)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20)
	if e := r.ParseMultipartForm(5 << 20); e != nil {
		a.fail(w, 422, "INVALID_UPLOAD", "Image must be smaller than 5 MB", nil)
		return
	}
	f, h, e := r.FormFile("image")
	if e != nil {
		a.fail(w, 422, "INVALID_UPLOAD", "image file is required", nil)
		return
	}
	defer f.Close()
	buf := make([]byte, 512)
	n, _ := f.Read(buf)
	kind := http.DetectContentType(buf[:n])
	ext := ""
	switch kind {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	case "image/webp":
		ext = ".webp"
	default:
		a.fail(w, 422, "INVALID_IMAGE", "Only JPEG, PNG and WebP images are accepted", nil)
		return
	}
	if _, e := mime.ExtensionsByType(kind); e != nil {
		a.fail(w, 422, "INVALID_IMAGE", "Unsupported image type", nil)
		return
	}
	if _, e := f.Seek(0, io.SeekStart); e != nil {
		a.fail(w, 500, "UPLOAD_FAILED", "Could not read image", nil)
		return
	}
	if e := os.MkdirAll(a.files, 0750); e != nil {
		a.fail(w, 500, "UPLOAD_FAILED", "Storage unavailable", nil)
		return
	}
	key := randomID() + ext
	dst := filepath.Join(a.files, key)
	out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		a.fail(w, 500, "UPLOAD_FAILED", "Storage unavailable", nil)
		return
	}
	_, copyErr := io.Copy(out, io.LimitReader(f, 5<<20))
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(dst)
		a.fail(w, 500, "UPLOAD_FAILED", "Could not store image", nil)
		return
	}
	old := d.ImageKey
	d.ImageKey = key
	d.ImageType = kind
	_ = a.dishes.Save(r.Context(), d)
	if old != "" {
		_ = os.Remove(filepath.Join(a.files, filepath.Base(old)))
	}
	a.write(w, 201, map[string]string{"image_key": key, "content_type": kind, "filename": h.Filename})
}
func (a *app) createOrder(w http.ResponseWriter, r *http.Request) {
	c := a.claims(r)
	var in struct {
		Area  string `json:"area"`
		Items []struct {
			DishID   string `json:"dish_id"`
			Quantity int    `json:"quantity"`
		} `json:"items"`
	}
	if !decode(w, r, &in) {
		a.fail(w, 400, "BAD_JSON", "Request body is invalid", nil)
		return
	}
	fields := map[string]string{}
	if strings.TrimSpace(in.Area) == "" {
		fields["area"] = "is required"
	}
	if len(in.Items) == 0 {
		fields["items"] = "must contain at least one item"
	}
	o := order.Order{ID: randomID(), UserID: c.UserID, Area: strings.TrimSpace(in.Area), Status: order.Pending, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	for i, it := range in.Items {
		if it.Quantity < 1 || it.Quantity > 20 {
			fields[fmt.Sprintf("items.%d.quantity", i)] = "must be between 1 and 20"
			continue
		}
		d, e := a.dishes.ByID(r.Context(), it.DishID)
		if e != nil || !d.IsAvailable {
			fields[fmt.Sprintf("items.%d.dish_id", i)] = "is unknown or unavailable"
			continue
		}
		if o.RestaurantID != "" && o.RestaurantID != d.RestaurantID {
			fields["items"] = "all dishes must belong to one restaurant"
			continue
		}
		o.RestaurantID = d.RestaurantID
		line := d.PriceSantim * int64(it.Quantity)
		o.Items = append(o.Items, order.Item{DishID: d.ID, Quantity: it.Quantity, UnitSantim: d.PriceSantim, LineSantim: line})
		o.SubtotalSantim += line
	}
	if len(fields) > 0 {
		a.fail(w, 422, "VALIDATION_FAILED", "Order is invalid", fields)
		return
	}
	o.DeliverySantim = 5000
	o.ServiceSantim = o.SubtotalSantim / 100
	o.TotalSantim = o.SubtotalSantim + o.DeliverySantim + o.ServiceSantim
	if e := a.orders.Create(r.Context(), o); e != nil {
		a.fail(w, 500, "INTERNAL", "Could not create order", nil)
		return
	}
	w.Header().Set("Location", "/v1/orders/"+o.ID)
	a.write(w, 201, o)
}
func (a *app) listOrders(w http.ResponseWriter, r *http.Request) {
	c := a.claims(r)
	p, l := pageArgs(r)
	f := order.Filter{}
	switch c.Role {
	case "customer":
		f.UserID = c.UserID
	case "courier":
		f.CourierID = c.UserID
	case "restaurant":
		f.RestaurantID = c.RestaurantID
	default:
		a.fail(w, 403, "FORBIDDEN", "Role cannot list orders", nil)
		return
	}
	if s := r.URL.Query().Get("status"); s != "" {
		f.Status = order.Status(s)
	}
	rows, total, _ := a.orders.Page(r.Context(), f, p, l)
	a.write(w, 200, map[string]any{"items": rows, "meta": map[string]int{"page": p, "limit": l, "total": total}})
}
func (a *app) owned(c auth.Claims, o order.Order) bool {
	switch c.Role {
	case "customer":
		return o.UserID == c.UserID
	case "courier":
		return o.CourierID == c.UserID || (o.CourierID == "" && o.Status == order.Preparing)
	case "restaurant":
		return o.RestaurantID == c.RestaurantID
	}
	return false
}
func (a *app) getOrder(w http.ResponseWriter, r *http.Request) {
	c := a.claims(r)
	o, e := a.orders.ByID(r.Context(), r.PathValue("id"))
	if e != nil || !a.owned(c, o) {
		a.fail(w, 404, "NOT_FOUND", "Order not found", nil)
		return
	}
	a.write(w, 200, o)
}
func (a *app) changeOrder(w http.ResponseWriter, r *http.Request) {
	c := a.claims(r)
	o, e := a.orders.ByID(r.Context(), r.PathValue("id"))
	if e != nil || !a.owned(c, o) {
		a.fail(w, 404, "NOT_FOUND", "Order not found", nil)
		return
	}
	var in struct {
		Status order.Status `json:"status"`
	}
	if !decode(w, r, &in) {
		a.fail(w, 400, "BAD_JSON", "Request body is invalid", nil)
		return
	}
	if !order.CanTransition(o.Status, in.Status, c.Role) {
		a.fail(w, 422, "INVALID_TRANSITION", "Order cannot move to the requested state", map[string]string{"status": "transition is not allowed from current state for this role"})
		return
	}
	courier := ""
	if in.Status == order.OnTheWay {
		courier = c.UserID
	}
	updated, e := a.orders.SetStatus(r.Context(), o.ID, in.Status, courier)
	if e != nil {
		a.fail(w, 500, "INTERNAL", "Could not update order", nil)
		return
	}
	_ = a.pool.Submit(jobs.Job{Name: "notify.order.status", Retries: 1, Run: func(ctx context.Context) error {
		a.log.Info("order status notification", "order_id", updated.ID, "status", updated.Status)
		return nil
	}})
	a.write(w, 200, updated)
}
func (a *app) orderStream(w http.ResponseWriter, r *http.Request) {
	c := a.claims(r)
	o, e := a.orders.ByID(r.Context(), r.PathValue("id"))
	if e != nil || !a.owned(c, o) {
		a.fail(w, 404, "NOT_FOUND", "Order not found", nil)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	_ = json.NewEncoder(newSSEWriter(w)).Encode(map[string]any{"event": "order", "data": o})
}

type sseWriter struct{ w io.Writer }

func newSSEWriter(w io.Writer) *sseWriter { return &sseWriter{w: w} }
func (s *sseWriter) Write(p []byte) (int, error) {
	n, e := fmt.Fprintf(s.w, "data: %s\n\n", strings.TrimSpace(string(p)))
	return n, e
}
func (a *app) createComplaint(w http.ResponseWriter, r *http.Request) {
	c := a.claims(r)
	var in struct {
		OrderID string `json:"order_id"`
		Text    string `json:"text"`
	}
	if !decode(w, r, &in) {
		a.fail(w, 400, "BAD_JSON", "Request body is invalid", nil)
		return
	}
	o, e := a.orders.ByID(r.Context(), in.OrderID)
	if e != nil || o.UserID != c.UserID {
		a.fail(w, 404, "NOT_FOUND", "Order not found", nil)
		return
	}
	if strings.TrimSpace(in.Text) == "" {
		a.fail(w, 422, "VALIDATION_FAILED", "Complaint text is required", map[string]string{"text": "is required"})
		return
	}
	x := complaint{ID: randomID(), OrderID: o.ID, UserID: c.UserID, Text: in.Text, Category: "uncategorised", CreatedAt: time.Now().UTC()}
	a.complaintMu.Lock()
	a.complaints = append(a.complaints, x)
	a.complaintMu.Unlock()
	_ = a.pool.Submit(jobs.Job{Name: "complaint.classify", Retries: 0, Run: func(ctx context.Context) error {
		a.complaintMu.Lock()
		defer a.complaintMu.Unlock()
		for i := range a.complaints {
			if a.complaints[i].ID == x.ID {
				t := strings.ToLower(a.complaints[i].Text)
				if strings.Contains(t, "late") || strings.Contains(t, "delivery") {
					a.complaints[i].Category = "delivery"
				} else if strings.Contains(t, "food") || strings.Contains(t, "cold") {
					a.complaints[i].Category = "food_quality"
				}
			}
		}
		return nil
	}})
	a.write(w, 201, x)
}
func (l *rateLimiter) cleanup() {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for key, hits := range l.hits {
		kept := hits[:0]
		for _, at := range hits {
			if now.Sub(at) < l.window {
				kept = append(kept, at)
			}
		}
		if len(kept) == 0 {
			delete(l.hits, key)
		} else {
			l.hits[key] = kept
		}
	}
}

func (a *app) sweepOrphanFiles() error {
	entries, err := os.ReadDir(a.files)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	used := map[string]bool{}
	for _, d := range mustDishes(a.dishes) {
		if d.ImageKey != "" {
			used[filepath.Base(d.ImageKey)] = true
		}
	}
	cutoff := time.Now().Add(-24 * time.Hour)
	for _, entry := range entries {
		if entry.IsDir() || used[entry.Name()] {
			continue
		}
		info, e := entry.Info()
		if e == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(a.files, entry.Name()))
		}
	}
	return nil
}

func mustDishes(s menu.Store) []menu.Dish { rows, _ := s.All(context.Background()); return rows }

func pageArgs(r *http.Request) (int, int) {
	p, _ := strconv.Atoi(r.URL.Query().Get("page"))
	l, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if p < 1 {
		p = 1
	}
	if l < 1 {
		l = 20
	}
	if l > 100 {
		l = 100
	}
	return p, l
}
func randomID() string {
	b := make([]byte, 12)
	if _, e := rand.Read(b); e != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b)
}
func (a *app) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if id == "" {
			id = randomID()
		}
		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), idKey{}, id)))
	})
}

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (w *responseWriter) WriteHeader(s int) {
	if w.status != 0 {
		return
	}
	w.status = s
	w.ResponseWriter.WriteHeader(s)
}
func (w *responseWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(b)
}
func (a *app) logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &responseWriter{ResponseWriter: w}
		start := time.Now()
		next.ServeHTTP(sw, r)
		if sw.status == 0 {
			sw.status = 200
		}
		a.log.Info("http_request", "request_id", r.Context().Value(idKey{}), "method", r.Method, "path", r.URL.Path, "status", sw.status, "duration_ms", time.Since(start).Milliseconds())
	})
}
func (a *app) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				a.log.Error("panic recovered", "panic", v, "request_id", r.Context().Value(idKey{}))
				a.fail(w, 500, "INTERNAL", "An unexpected error occurred", nil)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
func (a *app) secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
func (a *app) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		for _, v := range strings.Split(a.cfg.CORS, ",") {
			if origin != "" && strings.TrimSpace(v) == origin {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-Id")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, OPTIONS")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (a *app) rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.RemoteAddr
		if h, _, e := net.SplitHostPort(r.RemoteAddr); e == nil {
			host = h
		}
		if !a.limiter.allow(host) {
			w.Header().Set("Retry-After", "60")
			a.fail(w, 429, "RATE_LIMITED", "Too many requests", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func main() {
	if err := run(); err != nil {
		slog.Error("server stopped with error", "error", err)
		os.Exit(1)
	}
}
func run() error {
	cfg, e := loadConfig()
	if e != nil {
		return e
	}
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	logger := slog.New(handler)
	if e := os.MkdirAll(cfg.UploadDir, 0750); e != nil {
		return e
	}
	a := newApp(cfg, logger)
	srv := &http.Server{Addr: cfg.Addr, Handler: a.routes(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, WriteTimeout: 30 * time.Second}
	serverErr := make(chan error, 1)
	go func() {
		logger.Info("server_start", "addr", cfg.Addr, "ai_enabled", cfg.AIEnabled)
		serverErr <- srv.ListenAndServe()
	}()
	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			a.scheduler.Stop()
			a.pool.CloseAndWait()
			return err
		}
	case <-sigCtx.Done():
		logger.Info("shutdown_signal_received")
		ctx, cancel := context.WithTimeout(context.Background(), cfg.Shutdown)
		defer cancel()
		shutdownErr := srv.Shutdown(ctx)
		a.scheduler.Stop()
		a.pool.CloseAndWait()
		if shutdownErr != nil {
			return shutdownErr
		}
		logger.Info("server_stopped")
		return nil
	}
	a.scheduler.Stop()
	a.pool.CloseAndWait()
	return nil
}
