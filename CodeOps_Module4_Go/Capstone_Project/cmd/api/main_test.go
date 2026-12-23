package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"addiseats/internal/auth"
	"addiseats/internal/order"
	"time"
)

func testApp() *app {
	c := config{Secret: "01234567890123456789012345678901", UploadDir: "t.TempDir", Workers: 2, Queue: 10}
	return newApp(c, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
}
func request(t *testing.T, h http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func TestLoginAndCreateOrder(t *testing.T) {
	a := testApp()
	defer a.scheduler.Stop()
	defer a.pool.CloseAndWait()
	h := a.routes()
	w := request(t, h, "POST", "/v1/auth/login", `{"phone":"+251911111111","password":"customer123"}`, "")
	if w.Code != 200 {
		t.Fatalf("login: %d %s", w.Code, w.Body.String())
	}
	var payload struct {
		Data struct {
			Access string `json:"access_token"`
		} `json:"data"`
	}
	if e := json.Unmarshal(w.Body.Bytes(), &payload); e != nil {
		t.Fatal(e)
	}
	w = request(t, h, "POST", "/v1/orders", `{"area":"Bole","items":[{"dish_id":"d2","quantity":2}]}`, payload.Data.Access)
	if w.Code != 201 {
		t.Fatalf("create order: %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"total_santim":`) || !strings.Contains(w.Body.String(), `"status":"pending"`) {
		t.Fatalf("unexpected order response: %s", w.Body.String())
	}
}
func TestOrderReadIsScoped(t *testing.T) {
	a := testApp()
	defer a.scheduler.Stop()
	defer a.pool.CloseAndWait()
	o := order.Order{ID: "order-1", UserID: "u-owner", RestaurantID: "r1", Status: order.Pending, Items: []order.Item{{DishID: "d1", Quantity: 1}}, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	_ = a.orders.Create(context.Background(), o)
	token := auth.Issue([]byte(a.cfg.Secret), auth.Claims{UserID: "u-other", Role: "customer", TokenUse: "access", Expires: time.Now().Add(time.Minute).Unix()})
	w := request(t, a.routes(), "GET", "/v1/orders/order-1", "", token)
	if w.Code != 404 {
		t.Fatalf("expected concealed 404, got %d", w.Code)
	}
}

func loginToken(t *testing.T, h http.Handler, phone, password string) (string, string) {
	t.Helper()
	w := request(t, h, http.MethodPost, "/v1/auth/login", `{"phone":"`+phone+`","password":"`+password+`"}`, "")
	if w.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", w.Code, w.Body.String())
	}
	var result struct {
		Data struct {
			Access  string `json:"access_token"`
			Refresh string `json:"refresh_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Data.Access, result.Data.Refresh
}

func TestPublicAndAuthenticationBoundaries(t *testing.T) {
	a := testApp()
	defer a.scheduler.Stop()
	defer a.pool.CloseAndWait()
	h := a.routes()
	if w := request(t, h, "GET", "/v1/healthcheck", "", ""); w.Code != 200 {
		t.Fatalf("health: %d", w.Code)
	}
	if w := request(t, h, "GET", "/v1/dishes", "", ""); w.Code != 200 {
		t.Fatalf("dishes: %d", w.Code)
	}
	if w := request(t, h, "GET", "/v1/dishes/d1", "", ""); w.Code != 200 {
		t.Fatalf("dish: %d", w.Code)
	}
	if w := request(t, h, "GET", "/v1/dishes/missing", "", ""); w.Code != 404 {
		t.Fatalf("missing dish: %d", w.Code)
	}
	if w := request(t, h, "GET", "/v1/orders", "", ""); w.Code != 401 {
		t.Fatalf("protected route without token: %d", w.Code)
	}
	if w := request(t, h, "POST", "/v1/auth/login", `{"phone":"+251911111111","password":"wrong"}`, ""); w.Code != 401 {
		t.Fatalf("bad credentials: %d", w.Code)
	}
}

func TestRefreshTokenTypeIsEnforced(t *testing.T) {
	a := testApp()
	defer a.scheduler.Stop()
	defer a.pool.CloseAndWait()
	h := a.routes()
	access, refresh := loginToken(t, h, "+251911111111", "customer123")
	w := request(t, h, "POST", "/v1/auth/refresh", `{"refresh_token":"`+refresh+`"}`, "")
	if w.Code != 200 {
		t.Fatalf("refresh token rejected: %d %s", w.Code, w.Body.String())
	}
	var rotated struct {
		Data struct {
			Refresh string `json:"refresh_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &rotated); err != nil {
		t.Fatal(err)
	}
	if rotated.Data.Refresh == "" || rotated.Data.Refresh == refresh {
		t.Fatal("refresh token was not rotated")
	}
	if w := request(t, h, "POST", "/v1/auth/refresh", `{"refresh_token":"`+refresh+`"}`, ""); w.Code != 401 {
		t.Fatalf("reused refresh token accepted: %d", w.Code)
	}
	if w := request(t, h, "POST", "/v1/auth/refresh", `{"refresh_token":"`+access+`"}`, ""); w.Code != 401 {
		t.Fatalf("access token accepted as refresh: %d", w.Code)
	}
}

func TestRestaurantDishOwnership(t *testing.T) {
	a := testApp()
	defer a.scheduler.Stop()
	defer a.pool.CloseAndWait()
	h := a.routes()
	customer, _ := loginToken(t, h, "+251911111111", "customer123")
	if w := request(t, h, "POST", "/v1/dishes", `{"name":"Test","price_santim":1000}`, customer); w.Code != 403 {
		t.Fatalf("customer dish write: %d", w.Code)
	}
	restaurant, _ := loginToken(t, h, "+251922222222", "restaurant123")
	w := request(t, h, "POST", "/v1/dishes", `{"name":"New Dish","price_santim":1500}`, restaurant)
	if w.Code != 201 {
		t.Fatalf("restaurant create dish: %d %s", w.Code, w.Body.String())
	}
	var body struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w := request(t, h, "PATCH", "/v1/dishes/unknown", `{"name":"Other"}`, restaurant); w.Code != 404 {
		t.Fatalf("foreign dish update: %d", w.Code)
	}
	if w := request(t, h, "PATCH", "/v1/dishes/"+body.Data.ID, `{"name":"Changed"}`, restaurant); w.Code != 200 {
		t.Fatalf("own dish update: %d", w.Code)
	}
}

func TestOrderValidationAndComplaint(t *testing.T) {
	a := testApp()
	defer a.scheduler.Stop()
	defer a.pool.CloseAndWait()
	h := a.routes()
	customer, _ := loginToken(t, h, "+251911111111", "customer123")
	if w := request(t, h, "POST", "/v1/orders", "{bad", customer); w.Code != 400 {
		t.Fatalf("malformed json: %d", w.Code)
	}
	if w := request(t, h, "POST", "/v1/orders", `{"area":"","items":[]}`, customer); w.Code != 422 {
		t.Fatalf("validation: %d", w.Code)
	}
	w := request(t, h, "POST", "/v1/orders", `{"area":"Bole","items":[{"dish_id":"d2","quantity":1}]}`, customer)
	if w.Code != 201 {
		t.Fatalf("create order: %d", w.Code)
	}
	var body struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	w = request(t, h, "POST", "/v1/complaints", `{"order_id":"`+body.Data.ID+`","text":"Delivery was late"}`, customer)
	if w.Code != 201 {
		t.Fatalf("complaint: %d %s", w.Code, w.Body.String())
	}
}

func TestOrderLifecycleRoles(t *testing.T) {
	a := testApp()
	defer a.scheduler.Stop()
	defer a.pool.CloseAndWait()
	h := a.routes()
	customer, _ := loginToken(t, h, "+251911111111", "customer123")
	restaurant, _ := loginToken(t, h, "+251922222222", "restaurant123")
	courier, _ := loginToken(t, h, "+251933333333", "courier123")
	w := request(t, h, "POST", "/v1/orders", `{"area":"Bole","items":[{"dish_id":"d1","quantity":1}]}`, customer)
	var body struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	id := body.Data.ID
	if w := request(t, h, "PATCH", "/v1/orders/"+id, `{"status":"delivered"}`, customer); w.Code != 422 {
		t.Fatalf("customer delivered order: %d", w.Code)
	}
	for _, st := range []string{"accepted", "preparing"} {
		if w := request(t, h, "PATCH", "/v1/orders/"+id, `{"status":"`+st+`"}`, restaurant); w.Code != 200 {
			t.Fatalf("restaurant %s: %d %s", st, w.Code, w.Body.String())
		}
	}
	for _, st := range []string{"on_the_way", "delivered"} {
		if w := request(t, h, "PATCH", "/v1/orders/"+id, `{"status":"`+st+`"}`, courier); w.Code != 200 {
			t.Fatalf("courier %s: %d %s", st, w.Code, w.Body.String())
		}
	}
	if w := request(t, h, "PATCH", "/v1/orders/"+id, `{"status":"cancelled"}`, customer); w.Code != 422 {
		t.Fatalf("cancel delivered order: %d", w.Code)
	}
}

func TestPanicRecoveryAndRequestID(t *testing.T) {
	a := testApp()
	defer a.scheduler.Stop()
	defer a.pool.CloseAndWait()
	h := a.recoverPanic(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("intentional test panic") }))
	r := httptest.NewRequest(http.MethodGet, "/test", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 500 {
		t.Fatalf("panic should become 500, got %d", w.Code)
	}
	wrapped := a.requestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Context().Value(idKey{}) == nil {
			t.Error("request id missing from context")
		}
	}))
	r = httptest.NewRequest(http.MethodGet, "/test", nil)
	w = httptest.NewRecorder()
	wrapped.ServeHTTP(w, r)
	if w.Header().Get("X-Request-Id") == "" {
		t.Fatal("request id response header missing")
	}
}
