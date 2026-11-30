package main

import (
	"fmt"
	"strings"
)

type dish struct {
	name        string
	priceSantim int
}

func main() {
	dishes := []dish{{"Doro Wat", 18500}, {"Shiro", 12000}, {"Tibs", 24000}, {"Injera basket", 4500}}
	subtotal := 0
	for _, d := range dishes {
		subtotal += d.priceSantim
		fmt.Printf("%s %.2f ETB\n", d.name, float64(d.priceSantim)/100)
	}
	serviceFee := int(float64(subtotal) * 0.05)
	area := "Bole"
	delivery := 0
	if subtotal < 50000 {
		switch area {
		case "Bole":
			delivery = 3000
		case "Kazanchis":
			delivery = 3500
		case "Piassa":
			delivery = 4000
		case "Megenagna":
			delivery = 4500
		default:
			delivery = 5000
		}
	}
	grand := subtotal + serviceFee + delivery
	fmt.Printf("Subtotal %.2f ETB\n", float64(subtotal)/100)
	fmt.Printf("Service fee %.2f ETB\n", float64(serviceFee)/100)
	fmt.Printf("Delivery %.2f ETB\n", float64(delivery)/100)
	fmt.Printf("Grand total %.2f ETB\n", float64(grand)/100)
	phone := "0911223344"
	if strings.HasPrefix(phone, "09") {
		fmt.Println("Customer phone", phone)
	}
}
