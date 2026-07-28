package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"Geostream/internal/config"
	"Geostream/internal/dispatch"
	"Geostream/internal/simulation"
	"Geostream/internal/spatial"
	ws "Geostream/internal/websocket"
	"Geostream/internal/worker"
)

type ServerConfig struct {
	VehicleCount int
	WorkerCount  int
	TickInterval time.Duration
	H3Resolution int
	HTTPPort     string
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := ServerConfig{
		VehicleCount: 500,
		WorkerCount:  8,
		TickInterval: 500 * time.Millisecond,
		H3Resolution: 8,
		HTTPPort:     ":8080",
	}

	index := spatial.NewH3Index(cfg.H3Resolution)

	hub := ws.NewHub()
	go hub.Run()

	simulator := simulation.NewSimulator(cfg.VehicleCount)
	runner := simulation.NewRunner(simulator, cfg.TickInterval)

	updates := runner.Start(ctx)

	broadcastUpdates := make(chan simulation.VehicleUpdate, 1000)

	go func() {
		defer close(broadcastUpdates)
		for {
			select {
			case <-ctx.Done():
				return
			case u, ok := <-updates:
				if !ok {
					return
				}
				hub.BroadcastVehicleUpdate(u.VehicleID, u.Lat, u.Lng)
				broadcastUpdates <- u
			}
		}
	}()

	pool := &worker.Pool{
		Workers: cfg.WorkerCount,
		Index:   index,
	}

	dispatcher := dispatch.New(index)

	go pool.Start(ctx, broadcastUpdates)

	http.HandleFunc("/ws", hub.ServeWS)

	srv := &http.Server{Addr: cfg.HTTPPort}

	go func() {
		log.Printf("WebSocket server running on ws://localhost%s/ws\n", cfg.HTTPPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server failure: %v", err)
		}
	}()

	var (
		totalRequests       atomic.Uint64
		successfulDispatch  atomic.Uint64
		totalCandidates     atomic.Uint64
		totalDistanceMeters atomic.Uint64

		maxCandidates atomic.Uint64
		minCandidates atomic.Uint64
	)

	minCandidates.Store(math.MaxUint64)

	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()

		bounds := config.VizagBounds

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				reqLat := bounds.MinLat + rand.Float64()*(bounds.MaxLat-bounds.MinLat)
				reqLng := bounds.MinLng + rand.Float64()*(bounds.MaxLng-bounds.MinLng)

				totalRequests.Add(1)

				result, err := dispatcher.FindNearest(reqLat, reqLng)
				if err != nil {
					continue
				}

				successfulDispatch.Add(1)
				totalCandidates.Add(uint64(result.Candidates))
				totalDistanceMeters.Add(uint64(result.DistanceMeters))

				for {
					old := maxCandidates.Load()
					if uint64(result.Candidates) <= old ||
						maxCandidates.CompareAndSwap(old, uint64(result.Candidates)) {
						break
					}
				}

				for {
					old := minCandidates.Load()
					if uint64(result.Candidates) >= old ||
						minCandidates.CompareAndSwap(old, uint64(result.Candidates)) {
						break
					}
				}

				fmt.Printf(
					"[Dispatch] Pickup: (%.4f, %.4f) | Candidates: %d | Assigned: %s | Distance: %.1fm\n",
					reqLat,
					reqLng,
					result.Candidates,
					result.VehicleID,
					result.DistanceMeters,
				)
			}
		}
	}()

	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()

		var lastProcessed uint64

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				currentProcessed := pool.ProcessedCount.Load()
				updatesPerSec := (currentProcessed - lastProcessed) / 10
				lastProcessed = currentProcessed

				reqs := totalRequests.Load()
				success := successfulDispatch.Load()

				var avgCandidates float64
				var avgRadius float64

				if success > 0 {
					avgCandidates = float64(totalCandidates.Load()) / float64(success)
					avgRadius = float64(totalDistanceMeters.Load()) / float64(success)
				}

				min := minCandidates.Load()
				if min == math.MaxUint64 {
					min = 0
				}

				fmt.Println()
				fmt.Println("================= STATS =================")
				fmt.Printf("Vehicles:              %d\n", cfg.VehicleCount)
				fmt.Printf("Workers:               %d\n", cfg.WorkerCount)
				fmt.Printf("Customer Requests:     %d\n", reqs)
				fmt.Printf("Successful Dispatches: %d\n", success)
				fmt.Printf("Current H3 Cells:      %d\n", index.CellCount())
				fmt.Printf("Real Updates/sec:      %d\n", updatesPerSec)
				fmt.Printf("Avg Candidates:        %.1f (Min: %d, Max: %d)\n",
					avgCandidates,
					min,
					maxCandidates.Load(),
				)
				fmt.Printf("Avg Dispatch Radius:   %.1f m\n", avgRadius)
				fmt.Println("=========================================")
				fmt.Println()
			}
		}
	}()

	fmt.Println("GeoStream server running with live operational metrics...")
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP shutdown error: %v", err)
	}

	fmt.Println("\nSimulation stopped cleanly.")
}
