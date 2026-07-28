package dispatch_test

import (
	"fmt"
	"testing"

	"Geostream/internal/dispatch"
	"Geostream/internal/simulation"
	"Geostream/internal/spatial"
)

func TestDispatcher_FindNearest(t *testing.T) {
	idx := spatial.NewH3Index(8)

	idx.Update(simulation.VehicleUpdate{VehicleID: "v-far", Lat: 17.7300, Lng: 83.2600})
	idx.Update(simulation.VehicleUpdate{VehicleID: "v-close", Lat: 17.7201, Lng: 83.2501})

	d := dispatch.New(idx)

	res, err := d.FindNearest(17.7200, 83.2500)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.VehicleID != "v-close" {
		t.Errorf("expected nearest vehicle to be v-close, got %s", res.VehicleID)
	}
}

func TestDispatcher_FindNearest_NoVehicles(t *testing.T) {
	idx := spatial.NewH3Index(8)
	d := dispatch.New(idx)

	_, err := d.FindNearest(17.72, 83.25)
	if err != dispatch.ErrNoVehicles {
		t.Errorf("expected ErrNoVehicles, got %v", err)
	}
}

func BenchmarkDispatcher_FindNearest(b *testing.B) {
	idx := spatial.NewH3Index(8)

	for i := 0; i < 500; i++ {
		idx.Update(simulation.VehicleUpdate{
			VehicleID: fmt.Sprintf("v-%d", i),
			Lat:       17.60 + float64(i%20)*0.01,
			Lng:       83.15 + float64(i%20)*0.01,
		})
	}

	d := dispatch.New(idx)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = d.FindNearest(17.70, 83.25)
	}
}
