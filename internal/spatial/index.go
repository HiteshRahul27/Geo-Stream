package spatial

import "Geostream/internal/simulation"

type SpatialIndex interface {
	Update(update simulation.VehicleUpdate)
	Nearby(lat, lng float64) []string
	GetPosition(vehicleID string) (simulation.VehicleUpdate, bool)
	CellCount() int
}
