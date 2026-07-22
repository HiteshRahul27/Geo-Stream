package simulation

import (
	"fmt"
	"math"
	"math/rand"
	"time"
)

const (
	minLat = 17.60
	maxLat = 17.80
	minLng = 83.15
	maxLng = 83.35
)

type Vehicle struct {
	ID      string
	Lat     float64
	Lng     float64
	Speed   float64
	Heading float64
}

type VehicleUpdate struct {
	VehicleID string
	Lat       float64
	Lng       float64
	Timestamp time.Time
}

func NewFleet(n int) []*Vehicle {
	fleet := make([]*Vehicle, 0, n)
	for i := 0; i < n; i++ {
		v := &Vehicle{
			ID:      fmt.Sprintf("vehicle-%d", i),
			Lat:     minLat + rand.Float64()*(maxLat-minLat),
			Lng:     minLng + rand.Float64()*(maxLng-minLng),
			Speed:   0.0002 + rand.Float64()*0.0008,
			Heading: rand.Float64() * 360,
		}
		fleet = append(fleet, v)
	}
	return fleet
}

func (v *Vehicle) Tick() VehicleUpdate {
	v.Heading += (rand.Float64()*20 - 10)
	if v.Heading < 0 {
		v.Heading += 360
	} else if v.Heading >= 360 {
		v.Heading -= 360
	}

	rad := v.Heading * math.Pi / 180
	v.Lat += v.Speed * math.Cos(rad)
	v.Lng += v.Speed * math.Sin(rad)

	v.Lat = clamp(v.Lat, minLat, maxLat)
	v.Lng = clamp(v.Lng, minLng, maxLng)

	return VehicleUpdate{
		VehicleID: v.ID,
		Lat:       v.Lat,
		Lng:       v.Lng,
		Timestamp: time.Now(),
	}
}

func clamp(val, min, max float64) float64 {
	if val < min {
		return min
	}
	if val > max {
		return max
	}
	return val
}
