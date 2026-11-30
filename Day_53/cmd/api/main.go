package main

import (
	"day53/internal/delivery"
	"day53/internal/menu"
	"day53/internal/order"
	"errors"
	"fmt"
)

func main() {
	var valid order.Order
	valid.Area = "Bole"
	valid.AddItem(menu.Menu()[0])
	valid.AddItem(menu.Menu()[1])
	total, err := valid.TotalSantim()
	fmt.Println("valid total:", total, err)
	var empty order.Order
	_, err = empty.TotalSantim()
	if errors.Is(err, order.ErrEmptyOrder) {
		fmt.Println("empty order")
	}
	bad := order.Order{Area: "Ayat"}
	bad.AddItem(menu.Menu()[0])
	_, err = bad.TotalSantim()
	if errors.Is(err, delivery.ErrUnservedArea) {
		fmt.Println("unserved area")
	}
}
