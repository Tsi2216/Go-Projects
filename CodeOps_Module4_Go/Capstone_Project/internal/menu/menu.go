package menu

import (
	"context"
	"errors"
	"sort"
	"sync"
)

var ErrNotFound = errors.New("dish not found")

type Dish struct {
	ID           string `json:"id"`
	RestaurantID string `json:"restaurant_id"`
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	PriceSantim  int64  `json:"price_santim"`
	IsFasting    bool   `json:"is_fasting"`
	IsAvailable  bool   `json:"is_available"`
	ImageKey     string `json:"image_key,omitempty"`
	ImageType    string `json:"image_type,omitempty"`
}

type Store interface {
	All(context.Context) ([]Dish, error)
	ByID(context.Context, string) (Dish, error)
	Save(context.Context, Dish) error
}

type Memory struct {
	mu    sync.RWMutex
	items map[string]Dish
}

func NewMemory() *Memory {
	m := &Memory{items: make(map[string]Dish)}
	for _, d := range []Dish{
		{ID: "d1", RestaurantID: "r1", Name: "Doro Wat", Description: "Ethiopian chicken stew", PriceSantim: 18500, IsAvailable: true},
		{ID: "d2", RestaurantID: "r1", Name: "Shiro", Description: "Spiced chickpea stew", PriceSantim: 12000, IsFasting: true, IsAvailable: true},
		{ID: "d3", RestaurantID: "r2", Name: "Tibs", Description: "Sautéed beef", PriceSantim: 24000, IsAvailable: true},
		{ID: "d4", RestaurantID: "r2", Name: "Injera basket", PriceSantim: 4500, IsFasting: true, IsAvailable: true},
	} {
		m.items[d.ID] = d
	}
	return m
}
func (m *Memory) All(context.Context) ([]Dish, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Dish, 0, len(m.items))
	for _, d := range m.items {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
func (m *Memory) ByID(_ context.Context, id string) (Dish, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.items[id]
	if !ok {
		return Dish{}, ErrNotFound
	}
	return d, nil
}
func (m *Memory) Save(_ context.Context, d Dish) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d.ID == "" {
		return errors.New("dish id required")
	}
	m.items[d.ID] = d
	return nil
}
