package dispatch

import (
	"errors"
	"math"

	"Geostream/internal/spatial"
)

var ErrNoVehicles = errors.New("no vehicles available nearby")

type DispatchResult struct {
	VehicleID      string
	DistanceMeters float64
	Candidates     int
}

type Dispatcher struct {
	Index spatial.SpatialIndex
}

func New(index spatial.SpatialIndex) *Dispatcher {
	return &Dispatcher{
		Index: index,
	}
}

func (d *Dispatcher) FindNearest(lat, lng float64) (DispatchResult, error) {
	candidates := d.Index.Nearby(lat, lng)
	numCandidates := len(candidates)

	if numCandidates == 0 {
		return DispatchResult{}, ErrNoVehicles
	}

	var nearestID string
	bestDistance := math.Inf(1)

	for _, id := range candidates {
		loc, ok := d.Index.GetPosition(id)
		if !ok {
			continue
		}

		dLat := (loc.Lat - lat) * 111000.0
		dLng := (loc.Lng - lng) * 111000.0 * math.Cos(lat*math.Pi/180.0)
		distMeters := math.Sqrt(dLat*dLat + dLng*dLng)

		if distMeters < bestDistance {
			bestDistance = distMeters
			nearestID = id
		}
	}

	if nearestID == "" {
		return DispatchResult{}, ErrNoVehicles
	}

	return DispatchResult{
		VehicleID:      nearestID,
		DistanceMeters: bestDistance,
		Candidates:     numCandidates,
	}, nil
}
