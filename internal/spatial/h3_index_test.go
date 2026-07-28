package spatial_test

import (
	"fmt"
	"testing"

	"Geostream/internal/simulation"
	"Geostream/internal/spatial"
)

func TestH3Index_UpdateAndGetPosition(t *testing.T) {
	idx := spatial.NewH3Index(8)

	update := simulation.VehicleUpdate{
		VehicleID: "v-1",
		Lat:       17.72,
		Lng:       83.25,
	}

	idx.Update(update)

	pos, ok := idx.GetPosition("v-1")
	if !ok {
		t.Fatalf("expected vehicle v-1 to exist in index")
	}

	if pos.Lat != update.Lat || pos.Lng != update.Lng {
		t.Errorf("got position (%f, %f), want (%f, %f)", pos.Lat, pos.Lng, update.Lat, update.Lng)
	}
}

func TestH3Index_Nearby(t *testing.T) {
	idx := spatial.NewH3Index(8)

	v1 := simulation.VehicleUpdate{VehicleID: "v-near", Lat: 17.72, Lng: 83.25}
	v2 := simulation.VehicleUpdate{VehicleID: "v-far", Lat: 18.50, Lng: 84.50}

	idx.Update(v1)
	idx.Update(v2)

	candidates := idx.Nearby(17.7201, 83.2501)

	foundNear := false
	foundFar := false

	for _, id := range candidates {
		if id == "v-near" {
			foundNear = true
		}
		if id == "v-far" {
			foundFar = true
		}
	}

	if !foundNear {
		t.Errorf("expected v-near to be in candidate list")
	}
	if foundFar {
		t.Errorf("expected v-far to NOT be in candidate list")
	}
}

func BenchmarkH3Index_Update(b *testing.B) {
	idx := spatial.NewH3Index(8)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		idx.Update(simulation.VehicleUpdate{
			VehicleID: fmt.Sprintf("v-%d", i%1000),
			Lat:       17.60 + float64(i%100)*0.001,
			Lng:       83.15 + float64(i%100)*0.001,
		})
	}
}
