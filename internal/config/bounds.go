package config

type Bounds struct {
	MinLat float64
	MaxLat float64
	MinLng float64
	MaxLng float64
}

var VizagBounds = Bounds{
	MinLat: 17.60,
	MaxLat: 17.80,
	MinLng: 83.15,
	MaxLng: 83.35,
}
