package order

import (
	"day53/internal/delivery"
	"day53/internal/menu"
	"errors"
	"fmt"
)

var ErrEmptyOrder = errors.New("empty order")

type Order struct {
	Items []menu.Dish
	Area  string
}

func (o *Order) AddItem(d menu.Dish) { o.Items = append(o.Items, d) }
func (o Order) SubtotalSantim() int {
	total := 0
	for _, d := range o.Items {
		total += d.PriceSantim
	}
	return total
}
func (o Order) TotalSantim() (int, error) {
	if len(o.Items) == 0 {
		return 0, ErrEmptyOrder
	}
	sub := o.SubtotalSantim()
	fee := int(float64(sub) * 0.05)
	del, err := delivery.FeeSantim(o.Area)
	if err != nil {
		return 0, fmt.Errorf("delivery: %w", err)
	}
	if sub >= 50000 {
		del = 0
	}
	return sub + fee + del, nil
}
