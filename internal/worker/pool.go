package worker

import (
	"context"
	"sync"
	"sync/atomic"

	"Geostream/internal/simulation"
	"Geostream/internal/spatial"
)

type Pool struct {
	Workers        int
	Index          spatial.SpatialIndex
	ProcessedCount atomic.Uint64
}

func (p *Pool) Start(ctx context.Context, updates <-chan simulation.VehicleUpdate) {
	var wg sync.WaitGroup

	for i := 1; i <= p.Workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for {
				select {
				case <-ctx.Done():
					return

				case update, ok := <-updates:
					if !ok {
						return
					}

					p.Index.Update(update)
					p.ProcessedCount.Add(1)
				}
			}
		}()
	}

	wg.Wait()
}
