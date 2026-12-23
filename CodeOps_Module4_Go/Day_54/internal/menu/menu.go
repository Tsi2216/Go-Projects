package menu

import "errors"

var ErrNotFound = errors.New("dish not found")

type Dish struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	PriceSantim int    `json:"price_santim"`
	IsFasting   bool   `json:"is_fasting"`
}
type DishReader interface {
	All() []Dish
	ByID(string) (Dish, error)
}

var dishes = []Dish{{"d1", "Doro Wat", 18500, false}, {"d2", "Shiro", 12000, true}, {"d3", "Tibs", 24000, false}, {"d4", "Injera basket", 4500, true}, {"d5", "Pasta", 16000, false}, {"d6", "Firfir", 14000, true}, {"d7", "Kitfo", 30000, false}, {"d8", "Beyaynetu", 22000, true}}

type Memory struct{}

func (Memory) All() []Dish { return append([]Dish(nil), dishes...) }
func (Memory) ByID(id string) (Dish, error) {
	for _, d := range dishes {
		if d.ID == id {
			return d, nil
		}
	}
	return Dish{}, ErrNotFound
}
