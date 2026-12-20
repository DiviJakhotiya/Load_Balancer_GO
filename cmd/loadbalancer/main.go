package main

import (
	"loadbalancer/internal/backend"
	"loadbalancer/internal/balancer"
	"log"
	"net/http"
	"time"
)

func main() {
	address := "127.0.0.1:8080"

	pool := backend.NewPool()

	backends := []struct {
		address string
		weight  int
	}{
		{"http://127.0.0.1:8081", 1},
		{"http://127.0.0.1:8082", 1},
		{"http://127.0.0.1:8083", 1},
	}
	for _, config := range backends {
		b, err := backend.New(config.address, config.weight)
		if err != nil {
			log.Fatalf(
				"Failed to initialize backend %s: %v",
				config.address,
				err,
			)
		}
		if err := pool.Add(b); err != nil {
			log.Fatalf("Failed to register backend: %v", err)
		}

		log.Printf(
			"Registered backend: %s | Weight: %d",
			b.Address(),
			b.Weight(),
		)
	}
	algorithm := balancer.NewAdaptive()
	lb, err := balancer.New(pool, algorithm)

	if err != nil {
		log.Fatalf("Failed to initialize load balancer: %v", err)
	}
	server := &http.Server{
		Addr:              address,
		Handler:           lb,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	log.Printf("Load balancer address: %s", address)
	log.Printf("Registered backends: %d", pool.Len())
	log.Printf("Scheduling algorithm: %s", lb.AlgorithmName())

	if err := server.ListenAndServe(); err != nil &&
		err != http.ErrServerClosed {
		log.Fatalf("Load balancer failed: %v", err)
	}
}
