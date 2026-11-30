package menu

type Dish struct {
	Name        string
	PriceSantim int
	IsFasting   bool
}

func Menu() []Dish {
	return []Dish{{"Doro Wat", 18500, false}, {"Shiro", 12000, true}, {"Tibs", 24000, false}, {"Injera basket", 4500, true}, {"Pasta", 16000, false}, {"Firfir", 14000, true}, {"Kitfo", 30000, false}, {"Beyaynetu", 22000, true}}
}
