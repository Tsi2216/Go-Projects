package order

import "errors"

var ErrNotFound = errors.New("order not found")

type Status string

const (
	Pending   Status = "pending"
	Confirmed Status = "confirmed"
	Preparing Status = "preparing"
	Delivered Status = "delivered"
	Cancelled Status = "cancelled"
)

type Item struct {
	DishID   string `json:"dish_id"`
	Quantity int    `json:"quantity"`
}
type Order struct {
	ID          string `json:"id"`
	Items       []Item `json:"items"`
	Area        string `json:"area"`
	Phone       string `json:"phone,omitempty"`
	TotalSantim int    `json:"total_santim"`
	Status      Status `json:"status"`
	CreatedAt   string `json:"created_at"`
}
