package simulation

import (
	"context"
	"time"
)

type Runner struct {
	sim      *Simulator
	interval time.Duration
	ch       chan VehicleUpdate
}

func NewRunner(sim *Simulator, interval time.Duration) *Runner {
	return &Runner{
		sim:      sim,
		interval: interval,
		ch:       make(chan VehicleUpdate, len(sim.Fleet)*2),
	}
}

func (r *Runner) Start(ctx context.Context) <-chan VehicleUpdate {
	go func() {
		defer close(r.ch)

		ticker := time.NewTicker(r.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				updates := r.sim.Tick()
				for _, update := range updates {
					select {
					case r.ch <- update:
					case <-ctx.Done():
						return
					}
				}
			}
		}
	}()

	return r.ch
}
