package main

import (
	"context"
	"encoding/json"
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

type DispatchPayload struct {
	PickupLat      float64 `json:"pickupLat"`
	PickupLng      float64 `json:"pickupLng"`
	VehicleID      string  `json:"vehicleId"`
	Candidates     int     `json:"candidates"`
	DistanceMeters float64 `json:"distanceMeters"`
}

type MetricsTracker struct {
	totalRequests       atomic.Uint64
	successfulDispatch  atomic.Uint64
	totalCandidates     atomic.Uint64
	totalDistanceMeters atomic.Uint64
	maxCandidates       atomic.Uint64
	minCandidates       atomic.Uint64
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

	workerUpdates := startSimulation(ctx, cfg, hub)

	pool := &worker.Pool{
		Workers: cfg.WorkerCount,
		Index:   index,
	}
	go pool.Start(ctx, workerUpdates)

	dispatcher := dispatch.New(index)
	metrics := newMetricsTracker()

	srv := setupHTTP(cfg, hub)
	go startHTTPServer(srv)

	go startDispatcher(ctx, dispatcher, hub, metrics)
	go startMetricsReporter(ctx, pool, index, metrics, cfg)

	fmt.Println("GeoStream server running with live operational metrics...")
	<-ctx.Done()

	shutdown(srv)
}

func newMetricsTracker() *MetricsTracker {
	m := &MetricsTracker{}
	m.minCandidates.Store(math.MaxUint64)
	return m
}

func startSimulation(ctx context.Context, cfg ServerConfig, hub *ws.Hub) <-chan simulation.VehicleUpdate {
	simulator := simulation.NewSimulator(cfg.VehicleCount)
	runner := simulation.NewRunner(simulator, cfg.TickInterval)
	updates := runner.Start(ctx)

	workerUpdates := make(chan simulation.VehicleUpdate, 1000)

	go func() {
		defer close(workerUpdates)
		for {
			select {
			case <-ctx.Done():
				return
			case u, ok := <-updates:
				if !ok {
					return
				}
				hub.BroadcastVehicleUpdate(u.VehicleID, u.Lat, u.Lng)

				select {
				case workerUpdates <- u:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return workerUpdates
}

func setupHTTP(cfg ServerConfig, hub *ws.Hub) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.ServeWS)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	return &http.Server{
		Addr:    cfg.HTTPPort,
		Handler: mux,
	}
}

func startHTTPServer(srv *http.Server) {
	log.Printf("[HTTP] Server running on http://localhost%s (/ws, /health)\n", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("[HTTP] Server failure: %v", err)
	}
}

func startDispatcher(ctx context.Context, dispatcher *dispatch.Dispatcher, hub *ws.Hub, m *MetricsTracker) {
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

			m.totalRequests.Add(1)

			result, err := dispatcher.FindNearest(reqLat, reqLng)
			if err != nil {
				continue
			}

			m.successfulDispatch.Add(1)
			m.totalCandidates.Add(uint64(result.Candidates))
			m.totalDistanceMeters.Add(uint64(result.DistanceMeters))

			hub.Broadcast("dispatch", DispatchPayload{
				PickupLat:      reqLat,
				PickupLng:      reqLng,
				VehicleID:      result.VehicleID,
				Candidates:     result.Candidates,
				DistanceMeters: result.DistanceMeters,
			})

			for {
				old := m.maxCandidates.Load()
				if uint64(result.Candidates) <= old ||
					m.maxCandidates.CompareAndSwap(old, uint64(result.Candidates)) {
					break
				}
			}

			for {
				old := m.minCandidates.Load()
				if uint64(result.Candidates) >= old ||
					m.minCandidates.CompareAndSwap(old, uint64(result.Candidates)) {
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
}

func startMetricsReporter(ctx context.Context, pool *worker.Pool, index *spatial.H3Index, m *MetricsTracker, cfg ServerConfig) {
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

			reqs := m.totalRequests.Load()
			success := m.successfulDispatch.Load()

			var avgCandidates float64
			var avgRadius float64

			if success > 0 {
				avgCandidates = float64(m.totalCandidates.Load()) / float64(success)
				avgRadius = float64(m.totalDistanceMeters.Load()) / float64(success)
			}

			min := m.minCandidates.Load()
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
				m.maxCandidates.Load(),
			)
			fmt.Printf("Avg Dispatch Radius:   %.1f m\n", avgRadius)
			fmt.Println("=========================================")
			fmt.Println()
		}
	}
}

func shutdown(srv *http.Server) {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP shutdown error: %v", err)
	}

	fmt.Println("\nSimulation stopped cleanly.")
}
