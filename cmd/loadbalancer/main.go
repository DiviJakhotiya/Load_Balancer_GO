package main

import (
	"loadbalancer/internal/proxy"
	"log"
	"net/http"
	"time"
)

func main() {
	address := "127.0.0.1:8080"
	backend := "http://127.0.0.1:8081"
	reverseProxy, err := proxy.NewHTTPProxy(backend)
	if err != nil {
		log.Fatalf("Failed to initialize rever proxy : %v", err)
	}
	//steering from the standard approach, of using the already made server,
	//creating a new instance for more control over this
	server := &http.Server{
		Addr:              address,
		Handler:           reverseProxy,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	log.Printf("Load balancer configured on %s", address)
	log.Printf("Upstream backend: %s", backend)
	err = server.ListenAndServe()
	//error handling
	if err != nil && err != http.ErrServerClosed {
		log.Fatalf("Load balenacer failed : %v", err)
	}
}
