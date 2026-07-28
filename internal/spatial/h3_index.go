package spatial

import (
	"sync"

	"Geostream/internal/simulation"

	"github.com/uber/h3-go/v3"
)

var _ SpatialIndex = (*H3Index)(nil)

type H3Index struct {
	mu         sync.RWMutex
	resolution int

	vehicleToCell  map[string]h3.H3Index
	cellToVehicles map[h3.H3Index]map[string]struct{}
	positions      map[string]simulation.VehicleUpdate
}

func NewH3Index(resolution int) *H3Index {
	return &H3Index{
		resolution:     resolution,
		vehicleToCell:  make(map[string]h3.H3Index),
		cellToVehicles: make(map[h3.H3Index]map[string]struct{}),
		positions:      make(map[string]simulation.VehicleUpdate),
	}
}

func (h *H3Index) Update(update simulation.VehicleUpdate) {
	newCell := h3.FromGeo(h3.GeoCoord{
		Latitude:  update.Lat,
		Longitude: update.Lng,
	}, h.resolution)

	h.mu.Lock()
	defer h.mu.Unlock()

	h.positions[update.VehicleID] = update

	oldCell, exists := h.vehicleToCell[update.VehicleID]

	if exists && oldCell == newCell {
		return
	}

	if exists {
		if vehicles, ok := h.cellToVehicles[oldCell]; ok {
			delete(vehicles, update.VehicleID)
			if len(vehicles) == 0 {
				delete(h.cellToVehicles, oldCell)
			}
		}
	}

	h.vehicleToCell[update.VehicleID] = newCell

	if _, ok := h.cellToVehicles[newCell]; !ok {
		h.cellToVehicles[newCell] = make(map[string]struct{})
	}
	h.cellToVehicles[newCell][update.VehicleID] = struct{}{}
}

func (h *H3Index) Nearby(lat, lng float64) []string {
	targetCell := h3.FromGeo(h3.GeoCoord{
		Latitude:  lat,
		Longitude: lng,
	}, h.resolution)

	ring := h3.KRing(targetCell, 1)

	h.mu.RLock()
	defer h.mu.RUnlock()

	count := 0
	for _, cell := range ring {
		if vehicles, ok := h.cellToVehicles[cell]; ok {
			count += len(vehicles)
		}
	}

	result := make([]string, 0, count)
	for _, cell := range ring {
		if vehicles, ok := h.cellToVehicles[cell]; ok {
			for vID := range vehicles {
				result = append(result, vID)
			}
		}
	}

	return result
}

func (h *H3Index) GetPosition(vehicleID string) (simulation.VehicleUpdate, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	pos, ok := h.positions[vehicleID]
	return pos, ok
}

func (h *H3Index) CellCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.cellToVehicles)
}
