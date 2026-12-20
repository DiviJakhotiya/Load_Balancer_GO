package balancer

import (
	"fmt"
	"net/http"

	"loadbalancer/internal/backend"
)

type LoadBalancer struct {
	pool      *backend.Pool
	algorithm Algorithm
}

var _ http.Handler = (*LoadBalancer)(nil)

func New(
	pool *backend.Pool,
	algorithm Algorithm,
) (*LoadBalancer, error) {
	if pool == nil {
		return nil, fmt.Errorf("backend pool cannot be nil")
	}
	if algorithm == nil {
		return nil, fmt.Errorf("load balancing algorithm cannot be nil")
	}
	return &LoadBalancer{
		pool:      pool,
		algorithm: algorithm,
	}, nil
}

//1) get all healthy backends
//2) Select the backend appropriate via algo
//3)check specific backend health
//4) send the http packet/requeust to the selected backend

func (lb *LoadBalancer) ServeHTTP(
	w http.ResponseWriter,
	r *http.Request,
) {
	candidates := lb.pool.HealthyBackends()
	if len(candidates) == 0 {
		http.Error(
			w, "No healthy Backend available", http.StatusServiceUnavailable,
		)
		return
	}
	selected := lb.algorithm.Select(candidates, r)
	if selected == nil {
		http.Error(w, "No backend eligible", http.StatusServiceUnavailable)
	}
	if !selected.IsHealthy() {

		http.Error(
			w,
			"Selected backend is unavailable",
			http.StatusServiceUnavailable,
		)
	}
	selected.ServeHTTP(w, r)
}

//This should probabyl be removed form production

func (lb *LoadBalancer) AlgorithmName() string {

	return lb.algorithm.Name()
}
