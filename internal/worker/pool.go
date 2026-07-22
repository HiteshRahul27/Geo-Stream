package worker

import (
	"context"
	"fmt"
	"sync"

	"Geostream/internal/simulation"
)

type Pool struct {
	Workers int
}

func (p *Pool) Start(ctx context.Context, updates <-chan simulation.VehicleUpdate) {
	var wg sync.WaitGroup

	for i := 1; i <= p.Workers; i++ {
		wg.Add(1)
		workerID := i

		go func(id int) {
			defer wg.Done()

			for {
				select {
				case <-ctx.Done():
					return

				case update, ok := <-updates:
					if !ok {
						return
					}

					fmt.Printf("worker-%d processed %s\n", id, update.VehicleID)
				}
			}
		}(workerID)
	}

	wg.Wait()
}
