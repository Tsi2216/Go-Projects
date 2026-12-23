package order

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("order not found")
var ErrInvalidTransition = errors.New("order status transition is not allowed")

type Status string

const (
	Pending   Status = "pending"
	Accepted  Status = "accepted"
	Preparing Status = "preparing"
	OnTheWay  Status = "on_the_way"
	Delivered Status = "delivered"
	Cancelled Status = "cancelled"
)

type Item struct {
	DishID     string `json:"dish_id"`
	Quantity   int    `json:"quantity"`
	UnitSantim int64  `json:"unit_santim"`
	LineSantim int64  `json:"line_santim"`
}
type Order struct {
	ID             string    `json:"id"`
	UserID         string    `json:"user_id"`
	CourierID      string    `json:"courier_id,omitempty"`
	RestaurantID   string    `json:"restaurant_id"`
	Items          []Item    `json:"items"`
	Area           string    `json:"area"`
	Status         Status    `json:"status"`
	SubtotalSantim int64     `json:"subtotal_santim"`
	DeliverySantim int64     `json:"delivery_santim"`
	ServiceSantim  int64     `json:"service_santim"`
	TotalSantim    int64     `json:"total_santim"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}
type Filter struct {
	UserID       string
	CourierID    string
	RestaurantID string
	Status       Status
}

func CanTransition(from, to Status, role string) bool {
	switch from {
	case Pending:
		return (to == Accepted && role == "restaurant") || (to == Cancelled && (role == "customer" || role == "restaurant"))
	case Accepted:
		return to == Preparing && role == "restaurant"
	case Preparing:
		return to == OnTheWay && role == "courier"
	case OnTheWay:
		return to == Delivered && role == "courier"
	default:
		return false
	}
}

// Store keeps persistence behind a context-aware boundary for the Module 5 database swap.
type Store interface {
	ByID(context.Context, string) (Order, error)
	Page(context.Context, Filter, int, int) ([]Order, int, error)
	Create(context.Context, Order) error
	SetStatus(context.Context, string, Status, string) (Order, error)
}
